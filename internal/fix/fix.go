// Package fix decides which vulnerable applications can be updated and
// checks afterwards whether an update really closed the vulnerabilities.
package fix

import (
	"slices"

	"github.com/yemresalcan/mr-ducksafe/internal/diff"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/winget"
)

// Item is a vulnerable application.
type Item struct {
	Name     string
	Version  string
	Product  string
	Findings []store.Finding // most urgent first
	Upgrade  *winget.Upgrade // nil when winget offers no update
	URL      string          // download page, may be empty
}

// Plan lists the vulnerable applications, most urgent first.
func Plan(r *scanengine.ScanResult, upgrades []winget.Upgrade) []Item {
	var items []Item
	at := map[string]int{}
	for _, f := range r.Findings { // already sorted by urgency
		i, ok := at[f.AppName]
		if !ok {
			i = len(items)
			at[f.AppName] = i
			it := Item{Name: f.AppName, Version: f.AppVersion, Product: f.Product, URL: r.Remediation[f.AppName].UpdateURL}
			for _, u := range upgrades {
				if u.Matches(f.AppName) {
					it.Upgrade = &u
					break
				}
			}
			items = append(items, it)
		}
		items[i].Findings = append(items[i].Findings, f)
	}
	return items
}

// Outcome is what a new scan says about an updated item.
type Outcome struct {
	Verified bool   // false: the application could not be checked again
	Version  string // version found now, "" if the application is gone
	Closed   int
	Open     int
}

// Verify compares the scans before and after an update.
func Verify(it Item, before, after *scanengine.ScanResult) Outcome {
	d := diff.Compare(
		diff.Snapshot{Checked: before.Checked, Findings: before.Findings},
		diff.Snapshot{Checked: after.Checked, Findings: after.Findings},
	)
	count := func(fs []store.Finding) int {
		n := 0
		for _, f := range fs {
			if f.Product == it.Product {
				n++
			}
		}
		return n
	}
	o := Outcome{
		Verified: count(d.Unknown) == 0,
		Closed:   count(d.Fixed) + count(d.Removed),
		Open:     count(d.Open) + count(d.New),
	}
	// Prefer the entry with the same name: two versions can be installed.
	i := slices.IndexFunc(after.Checked, func(a store.CheckedApp) bool { return a.Product == it.Product && a.Name == it.Name })
	if i < 0 {
		i = slices.IndexFunc(after.Checked, func(a store.CheckedApp) bool { return a.Product == it.Product })
	}
	if i >= 0 {
		o.Version = after.Checked[i].Version
	}
	return o
}
