// Package nvd NVD (National Vulnerability Database) CVE API 2.0'a sorgu
// yapan vuln.Client implementasyonudur. CPE tabanlı olduğu için masaüstü
// yazılımları için OSV'den daha doğru sonuç verir.
package nvd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/yemresalcan/mr-ducksafe/internal/matcher"
	"github.com/yemresalcan/mr-ducksafe/internal/vuln"
)

const (
	defaultEndpoint = "https://services.nvd.nist.gov/rest/json/cves/2.0"
	maxAttempts     = 4
)

// ErrUnknownVersion means the installed version holds no number to compare,
// so the application cannot be checked (which is not the same as "clean").
var ErrUnknownVersion = errors.New("installed version is unknown")

// Client NVD CVE API'sine sorgu yapar.
type Client struct {
	// Refresh ignores cached data (fresh data is still written to the cache).
	Refresh bool

	endpoint string
	http     *http.Client
	apiKey   string
	limiter  *rate.Limiter
	backoff  time.Duration // first retry delay, doubled every attempt
	cacheDir string        // empty: no disk cache
	now      func() time.Time

	mu       sync.Mutex
	products map[string]*product
}

// product holds the records of one CPE for the lifetime of the client, so
// apps that share a CPE trigger a single download.
type product struct {
	once    sync.Once
	records []record
	err     error
}

// NewClient ortam değişkeninden API key okuyarak yeni Client döner.
// NVD_API_KEY varsa daha yüksek rate limit kullanılır.
func NewClient() *Client {
	key := os.Getenv("NVD_API_KEY")
	// Rate limit: key'siz 5/30sn (~6sn ara), key'li 50/30sn (~0.7sn ara).
	interval := 6 * time.Second
	if key != "" {
		interval = 700 * time.Millisecond
	}
	return &Client{
		endpoint: defaultEndpoint,
		http:     &http.Client{Timeout: 2 * time.Minute}, // a full page is ~13 MB
		apiKey:   key,
		limiter:  rate.NewLimiter(rate.Every(interval), 1),
		backoff:  2 * time.Second,
		now:      time.Now,
		products: map[string]*product{},
	}
}

// HasAPIKey rate limit ipucu göstermek için kullanılır.
func (c *Client) HasAPIKey() bool { return c.apiKey != "" }

// WithEndpoint test amaçlı endpoint override.
func (c *Client) WithEndpoint(u string) *Client {
	c.endpoint = u
	c.limiter = rate.NewLimiter(rate.Inf, 1) // test'te rate limit yok
	c.backoff = time.Millisecond
	return c
}

// WithCache keeps downloaded records in dir for cacheTTL.
func (c *Client) WithCache(dir string) *Client {
	c.cacheDir = dir
	return c
}

// Query vuln.Client arayüzünü uygular. Sadece CPE identifier destekler.
func (c *Client) Query(ctx context.Context, id matcher.Identifier, version string) ([]vuln.Vulnerability, error) {
	if id.Type != matcher.IdentifierTypeCPE {
		return nil, nil // NVD CPE-tabanlı; purl desteklenmiyor
	}
	normVer, _ := matcher.NormalizeVersion(version)
	if normVer = firstVersion(normVer); normVer == "" {
		return nil, fmt.Errorf("%w: %q", ErrUnknownVersion, version)
	}

	c.mu.Lock()
	p, ok := c.products[id.Value]
	if !ok {
		p = &product{}
		c.products[id.Value] = p
	}
	c.mu.Unlock()
	p.once.Do(func() { p.records, p.err = c.load(ctx, id.Value) })
	if p.err != nil {
		return nil, p.err
	}

	var out []vuln.Vulnerability
	for _, r := range p.records {
		if fixed, affected := r.affects(normVer); affected {
			out = append(out, vuln.Vulnerability{
				ID:            r.ID,
				Summary:       r.Summary,
				Severity:      r.Severity,
				FixedVersions: fixed,
				KEVAdded:      r.KEVAdded,
			})
		}
	}
	return out, nil
}

// load returns every record of a CPE, from the disk cache when it is fresh.
func (c *Client) load(ctx context.Context, cpe string) ([]record, error) {
	if !c.Refresh {
		if records, ok := c.readCache(cpe); ok {
			return records, nil
		}
	}
	records, err := c.download(ctx, cpe)
	if err != nil {
		return nil, err
	}
	c.writeCache(cpe, records)
	return records, nil
}

// download reads all result pages. NVD returns at most 2000 records per page,
// oldest first, so stopping early would drop exactly the newest CVEs.
func (c *Client) download(ctx context.Context, cpe string) ([]record, error) {
	var records []record
	for start := 0; ; {
		page, err := c.fetchPage(ctx, cpe, start)
		if err != nil {
			return nil, err
		}
		for _, v := range page.Vulnerabilities {
			if r, ok := newRecord(v.CVE, cpe); ok {
				records = append(records, r)
			}
		}
		start += len(page.Vulnerabilities)
		if start >= page.TotalResults {
			return records, nil
		}
		if len(page.Vulnerabilities) == 0 {
			return nil, fmt.Errorf("NVD returned %d of %d records", start, page.TotalResults)
		}
	}
}

// fetchPage reads one page and retries temporary failures.
func (c *Client) fetchPage(ctx context.Context, cpe string, start int) (*nvdResponse, error) {
	delay := c.backoff
	for attempt := 1; ; attempt++ {
		page, retry, err := c.tryPage(ctx, cpe, start)
		if err == nil {
			return page, nil
		}
		if !retry || attempt == maxAttempts || ctx.Err() != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
}

func (c *Client) tryPage(ctx context.Context, cpe string, start int) (page *nvdResponse, retry bool, err error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, false, err
	}
	q := url.Values{}
	q.Set("virtualMatchString", cpe)
	q.Set("startIndex", strconv.Itoa(start))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, false, fmt.Errorf("request oluştur: %w", err)
	}
	req.Header.Set("User-Agent", "mr-ducksafe")
	if c.apiKey != "" {
		req.Header.Set("apiKey", c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		// NVD answers 403 when the rate limit is exceeded and explains
		// other errors (such as an invalid key) in the "message" header.
		retry := resp.StatusCode == http.StatusForbidden ||
			resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retry, fmt.Errorf("NVD status %d %s", resp.StatusCode, resp.Header.Get("message"))
	}
	page = &nvdResponse{}
	if err := json.NewDecoder(resp.Body).Decode(page); err != nil {
		return nil, true, fmt.Errorf("NVD response parse: %w", err)
	}
	return page, false, nil
}
