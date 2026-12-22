package fix

import (
	"testing"

	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/winget"
)

func scan(checked []store.CheckedApp, findings ...store.Finding) *scanengine.ScanResult {
	return &scanengine.ScanResult{Checked: checked, Findings: findings,
		Remediation: map[string]scanengine.Remediation{"Acrobat": {UpdateURL: "https://get.adobe.com/"}}}
}

func found(app, product, cve string) store.Finding {
	return store.Finding{AppName: app, AppVersion: "1", Product: product, CVEID: cve}
}

func TestPlan(t *testing.T) {
	r := scan(nil, found("Acrobat", "acro", "CVE-1"), found("Node.js", "node", "CVE-2"), found("Acrobat", "acro", "CVE-3"))
	items := Plan(r, []winget.Upgrade{{Name: "Node.js", ID: "OpenJS.NodeJS.22"}, {Name: "Other", ID: "A.B"}})
	if len(items) != 2 || items[0].Name != "Acrobat" || len(items[0].Findings) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Upgrade != nil || items[0].URL == "" {
		t.Errorf("Acrobat must be a manual update: %+v", items[0])
	}
	// The ID must be the installed package, not a different release line.
	if u := items[1].Upgrade; u == nil || u.ID != "OpenJS.NodeJS.22" {
		t.Errorf("Node.js upgrade = %+v", u)
	}
}

func TestVerify(t *testing.T) {
	app := func(name, version string, ok bool) []store.CheckedApp {
		return []store.CheckedApp{{Name: name, Version: version, Product: "go", OK: ok}}
	}
	before := scan(app("Go 1.26.3", "1.26.3", true), found("Go 1.26.3", "go", "CVE-1"), found("Go 1.26.3", "go", "CVE-2"))
	it := Plan(before, nil)[0]
	for _, tc := range []struct {
		name  string
		after *scanengine.ScanResult
		want  Outcome
	}{
		{"all closed, name changed", scan(app("Go 1.27.5", "1.27.5", true)), Outcome{true, "1.27.5", 2, 0}},
		{"one left", scan(app("Go 1.26.4", "1.26.4", true), found("Go 1.26.4", "go", "CVE-2")), Outcome{true, "1.26.4", 1, 1}},
		{"nothing changed", before, Outcome{true, "1.26.3", 0, 2}},
		{"lookup failed", scan(app("Go 1.27.5", "1.27.5", false)), Outcome{false, "1.27.5", 0, 0}},
		{"uninstalled", scan(nil), Outcome{true, "", 2, 0}},
	} {
		if got := Verify(it, before, tc.after); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
