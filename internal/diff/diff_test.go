package diff

import (
	"testing"

	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

func app(product string, ok bool) store.CheckedApp { return store.CheckedApp{Product: product, OK: ok} }

func finding(name, product, cve string) store.Finding {
	return store.Finding{AppName: name, Product: product, CVEID: cve}
}

func TestCompare(t *testing.T) {
	older := Snapshot{
		Checked: []store.CheckedApp{app("firefox", true), app("vlc", true), app("git", true), app("node", false)},
		Findings: []store.Finding{
			finding("Mozilla Firefox 100", "firefox", "CVE-OPEN"),
			finding("Mozilla Firefox 100", "firefox", "CVE-FIXED"),
			finding("VLC", "vlc", "CVE-REMOVED"),
			finding("Git", "git", "CVE-UNKNOWN"),
		},
	}
	newer := Snapshot{
		Checked: []store.CheckedApp{app("firefox", true), app("git", false), app("node", true), app("zoom", true)},
		Findings: []store.Finding{
			finding("Mozilla Firefox 101", "firefox", "CVE-OPEN"), // renamed by its update
			finding("Zoom", "zoom", "CVE-NEW"),
			finding("Node", "node", "CVE-UNKNOWN-2"), // could not be checked before
		},
	}
	r := Compare(older, newer)
	for _, tc := range []struct {
		name string
		got  []store.Finding
		want []string
	}{
		{"new", r.New, []string{"CVE-NEW"}},
		{"fixed", r.Fixed, []string{"CVE-FIXED"}},
		{"removed", r.Removed, []string{"CVE-REMOVED"}},
		{"open", r.Open, []string{"CVE-OPEN"}},
		{"unknown", r.Unknown, []string{"CVE-UNKNOWN", "CVE-UNKNOWN-2"}},
	} {
		if len(tc.got) != len(tc.want) {
			t.Errorf("%s = %+v, want %v", tc.name, tc.got, tc.want)
			continue
		}
		for i, id := range tc.want {
			if tc.got[i].CVEID != id {
				t.Errorf("%s[%d] = %s, want %s", tc.name, i, tc.got[i].CVEID, id)
			}
		}
	}
}

// Two installs of one product: it is fixed only when no install is affected.
func TestCompare_SideBySideInstalls(t *testing.T) {
	r := Compare(
		Snapshot{Checked: []store.CheckedApp{app("python", true), app("python", true)},
			Findings: []store.Finding{finding("Python 3.11", "python", "CVE-1"), finding("Python 3.12", "python", "CVE-1")}},
		Snapshot{Checked: []store.CheckedApp{app("python", true), app("python", true)},
			Findings: []store.Finding{finding("Python 3.11", "python", "CVE-1")}},
	)
	if len(r.Open) != 1 || len(r.Fixed) != 0 {
		t.Errorf("open = %d, fixed = %d", len(r.Open), len(r.Fixed))
	}
}
