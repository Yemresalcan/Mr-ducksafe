package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenSQLite_UpgradesV01Database(t *testing.T) {
	path := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "old.db"))
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE scans (id INTEGER PRIMARY KEY AUTOINCREMENT, started_at DATETIME NOT NULL, finished_at DATETIME, host TEXT, os TEXT, status TEXT NOT NULL);
		CREATE TABLE findings (id INTEGER PRIMARY KEY AUTOINCREMENT, scan_id INTEGER NOT NULL, app_name TEXT NOT NULL, app_version TEXT NOT NULL,
			cve_id TEXT NOT NULL, severity TEXT NOT NULL, fixed_version TEXT, summary TEXT, refs TEXT);
		INSERT INTO scans (started_at, host, os, status) VALUES ('2026-06-01 10:00:00', 'pc', 'windows', 'success');
		INSERT INTO findings (scan_id, app_name, app_version, cve_id, severity, summary) VALUES (1, 'A', '1', 'CVE-1', 'low', 'x');`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	for range 2 { // the second open must not try to add the columns again
		s, err := OpenSQLite(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, got, err := s.GetScan(context.Background(), 1); err != nil || len(got) != 1 || got[0].EPSS != nil {
			t.Errorf("old finding = %+v, %v", got, err)
		}
		_ = s.Close()
	}
}

func TestPrune_RemovesFindingsToo(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.SaveScan(ctx, Scan{StartedAt: time.Now().Add(-48 * time.Hour), Status: StatusSuccess})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AppendFindings(ctx, id, []Finding{{AppName: "A", CVEID: "CVE-1", Severity: "low"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCheckedApps(ctx, id, []CheckedApp{{Name: "A", OK: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PruneOlderThan(ctx, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	apps, _ := s.CheckedApps(ctx, id)
	if n, _ := s.CountFindings(ctx, id); n != 0 || len(apps) != 0 {
		t.Errorf("left behind: %d findings, %d apps", n, len(apps))
	}
}
