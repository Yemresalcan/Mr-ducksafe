// Package diff compares two scans.
package diff

import (
	"slices"

	"github.com/yemresalcan/mr-ducksafe/internal/priority"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// Snapshot is what one scan checked and found.
type Snapshot struct {
	Checked  []store.CheckedApp
	Findings []store.Finding
}

// Result sorts every finding of two scans into one group.
type Result struct {
	New     []store.Finding // only in the newer scan
	Fixed   []store.Finding // gone, and the application was checked again
	Removed []store.Finding // gone together with the application
	Open    []store.Finding // in both scans
	Unknown []store.Finding // the application could not be checked in one of the scans
}

// Findings are compared per product, not per application name: names often
// contain the version ("Mozilla Firefox 121.0") and change with every update.
type key struct{ product, cve string }

type state struct{ present, ok bool }

// Compare reports what changed between an older and a newer scan.
func Compare(older, newer Snapshot) Result {
	oldState, newState := states(older.Checked), states(newer.Checked)
	oldBy, newBy := index(older.Findings), index(newer.Findings)

	var r Result
	for k, f := range newBy {
		_, known := oldBy[k]
		switch st := oldState[k.product]; {
		case known:
			r.Open = append(r.Open, f)
		case st.present && !st.ok:
			r.Unknown = append(r.Unknown, f)
		default:
			r.New = append(r.New, f)
		}
	}
	for k, f := range oldBy {
		if _, still := newBy[k]; still {
			continue
		}
		switch st := newState[k.product]; {
		case !st.present:
			r.Removed = append(r.Removed, f)
		case !st.ok:
			r.Unknown = append(r.Unknown, f)
		default:
			r.Fixed = append(r.Fixed, f)
		}
	}
	for _, list := range [][]store.Finding{r.New, r.Fixed, r.Removed, r.Open, r.Unknown} {
		slices.SortFunc(list, priority.Order)
	}
	return r
}

// states merges apps that share a product; one failed lookup makes it unknown.
func states(apps []store.CheckedApp) map[string]state {
	m := map[string]state{}
	for _, a := range apps {
		prev, seen := m[a.Product]
		m[a.Product] = state{present: true, ok: a.OK && (!seen || prev.ok)}
	}
	return m
}

func index(findings []store.Finding) map[key]store.Finding {
	m := map[key]store.Finding{}
	for _, f := range findings {
		k := key{f.Product, f.CVEID}
		if _, dup := m[k]; !dup {
			m[k] = f
		}
	}
	return m
}
