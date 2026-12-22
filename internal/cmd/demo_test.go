package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/report"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/scanner"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/winget"
)

// demoPC is an example PC: real programs, versions and CVEs, but nobody's
// actual machine (CVE-0000-0000 is a placeholder that is never shown).
// Once updated, nothing is left to fix.
type demoPC struct{ updated bool }

func (pc *demoPC) scan(cmd *cobra.Command) (*scanengine.ScanResult, error) {
	r := &scanengine.ScanResult{Apps: make([]scanner.InstalledApp, 143), Unmatched: make([]scanner.InstalledApp, 122)}
	add := func(name, old, fixed string, findings ...store.Finding) {
		version := old
		if pc.updated {
			version, findings = fixed, nil
		}
		r.Checked = append(r.Checked, store.CheckedApp{Name: name, Version: version, Product: name, OK: true})
		for _, f := range findings {
			f.AppName, f.AppVersion, f.Product = name, version, name
			r.Findings = append(r.Findings, f)
		}
	}
	add("Git", "2.50.0", "2.56.1.2", store.Finding{CVEID: "CVE-2025-48384", Severity: "high", KEVAdded: "2025-08-25"})
	add("Node.js", "22.23.2", "22.24.0", store.Finding{CVEID: "CVE-2026-111497", Severity: "high", KEVAdded: "2026-01-01"})
	add("GitHub CLI", "2.86.0", "2.108.0", store.Finding{CVEID: "CVE-2026-48501", Severity: "high"}, store.Finding{CVEID: "CVE-0000-0000", Severity: "low"})
	for i := len(r.Checked); i < 21; i++ {
		add(fmt.Sprintf("app %d", i), "1", "1")
	}
	r.Remediation = map[string]scanengine.Remediation{
		"Git": {WingetID: "Git.Git"}, "Node.js": {UpdateURL: "https://nodejs.org/"}, "GitHub CLI": {WingetID: "GitHub.cli"},
	}
	for _, line := range []string{
		i18n.Tf("progress.scanned", len(r.Apps)), i18n.Tf("progress.matched", len(r.Checked)), i18n.Tf("progress.done", len(r.Findings)),
	} {
		fmt.Fprintln(cmd.OutOrStdout(), color.GreenString("✓"), line)
	}
	return r, nil
}

func (pc *demoPC) Upgrades(context.Context) ([]winget.Upgrade, error) {
	return []winget.Upgrade{
		{Name: "Git", ID: "Git.Git", Installed: "2.50.0", Available: "2.56.1.2"},
		{Name: "Node.js", ID: "OpenJS.NodeJS.22", Installed: "22.23.2", Available: "22.24.0"},
		{Name: "GitHub CLI", ID: "GitHub.cli", Installed: "2.86.0", Available: "2.108.0"},
	}, nil
}

func (pc *demoPC) Upgrade(context.Context, string) error {
	pc.updated = true
	return nil
}

// typed answers a question and marks the answer with \x1f, so that the
// renderer can type it.
type typed struct {
	answer string
	echo   io.Writer
	done   bool
}

func (t *typed) Read(p []byte) (int, error) {
	if t.done {
		return 0, io.EOF
	}
	t.done = true
	fmt.Fprintf(t.echo, "\x1f%s\x1f\n", t.answer)
	return copy(p, t.answer+"\n"), nil
}

// TestDemoOutput writes what scripts/demo/render_gif.py shows. It runs the
// real commands, so the demo cannot drift away from the program.
func TestDemoOutput(t *testing.T) {
	dir := os.Getenv("DEMO_DIR")
	if dir == "" {
		t.Skip("DEMO_DIR is not set")
	}
	t.Chdir(t.TempDir())
	oldUp, oldScan, oldInter, oldOpen, oldColor := newUpdater, scanNow, isInteractive, openFile, color.NoColor
	t.Cleanup(func() {
		newUpdater, scanNow, isInteractive, openFile, color.NoColor = oldUp, oldScan, oldInter, oldOpen, oldColor
		i18n.Set(i18n.EN)
	})
	isInteractive = func() bool { return true }
	openFile = func(string) error { return nil }
	color.NoColor = false

	for lang, all := range map[i18n.Lang]string{i18n.EN: "all", i18n.TR: "hepsi"} {
		i18n.Set(lang)
		pc := &demoPC{}
		scanNow = pc.scan
		newUpdater = func(*cobra.Command) (updater, error) { return pc, nil }
		write := func(name string, data []byte) {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}

		var out bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetOut(&out)
		r, _ := pc.scan(cmd)
		if err := report.Write(&out, r, report.FormatTable, report.Options{}); err != nil {
			t.Fatal(err)
		}
		write(string(lang)+"-scan.txt", out.Bytes())

		out.Reset()
		root := NewRootCmd()
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetIn(&typed{answer: all, echo: &out})
		root.SetArgs([]string{"fix"})
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		saved, err := filepath.Abs(defaultCard)
		if err != nil {
			t.Fatal(err)
		}
		write(string(lang)+"-fix.txt", []byte(strings.ReplaceAll(out.String(), saved, `C:\Users\duck\`+defaultCard)))
		img, err := os.ReadFile(defaultCard)
		if err != nil {
			t.Fatal(err)
		}
		write(string(lang)+"-card.png", img)
	}
}
