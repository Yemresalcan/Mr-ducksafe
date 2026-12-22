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

var openedCard string

func runCardWith(t *testing.T, r *scanengine.ScanResult, path string) (string, error) {
	t.Helper()
	old, oldOpen, oldInter := scanNow, openFile, isInteractive
	t.Cleanup(func() { scanNow, openFile, isInteractive = old, oldOpen, oldInter })
	openedCard = ""
	openFile = func(path string) error { openedCard = path; return nil }
	isInteractive = func() bool { return true }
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
	if openedCard != path {
		t.Errorf("opened %q", openedCard)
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

// Opening "card.bat" would run it.
func TestCard_OnlyOpensPictures(t *testing.T) {
	r := &scanengine.ScanResult{Checked: []store.CheckedApp{{Name: "A", OK: true}}}
	if _, err := runCardWith(t, r, filepath.Join(t.TempDir(), "card.bat")); err != nil || openedCard != "" {
		t.Errorf("opened %q, err %v", openedCard, err)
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
