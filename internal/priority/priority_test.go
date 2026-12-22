package priority

import (
	"slices"
	"testing"

	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

func TestCompare(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	got := []store.Finding{
		{CVEID: "critical", Severity: "critical", EPSS: p(0.01)},
		{CVEID: "high", Severity: "high"},
		{CVEID: "likely-medium", Severity: "medium", EPSS: p(0.40)},
		{CVEID: "critical-higher-epss", Severity: "critical", EPSS: p(0.05)},
		{CVEID: "exploited-low", Severity: "low", KEVAdded: "2026-01-01"},
	}
	slices.SortStableFunc(got, Compare)
	want := []string{"exploited-low", "likely-medium", "critical-higher-epss", "critical", "high"}
	for i, id := range want {
		if got[i].CVEID != id {
			t.Fatalf("position %d = %s, want %s", i, got[i].CVEID, id)
		}
	}
}
