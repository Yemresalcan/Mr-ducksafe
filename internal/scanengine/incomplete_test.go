package scanengine

import (
	"context"
	"errors"
	"testing"

	"github.com/yemresalcan/mr-ducksafe/internal/matcher"
	"github.com/yemresalcan/mr-ducksafe/internal/scanner"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/vuln"
)

type nameMatcher struct{}

func (nameMatcher) Match(_ context.Context, app scanner.InstalledApp) (matcher.Identifier, matcher.MatchConfidence, error) {
	return matcher.Identifier{Type: matcher.IdentifierTypeCPE, Value: app.Name}, matcher.ConfidenceHigh, nil
}

type partialSource struct{}

func (partialSource) Query(_ context.Context, id matcher.Identifier, _ string) ([]vuln.Vulnerability, error) {
	if id.Value == "Broken" {
		return nil, errors.New("NVD status 503")
	}
	return []vuln.Vulnerability{
		{ID: "CVE-1", Severity: vuln.SeverityCritical},
		{ID: "CVE-2", Severity: vuln.SeverityLow, KEVAdded: "2026-01-01"},
	}, nil
}

type fakeScorer struct{ err error }

func (f fakeScorer) Scores(context.Context, []string) (map[string]float64, error) {
	return map[string]float64{"CVE-1": 0.02}, f.err
}

func TestEngine_Run_ReportsAppsThatCouldNotBeChecked(t *testing.T) {
	st := newMemoryStore(t)
	eng := New(&fakeScanner{apps: []scanner.InstalledApp{{Name: "Fine", Version: "1"}, {Name: "Broken", Version: "2"}}},
		nameMatcher{}, partialSource{}, st)
	eng.EPSS = fakeScorer{}
	res, err := eng.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if inc := res.Incomplete(); len(inc) != 1 || inc[0].Name != "Broken" {
		t.Errorf("Incomplete = %+v", inc)
	}
	if len(res.Findings) != 2 || res.Findings[0].CVEID != "CVE-2" {
		t.Fatalf("exploited CVE should come first: %+v", res.Findings)
	}
	if p := res.Findings[1].EPSS; p == nil || *p != 0.02 {
		t.Errorf("EPSS not applied: %v", p)
	}

	apps, err := st.CheckedApps(context.Background(), res.ScanID)
	if err != nil || len(apps) != 2 || apps[0].OK || !apps[1].OK {
		t.Errorf("stored apps = %+v, %v", apps, err)
	}
	_, saved, err := st.GetScan(context.Background(), res.ScanID)
	if err != nil || len(saved) != 2 {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	for _, f := range saved {
		if f.Product != "Fine" || (f.CVEID == "CVE-2") != (f.KEVAdded != "") || (f.CVEID == "CVE-1") != (f.EPSS != nil) {
			t.Errorf("finding lost data: %+v", f)
		}
	}
}

func TestEngine_Run_AllLookupsFailed(t *testing.T) {
	st := newMemoryStore(t)
	eng := New(&fakeScanner{apps: []scanner.InstalledApp{{Name: "Broken", Version: "2"}}}, nameMatcher{}, partialSource{}, st)
	res, err := eng.Run(context.Background(), nil)
	if !errors.Is(err, ErrNothingChecked) {
		t.Fatalf("err = %v", err)
	}
	if sc, _, _ := st.GetScan(context.Background(), res.ScanID); sc.Status != store.StatusFailed {
		t.Errorf("status = %s", sc.Status)
	}
}

func TestEngine_Run_EPSSFailureIsOnlyAWarning(t *testing.T) {
	eng := New(&fakeScanner{apps: []scanner.InstalledApp{{Name: "Fine", Version: "1"}}}, nameMatcher{}, partialSource{}, newMemoryStore(t))
	eng.EPSS = fakeScorer{err: errors.New("offline")}
	res, err := eng.Run(context.Background(), nil)
	if err != nil || len(res.Findings) != 2 || len(res.Warnings) != 1 || res.Warnings[0].Stage != StageEPSS {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}
