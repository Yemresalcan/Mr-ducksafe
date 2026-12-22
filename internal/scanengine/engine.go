package scanengine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/yemresalcan/mr-ducksafe/internal/matcher"
	"github.com/yemresalcan/mr-ducksafe/internal/priority"
	"github.com/yemresalcan/mr-ducksafe/internal/scanner"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/vuln"
)

const defaultConcurrency = 5

// ErrNothingChecked means every vulnerability lookup failed.
var ErrNothingChecked = errors.New("no application could be checked")

// ExploitScorer returns the exploit probability of the CVEs it knows.
type ExploitScorer interface {
	Scores(ctx context.Context, cveIDs []string) (map[string]float64, error)
}

// Engine scan akışını orkestre eder.
type Engine struct {
	Scanner     scanner.Scanner
	Matcher     matcher.Matcher
	OSV         vuln.Client
	Store       store.Store
	EPSS        ExploitScorer // optional
	Concurrency int
}

// New verilen bağımlılıklarla yeni Engine oluşturur.
func New(s scanner.Scanner, m matcher.Matcher, o vuln.Client, st store.Store) *Engine {
	return &Engine{
		Scanner:     s,
		Matcher:     m,
		OSV:         o,
		Store:       st,
		Concurrency: defaultConcurrency,
	}
}

type matchedApp struct {
	app scanner.InstalledApp
	id  matcher.Identifier
}

// Run tek bir scan döngüsünü yürütür ve sonucu döndürür.
// progress nil değilse her aşamada event yayınlar; receiver yoksa engellemez.
func (e *Engine) Run(ctx context.Context, progress chan<- Progress) (*ScanResult, error) {
	started := time.Now()
	host, _ := os.Hostname()

	scanID, err := e.Store.SaveScan(ctx, store.Scan{
		StartedAt: started,
		Host:      host,
		OS:        runtime.GOOS,
		Status:    store.StatusRunning,
	})
	if err != nil {
		return nil, err
	}

	result := &ScanResult{ScanID: scanID, StartedAt: started, Remediation: map[string]Remediation{}}

	apps, err := e.Scanner.Scan(ctx)
	if err != nil {
		result.Warnings = append(result.Warnings, ScanError{Stage: StageScan, Cause: err, Fatal: true})
		_ = e.Store.UpdateScanStatus(ctx, scanID, store.StatusFailed, time.Now())
		result.Finished = time.Now()
		return result, err
	}
	result.Apps = apps
	emit(progress, Progress{Stage: StageScan, Done: len(apps), Total: len(apps), Message: "scan complete"})

	var toQuery []matchedApp
	for _, app := range apps {
		id, conf, mErr := e.Matcher.Match(ctx, app)
		if mErr != nil {
			result.Warnings = append(result.Warnings, ScanError{Stage: StageMatch, AppName: app.Name, Cause: mErr})
			continue
		}
		if conf == matcher.ConfidenceNone {
			result.Unmatched = append(result.Unmatched, app)
			continue
		}
		toQuery = append(toQuery, matchedApp{app: app, id: id})
		if id.WingetID != "" || id.UpdateURL != "" {
			result.Remediation[app.Name] = Remediation{WingetID: id.WingetID, UpdateURL: id.UpdateURL}
		}
	}
	emit(progress, Progress{Stage: StageMatch, Done: len(toQuery), Total: len(apps), Message: "matching complete"})

	findings, checked, queryWarnings := e.queryAll(ctx, scanID, toQuery, progress)
	result.Checked = checked
	result.Warnings = append(result.Warnings, queryWarnings...)
	if len(checked) > 0 && len(result.Incomplete()) == len(checked) {
		_ = e.Store.UpdateScanStatus(ctx, scanID, store.StatusFailed, time.Now())
		result.Finished = time.Now()
		err := ErrNothingChecked
		if len(queryWarnings) > 0 {
			err = fmt.Errorf("%w: %w", err, queryWarnings[0].Cause)
		}
		return result, err
	}
	if err := e.addScores(ctx, findings); err != nil {
		result.Warnings = append(result.Warnings, ScanError{Stage: StageEPSS, Cause: err})
	}
	slices.SortFunc(findings, priority.Order)
	result.Findings = findings

	err = e.Store.AppendFindings(ctx, scanID, findings)
	if err == nil {
		err = e.Store.SaveCheckedApps(ctx, scanID, checked)
	}
	if err != nil {
		result.Warnings = append(result.Warnings, ScanError{Stage: StagePersist, Cause: err, Fatal: true})
		_ = e.Store.UpdateScanStatus(ctx, scanID, store.StatusFailed, time.Now())
		result.Finished = time.Now()
		return result, err
	}

	finished := time.Now()
	if err := e.Store.UpdateScanStatus(ctx, scanID, store.StatusSuccess, finished); err != nil {
		result.Warnings = append(result.Warnings, ScanError{Stage: StagePersist, Cause: err})
	}
	result.Finished = finished
	emit(progress, Progress{Stage: StagePersist, Done: len(findings), Total: len(findings), Message: "done"})

	return result, nil
}

