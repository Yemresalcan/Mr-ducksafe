package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

func runCardWith(t *testing.T, r *scanengine.ScanResult, path string) (string, error) {
	t.Helper()
	old := scanNow
	t.Cleanup(func() { scanNow = old })
	scanNow = func(*cobra.Command) (*scanengine.ScanResult, error) { return r, nil }
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"card", "-o", path})
	err := root.Execute()
	return out.String(), err
}

func TestCard_SavesThePictureWithoutNamingPrograms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "card.png")
	out, err := runCardWith(t, &scanengine.ScanResult{
		Checked:  []store.CheckedApp{{Name: "SecretApp", Version: "9.8.7", OK: true}},
		Findings: []store.Finding{{AppName: "SecretApp", AppVersion: "9.8.7", CVEID: "CVE-2026-1", KEVAdded: "2026-01-01"}},
	}, path)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "panicking", "1 program has", "mr-ducksafe fix")
	png, err := os.ReadFile(path) //nolint:gosec // G304: test file
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("no PNG: %v", err)
	}
	for _, private := range []string{"SecretApp", "9.8.7", "CVE-2026-1"} {
		if strings.Contains(out, private) || bytes.Contains(png, []byte(private)) {
			t.Errorf("leaked %q", private)
		}
	}
}

func TestCard_NothingCheckedIsNotCalm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "card.png")
	if out, err := runCardWith(t, &scanengine.ScanResult{}, path); err == nil {
		t.Errorf("want an error:\n%s", out)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a card was written")
	}
}
