package epss

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const sample = "#model_version:v1,score_date:2026-12-22\ncve,epss,percentile\nCVE-2019-5786,0.60166,0.99\nCVE-1999-0001,0.04753,0.92\n"

func TestScores(t *testing.T) {
	var calls atomic.Int32
	body, status := sample, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(status)
		gz := gzip.NewWriter(w)
		_, _ = io.WriteString(gz, body)
		_ = gz.Close()
	}))
	defer srv.Close()

	c := NewClient(t.TempDir())
	c.url = srv.URL
	check := func(wantCalls int32) {
		t.Helper()
		got, err := c.Scores(context.Background(), []string{"CVE-2019-5786", "CVE-0000-0000"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got["CVE-2019-5786"] != 0.60166 {
			t.Errorf("scores = %v", got)
		}
		if calls.Load() != wantCalls {
			t.Errorf("requests = %d, want %d", calls.Load(), wantCalls)
		}
	}
	check(1)
	check(1) // cached

	// A bad download must neither replace nor hide the older file.
	c.now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	body = "<html>maintenance</html>"
	check(2)
	status = http.StatusBadGateway
	check(3)
}

func TestScores_NoData(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	c := NewClient(t.TempDir())
	c.url = srv.URL
	if _, err := c.Scores(context.Background(), []string{"CVE-1"}); err == nil {
		t.Fatal("want an error without any score file")
	}
}
