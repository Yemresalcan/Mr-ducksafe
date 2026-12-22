package nvd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yemresalcan/mr-ducksafe/internal/matcher"
	"github.com/yemresalcan/mr-ducksafe/internal/vuln"
)

const chromeCPE = "cpe:2.3:a:google:chrome"

var chromeID = matcher.Identifier{Type: matcher.IdentifierTypeCPE, Value: chromeCPE}

// cveJSON builds one NVD record whose single node holds the given cpeMatch.
func cveJSON(id, cpeMatch string) string {
	return fmt.Sprintf(`{"cve":{"id":%q,"configurations":[{"nodes":[{"cpeMatch":[%s]}]}]}}`, id, cpeMatch)
}

func chromeBefore(v string) string {
	return fmt.Sprintf(`{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:*:*:*:*:*:*:*:*","versionEndExcluding":%q}`, v)
}

func respond(w http.ResponseWriter, total int, cves string) {
	fmt.Fprintf(w, `{"totalResults":%d,"vulnerabilities":[%s]}`, total, cves)
}

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient().WithEndpoint(srv.URL)
}

func query(t *testing.T, cves, version string) []vuln.Vulnerability {
	t.Helper()
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { respond(w, 1, cves) })
	got, err := c.Query(context.Background(), chromeID, version)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	return got
}

// Chrome has thousands of CVEs; the newest ones are on the last page.
func TestQuery_FollowsEveryPage(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.Atoi(r.URL.Query().Get("startIndex"))
		if start >= 3 {
			t.Errorf("unexpected startIndex %d", start)
		}
		respond(w, 3, cveJSON(fmt.Sprintf("CVE-%d", start), chromeBefore("200.0.0.0")))
	})
	got, err := c.Query(context.Background(), chromeID, "148.0.7778.179")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].ID != "CVE-2" {
		t.Fatalf("want 3 CVEs from 3 pages, got %+v", got)
	}
}

// A half-read list must never look like a clean result.
func TestQuery_MissingPageIsAnError(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("startIndex") != "0" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		respond(w, 2, cveJSON("CVE-0", chromeBefore("200.0.0.0")))
	})
	if _, err := c.Query(context.Background(), chromeID, "148.0.7778.179"); err == nil {
		t.Fatal("want an error when a page cannot be read")
	}

	c = serve(t, func(w http.ResponseWriter, _ *http.Request) { respond(w, 5, "") })
	if _, err := c.Query(context.Background(), chromeID, "148.0.7778.179"); err == nil {
		t.Fatal("want an error when NVD returns an empty page before the end")
	}
}

func TestQuery_RetriesTemporaryErrors(t *testing.T) {
	var calls atomic.Int32
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		respond(w, 1, cveJSON("CVE-1", chromeBefore("200.0.0.0")))
	})
	got, err := c.Query(context.Background(), chromeID, "148.0.7778.179")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestQuery_ComparesAllFourVersionParts(t *testing.T) {
	if got := query(t, cveJSON("CVE-1", chromeBefore("148.0.7778.100")), "148.0.7778.179"); len(got) != 0 {
		t.Errorf("already patched build reported as vulnerable: %+v", got)
	}
	if got := query(t, cveJSON("CVE-1", chromeBefore("148.0.7778.216")), "148.0.7778.179"); len(got) != 1 {
		t.Errorf("vulnerable build missed: %+v", got)
	}
}

func TestQuery_VersionWithPrefix(t *testing.T) {
	// AnyDesk registers itself as "ad 9.6.1"; that used to be read as 0.6.1.
	if got := query(t, cveJSON("CVE-1", chromeBefore("9.0.0")), "ad 9.6.1"); len(got) != 0 {
		t.Errorf("prefix broke the version: %+v", got)
	}
}

func TestQuery_UnreadableVersionIsAnError(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { respond(w, 0, "") })
	for _, v := range []string{"", "latest"} {
		if _, err := c.Query(context.Background(), chromeID, v); !errors.Is(err, ErrUnknownVersion) {
			t.Errorf("version %q: err = %v, want ErrUnknownVersion", v, err)
		}
	}
}

