package cmd

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/winget"
)

type fakeUpdater struct {
	errs map[string]error
	ran  []string
}

func (f *fakeUpdater) Upgrades(context.Context) ([]winget.Upgrade, error) {
	return []winget.Upgrade{
		{Name: "Git", ID: "Git.Git", Installed: "2.50.0", Available: "2.56.1"},
		{Name: "Node.js", ID: "OpenJS.NodeJS.22", Installed: "22.1", Available: "22.2"},
		{Name: "Not vulnerable", ID: "A.B", Installed: "1", Available: "2"},
	}, nil
}

func (f *fakeUpdater) Upgrade(_ context.Context, id string) error {
	f.ran = append(f.ran, id)
	return f.errs[id]
}

// runFixWith runs `fix` against fakes; Git loses its CVE once it is updated.
func runFixWith(t *testing.T, up *fakeUpdater, interactive bool, input string, args ...string) (string, error) {
	t.Helper()
	color.NoColor = true
	oldUp, oldScan, oldInter := newUpdater, scanNow, isInteractive
	t.Cleanup(func() { newUpdater, scanNow, isInteractive = oldUp, oldScan, oldInter })
	newUpdater = func(*cobra.Command) (updater, error) { return up, nil }
	isInteractive = func() bool { return interactive }
	scanNow = func(*cobra.Command) (*scanengine.ScanResult, error) {
		r := &scanengine.ScanResult{Remediation: map[string]scanengine.Remediation{"Acrobat": {UpdateURL: "https://get.adobe.com/"}}}
		add := func(name, version string, vulnerable bool, kev string) {
			r.Checked = append(r.Checked, store.CheckedApp{Name: name, Version: version, Product: name, OK: true})
			if vulnerable {
				r.Findings = append(r.Findings, store.Finding{AppName: name, AppVersion: version, Product: name, CVEID: "CVE-" + name, Severity: "critical", KEVAdded: kev})
			}
		}
		gitDone := slices.Contains(up.ran, "Git.Git") && up.errs["Git.Git"] == nil
		add("Git", map[bool]string{false: "2.50.0", true: "2.56.1"}[gitDone], !gitDone, "2026-01-01")
		add("Node.js", "22.1", true, "")
		add("Acrobat", "20", true, "")
		return r, nil
	}
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetIn(strings.NewReader(input))
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"fix"}, args...))
	err := root.Execute()
	return out.String(), err
}

func wantAll(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
}

func TestFix_UpdatesOnlyTheChosenAppAndVerifies(t *testing.T) {
	up := &fakeUpdater{}
	out, err := runFixWith(t, up, true, "1\n")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !slices.Equal(up.ran, []string{"Git.Git"}) {
		t.Errorf("updated %v", up.ran)
	}
	wantAll(t, out, "2.50.0 → 2.56.1", "attackers", "Acrobat 20", "https://get.adobe.com/", "✓ Git", "mr-ducksafe card")
	if strings.Contains(out, "Not vulnerable") {
		t.Errorf("offered an app without vulnerabilities:\n%s", out)
	}
}

func TestFix_NothingHappensWithoutAChoice(t *testing.T) {
	for name, tc := range map[string]struct {
		interactive bool
		input       string
		args        []string
		wantErr     bool
	}{
		"enter":         {true, "\n", nil, false},
		"end of input":  {true, "", nil, false},
		"invalid":       {true, "9\nx\n1-2\n", nil, false},
		"dry run":       {false, "all\n", []string{"--dry-run"}, false},
		"not a console": {false, "all\n", nil, true},
	} {
		up := &fakeUpdater{}
		out, err := runFixWith(t, up, tc.interactive, tc.input, tc.args...)
		if len(up.ran) != 0 {
			t.Errorf("%s: updated %v", name, up.ran)
		}
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err = %v\n%s", name, err, out)
		}
	}
}

func TestFix_ReportsFailuresAndUpdatesThatDidNotHelp(t *testing.T) {
	up := &fakeUpdater{errs: map[string]error{"Git.Git": &winget.ExitError{Code: 0x8A150101}}}
	out, err := runFixWith(t, up, true, "all\n")
	if err == nil {
		t.Error("want an error when something is still vulnerable")
	}
	if !slices.Equal(up.ran, []string{"Git.Git", "OpenJS.NodeJS.22"}) {
		t.Errorf("one failure must not stop the others: %v", up.ran)
	}
	// winget claimed success for Node.js, but the version did not change.
	wantAll(t, out, "✗ Git", "running", "! Node.js", "still 22.1")
	if strings.Contains(out, "✓") {
		t.Errorf("claimed success:\n%s", out)
	}
}

func TestFix_AppFilter(t *testing.T) {
	up := &fakeUpdater{}
	if out, _ := runFixWith(t, up, true, "all\n", "--app", "GIT"); !slices.Equal(up.ran, []string{"Git.Git"}) {
		t.Errorf("updated %v\n%s", up.ran, out)
	}
}

func TestParseChoice(t *testing.T) {
	for in, want := range map[string][]int{"1,3": {0, 2}, " 3 1 3 ": {2, 0}, "ALL": {0, 1, 2}, "hepsi": {0, 1, 2}, "": nil, "iptal": nil} {
		if got, ok := parseChoice(in, 3); !ok || !slices.Equal(got, want) {
			t.Errorf("%q = %v, %v", in, got, ok)
		}
	}
	for _, in := range []string{"0", "4", "1,x", "1-3", ",", "-1"} {
		if got, ok := parseChoice(in, 3); ok {
			t.Errorf("%q accepted as %v", in, got)
		}
	}
}

func TestWingetReason(t *testing.T) {
	if got := wingetReason(&winget.ExitError{Code: 0x8A15FFFF}); !strings.Contains(got, "0x8A15FFFF") {
		t.Errorf("unknown code = %q", got)
	}
	if got := wingetReason(errors.New("boom")); got != "boom" {
		t.Errorf("other error = %q", got)
	}
}
