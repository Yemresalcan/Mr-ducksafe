package cmd

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fatih/color"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

func TestDiffCmd(t *testing.T) {
	color.NoColor = true
	db := filepath.ToSlash(filepath.Join(t.TempDir(), "t.db"))
	run := func(args ...string) (string, error) {
		root := NewRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(append([]string{"--db", db, "diff"}, args...))
		err := root.Execute()
		return out.String(), err
	}
	add := func(status store.ScanStatus, cves ...string) {
		t.Helper()
		flagDBPath = db
		st, err := openStore()
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		ctx := context.Background()
		id, err := st.SaveScan(ctx, store.Scan{StartedAt: time.Now(), Status: status})
		if err != nil {
			t.Fatal(err)
		}
		var fs []store.Finding
		for _, c := range cves {
			fs = append(fs, store.Finding{AppName: "App", AppVersion: "1", Product: "p", CVEID: c, Severity: "high"})
		}
		if err := st.AppendFindings(ctx, id, fs); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveCheckedApps(ctx, id, []store.CheckedApp{{Name: "App", Product: "p", OK: true}}); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { flagDBPath = "" }()

	add(store.StatusSuccess, "CVE-1", "CVE-2")
	if _, err := run(); err == nil {
		t.Error("one scan is not enough for a comparison")
	}
	add(store.StatusFailed)
	add(store.StatusSuccess, "CVE-2", "CVE-3")

	out, err := run() // must skip the failed scan in between
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"#1", "#3", "1 new", "App 1: CVE-3", "1 fixed", "App 1: CVE-1", "1 still open"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, args := range [][]string{{"1"}, {"1", "x"}, {"1", "2"}, {"1", "99"}} {
		if _, err := run(args...); err == nil {
			t.Errorf("diff %v should fail", args)
		}
	}
}

func TestShouldFail(t *testing.T) {
	r := &scanengine.ScanResult{Findings: []store.Finding{{Severity: "high"}}}
	for threshold, want := range map[string]bool{"": false, "low": true, "high": true, "critical": false, "kev": false} {
		if got := shouldFail(r, threshold); got != want {
			t.Errorf("shouldFail(%q) = %v", threshold, got)
		}
	}
	r.Findings[0].KEVAdded = "2026-01-01"
	if !shouldFail(r, "kev") {
		t.Error("kev threshold ignored an exploited CVE")
	}
}