func TestQuery_SkipsRecordsThatCannotApply(t *testing.T) {
	platform := func(os ...string) string {
		nodes := ""
		for i, o := range os {
			if i > 0 {
				nodes += ","
			}
			nodes += fmt.Sprintf(`{"vulnerable":false,"criteria":"cpe:2.3:o:%s:-:*:*:*:*:*:*:*"}`, o)
		}
		return fmt.Sprintf(`{"cve":{"id":"CVE-1","configurations":[{"operator":"AND","nodes":[{"cpeMatch":[%s]},{"cpeMatch":[%s]}]}]}}`,
			chromeBefore("200.0.0.0"), nodes)
	}
	cases := []struct {
		name, cve string
		want      int
	}{
		{"android only", platform("google:android"), 0},
		{"mac and linux only", platform("apple:macos", "linux:linux_kernel"), 0},
		{"windows among others", platform("apple:macos", "microsoft:windows"), 1},
		{"windows 10", platform("microsoft:windows_10"), 1},
		{"android build", cveJSON("CVE-1", `{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:*:*:*:*:*:android:*:*","versionEndExcluding":"200.0.0.0"}`), 0},
		{"windows build", cveJSON("CVE-1", `{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:*:*:*:*:*:windows:*:*","versionEndExcluding":"200.0.0.0"}`), 1},
		{"unspecified version", cveJSON("CVE-1", `{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:-:*:*:*:*:*:*:*"}`), 0},
		{"every version", cveJSON("CVE-1", `{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:*:*:*:*:*:*:*:*"}`), 1},
		{"every version, very old record", strings.Replace(cveJSON("CVE-1", `{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:*:*:*:*:*:*:*:*"}`),
			`"id"`, `"published":"2007-07-10T19:30:00.000","id"`, 1), 0},
		{"beta of the same version", cveJSON("CVE-1", `{"vulnerable":true,"criteria":"cpe:2.3:a:google:chrome:148.0.7778.179:beta1:*:*:*:*:*:*"}`), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := query(t, tc.cve, "148.0.7778.179"); len(got) != tc.want {
				t.Errorf("findings = %d, want %d", len(got), tc.want)
			}
		})
	}
}

func TestQuery_KnownExploitedAndCVSS4(t *testing.T) {
	cve := `{"cve":{"id":"CVE-1","cisaExploitAdd":"2026-05-01",
		"metrics":{"cvssMetricV40":[{"cvssData":{"baseSeverity":"CRITICAL"}}]},
		"configurations":[{"nodes":[{"cpeMatch":[` + chromeBefore("200.0.0.0") + `]}]}]}}`
	got := query(t, cve, "148.0.7778.179")
	if len(got) != 1 || got[0].KEVAdded != "2026-05-01" || got[0].Severity != vuln.SeverityCritical {
		t.Fatalf("got %+v", got)
	}
}

func TestQuery_DiskCache(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		respond(w, 1, cveJSON("CVE-1", chromeBefore("148.0.7778.216")))
	}))
	defer srv.Close()
	dir := t.TempDir()
	run := func(version string, opt func(*Client)) int {
		t.Helper()
		c := NewClient().WithEndpoint(srv.URL).WithCache(dir)
		if opt != nil {
			opt(c)
		}
		got, err := c.Query(context.Background(), chromeID, version)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}

	if n := run("148.0.7778.179", nil); n != 1 {
		t.Fatalf("first run: %d findings", n)
	}
	// The cache holds version ranges, so an updated app is re-evaluated.
	if n := run("148.0.7778.216", nil); n != 0 {
		t.Errorf("updated app still vulnerable from cache")
	}
	if calls.Load() != 1 {
		t.Errorf("requests = %d, want 1", calls.Load())
	}
	run("148.0.7778.179", func(c *Client) { c.now = func() time.Time { return time.Now().Add(25 * time.Hour) } })
	if calls.Load() != 2 {
		t.Errorf("expired entry was reused")
	}
	run("148.0.7778.179", func(c *Client) { c.Refresh = true })
	if calls.Load() != 3 {
		t.Errorf("Refresh did not bypass the cache")
	}
}

func TestQuery_SameProductFetchedOnce(t *testing.T) {
	var calls atomic.Int32
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		respond(w, 0, "")
	})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.Query(context.Background(), chromeID, fmt.Sprintf("1.0.%d", i))
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("requests = %d, want 1", calls.Load())
	}
}
