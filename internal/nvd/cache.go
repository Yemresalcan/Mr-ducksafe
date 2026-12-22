package nvd

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	cacheTTL = 24 * time.Hour
	// cacheSchema must change whenever record, or the rules in newRecord, do.
	cacheSchema = 1
)

type cacheFile struct {
	Schema    int       `json:"schema"`
	CPE       string    `json:"cpe"`
	FetchedAt time.Time `json:"fetchedAt"`
	Records   []record  `json:"records"`
}

func (c *Client) cachePath(cpe string) string {
	sum := sha256.Sum256([]byte(cpe))
	return filepath.Join(c.cacheDir, "nvd-"+hex.EncodeToString(sum[:8])+".json.gz")
}

// readCache returns the stored records if they are complete and fresh. Any
// problem with the file simply means a new download.
func (c *Client) readCache(cpe string) ([]record, bool) {
	if c.cacheDir == "" {
		return nil, false
	}
	f, err := os.Open(c.cachePath(cpe))
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, false
	}
	var cf cacheFile
	if err := json.NewDecoder(gz).Decode(&cf); err != nil {
		return nil, false
	}
	age := c.now().Sub(cf.FetchedAt)
	if cf.Schema != cacheSchema || cf.CPE != cpe || age < 0 || age >= cacheTTL {
		return nil, false
	}
	return cf.Records, true
}

// writeCache is best effort: a scan must not fail because of its cache. The
// file is renamed into place so a crash never leaves a half-written entry.
func (c *Client) writeCache(cpe string, records []record) {
	if c.cacheDir == "" || os.MkdirAll(c.cacheDir, 0o750) != nil {
		return
	}
	tmp, err := os.CreateTemp(c.cacheDir, "nvd-*.tmp")
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after the rename
	gz := gzip.NewWriter(tmp)
	encErr := json.NewEncoder(gz).Encode(cacheFile{
		Schema: cacheSchema, CPE: cpe, FetchedAt: c.now(), Records: records,
	})
	gzErr := gz.Close()
	closeErr := tmp.Close()
	if encErr != nil || gzErr != nil || closeErr != nil {
		return
	}
	_ = os.Rename(tmp.Name(), c.cachePath(cpe))
}
