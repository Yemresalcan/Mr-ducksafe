// Package priority decides which findings matter most.
package priority

import (
	"cmp"

	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// LikelyEPSS is the exploit probability from which a CVE is treated as likely
// to be exploited, ahead of its severity.
const LikelyEPSS = 0.10

var severityRank = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

// Severity orders severity names; unknown ones are 0.
func Severity(s string) int { return severityRank[s] }

// Compare is negative when a is more urgent than b: known exploited first,
// then likely to be exploited, then severity, then exploit probability.
func Compare(a, b store.Finding) int {
	if d := exploitRank(b) - exploitRank(a); d != 0 {
		return d
	}
	if d := Severity(b.Severity) - Severity(a.Severity); d != 0 {
		return d
	}
	return cmp.Compare(epss(b), epss(a))
}

// Order is Compare with ties broken by name, for a stable output.
func Order(a, b store.Finding) int {
	return cmp.Or(Compare(a, b), cmp.Compare(a.AppName, b.AppName), cmp.Compare(a.CVEID, b.CVEID))
}

// Level is the urgency of one finding: "exploited", "likely" or its severity.
func Level(f store.Finding) string {
	switch exploitRank(f) {
	case 2:
		return "exploited"
	case 1:
		return "likely"
	}
	return f.Severity
}

func exploitRank(f store.Finding) int {
	switch {
	case f.KEVAdded != "":
		return 2
	case epss(f) >= LikelyEPSS:
		return 1
	}
	return 0
}

func epss(f store.Finding) float64 {
	if f.EPSS == nil {
		return 0
	}
	return *f.EPSS
}
