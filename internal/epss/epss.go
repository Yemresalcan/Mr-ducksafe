// Package epss reads FIRST's Exploit Prediction Scoring System: the estimated
// probability that a CVE is exploited within the next 30 days.
//
// The whole daily score file (~3 MB) is downloaded, so no third party learns
// which CVEs, and therefore which software, this machine has.
package epss

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultURL = "https://epss.empiricalsecurity.com/epss_scores-current.csv.gz"
	cacheTTL   = 24 * time.Hour
	fileName   = "epss-scores.csv.gz"
)

// Client looks up EPSS scores.
type Client struct {
	// Refresh ignores a cached score file.
	Refresh bool

	url  string
	dir  string
	http *http.Client
	now  func() time.Time
}

// NewClient keeps the score file in dir.
func NewClient(dir string) *Client {
	return &Client{url: defaultURL, dir: dir, http: &http.Client{Timeout: time.Minute}, now: time.Now}
}

// Scores returns the probability (0..1) of each known CVE in ids. An older
// file is used when the current one cannot be downloaded.
func (c *Client) Scores(ctx context.Context, ids []string) (map[string]float64, error) {
	path := filepath.Join(c.dir, fileName)
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	if !c.Refresh && c.fresh(path) {
		if scores, err := readScores(path, want); err == nil {
			return scores, nil
		}
	}
	tmp, err := c.download(ctx)
	if err == nil {
		defer func() { _ = os.Remove(tmp) }() // no-op after the rename
		var scores map[string]float64
		if scores, err = readScores(tmp, want); err == nil {
			_ = os.Rename(tmp, path)
			return scores, nil
		}
	}
	if scores, oldErr := readScores(path, want); oldErr == nil {
		return scores, nil
	}
	return nil, fmt.Errorf("EPSS: %w", err)
}

func (c *Client) fresh(path string) bool {
	st, err := os.Stat(path)
	return err == nil && c.now().Sub(st.ModTime()) < cacheTTL
}

func (c *Client) download(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "mr-ducksafe")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	if err := os.MkdirAll(c.dir, 0o750); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(c.dir, "epss-*.tmp")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, resp.Body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// readScores parses "cve,epss,percentile" lines after a "#" comment.
func readScores(path string, want map[string]bool) (map[string]float64, error) {
	f, err := os.Open(path) //nolint:gosec // G304: fixed file name in the cache dir
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	scores := map[string]float64{}
	valid := false
	sc := bufio.NewScanner(gz)
	for sc.Scan() {
		id, rest, _ := strings.Cut(sc.Text(), ",")
		if !strings.HasPrefix(id, "CVE-") {
			continue
		}
		value, _, _ := strings.Cut(rest, ",")
		p, err := strconv.ParseFloat(value, 64)
		if err != nil {
			continue
		}
		valid = true
		if want[id] {
			scores[id] = p
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if !valid {
		return nil, errors.New("score file holds no scores")
	}
	return scores, nil
}
