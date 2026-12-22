// Package scanengine scanner, matcher, osv ve store'u orkestre eder.
package scanengine

import (
	"time"

	"github.com/yemresalcan/mr-ducksafe/internal/scanner"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// Remediation bir uygulamanın güncelleme rehberi (sunum verisi, persist edilmez).
type Remediation struct {
	WingetID  string
	UpdateURL string
}

// ScanResult tek bir taramanın özet sonucu.
type ScanResult struct {
	ScanID      int64
	StartedAt   time.Time
	Finished    time.Time
	Apps        []scanner.InstalledApp
	Findings    []store.Finding    // most urgent first
	Checked     []store.CheckedApp // matched apps and whether their lookup worked
	Unmatched   []scanner.InstalledApp
	Warnings    []ScanError
	Remediation map[string]Remediation // appName → güncelleme rehberi
}

// Stage scan içindeki bir aşamayı belirtir.
type Stage string

const (
	StageScan    Stage = "scan"
	StageMatch   Stage = "match"
	StageQuery   Stage = "query"
	StageEPSS    Stage = "epss"
	StagePersist Stage = "persist"
)

// ScanError scan akışında ortaya çıkan bir hatayı taşır.
type ScanError struct {
	Stage   Stage
	AppName string // boş olabilir
	Cause   error
	Fatal   bool
}

func (e ScanError) Error() string {
	if e.AppName == "" {
		return string(e.Stage) + ": " + e.Cause.Error()
	}
	return string(e.Stage) + " (" + e.AppName + "): " + e.Cause.Error()
}

// Incomplete lists the matched apps whose vulnerabilities could not be looked
// up. They must be reported: no findings does not mean they are safe.
func (r *ScanResult) Incomplete() []store.CheckedApp {
	var out []store.CheckedApp
	for _, a := range r.Checked {
		if !a.OK {
			out = append(out, a)
		}
	}
	return out
}

// CountBySeverity result.Findings'i severity'ye göre sayar.
func (r *ScanResult) CountBySeverity() map[string]int {
	out := map[string]int{}
	for _, f := range r.Findings {
		out[f.Severity]++
	}
	return out
}