func (e *Engine) queryAll(ctx context.Context, scanID int64, items []matchedApp, progress chan<- Progress) ([]store.Finding, []store.CheckedApp, []ScanError) {
	checked := make([]store.CheckedApp, len(items))
	for i, it := range items {
		checked[i] = store.CheckedApp{Name: it.app.Name, Version: it.app.Version, Product: it.id.Value}
	}
	var (
		findings []store.Finding
		done     int
		warnings []ScanError
		mu       sync.Mutex
	)

	conc := e.Concurrency
	if conc <= 0 {
		conc = defaultConcurrency
	}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup

dispatch:
	for i, item := range items {
		select {
		case <-ctx.Done():
			// Stop launching new queries; a bare break would only leave the
			// select and start a goroutine without holding a semaphore slot.
			break dispatch
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(idx int, m matchedApp) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					warnings = append(warnings, ScanError{Stage: StageQuery, AppName: m.app.Name, Cause: fmt.Errorf("panic: %v", r)})
					mu.Unlock()
				}
				<-sem
			}()

			queryVersion := m.id.Version
			if queryVersion == "" {
				queryVersion = m.app.Version
			}
			vulns, err := e.OSV.Query(ctx, m.id, queryVersion)
			mu.Lock()
			if err != nil {
				warnings = append(warnings, ScanError{Stage: StageQuery, AppName: m.app.Name, Cause: err})
			} else {
				checked[idx].OK = true
				for _, v := range vulns {
					findings = append(findings, store.Finding{
						ScanID:       scanID,
						AppName:      m.app.Name,
						AppVersion:   m.app.Version,
						CVEID:        v.ID,
						Severity:     string(v.Severity),
						FixedVersion: firstOr(v.FixedVersions, ""),
						Summary:      v.Summary,
						References:   v.References,
						Product:      m.id.Value,
						KEVAdded:     v.KEVAdded,
					})
				}
			}
			done++
			n := done
			mu.Unlock()
			emit(progress, Progress{Stage: StageQuery, Done: n, Total: len(items)})
		}(i, item)
	}
	wg.Wait()
	return findings, checked, warnings
}

// addScores fills in the exploit probability of each finding.
func (e *Engine) addScores(ctx context.Context, findings []store.Finding) error {
	if e.EPSS == nil || len(findings) == 0 {
		return nil
	}
	ids := make([]string, len(findings))
	for i, f := range findings {
		ids[i] = f.CVEID
	}
	scores, err := e.EPSS.Scores(ctx, ids)
	if err != nil {
		return err
	}
	for i := range findings {
		if p, ok := scores[findings[i].CVEID]; ok {
			findings[i].EPSS = &p
		}
	}
	return nil
}

func firstOr(s []string, def string) string {
	if len(s) > 0 {
		return s[0]
	}
	return def
}

func emit(ch chan<- Progress, p Progress) {
	if ch == nil {
		return
	}
	select {
	case ch <- p:
	default: // receiver hazır değilse drop et
	}
}
