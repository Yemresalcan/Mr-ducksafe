package nvd

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yemresalcan/mr-ducksafe/internal/vuln"
)

// --- NVD JSON şeması (sadeleştirilmiş) ---

type nvdResponse struct {
	TotalResults    int `json:"totalResults"`
	Vulnerabilities []struct {
		CVE nvdCVE `json:"cve"`
	} `json:"vulnerabilities"`
}

type nvdCVE struct {
	ID             string `json:"id"`
	Published      string `json:"published"`
	CISAExploitAdd string `json:"cisaExploitAdd"` // set when the CVE is in CISA's KEV catalog
	Descriptions   []struct {
		Lang  string `json:"lang"`
		Value string `json:"value"`
	} `json:"descriptions"`
	Metrics struct {
		V31 []nvdMetric `json:"cvssMetricV31"`
		V30 []nvdMetric `json:"cvssMetricV30"`
		V40 []nvdMetric `json:"cvssMetricV40"`
		V2  []nvdMetric `json:"cvssMetricV2"`
	} `json:"metrics"`
	Configurations []nvdConfig `json:"configurations"`
}

type nvdConfig struct {
	Operator string `json:"operator"`
	Nodes    []struct {
		CpeMatch []nvdCpeMatch `json:"cpeMatch"`
	} `json:"nodes"`
}

type nvdMetric struct {
	CvssData struct {
		BaseScore    float64 `json:"baseScore"`
		BaseSeverity string  `json:"baseSeverity"`
	} `json:"cvssData"`
	BaseSeverity string `json:"baseSeverity"`
}

type nvdCpeMatch struct {
	Vulnerable            bool   `json:"vulnerable"`
	Criteria              string `json:"criteria"`
	VersionStartIncluding string `json:"versionStartIncluding"`
	VersionStartExcluding string `json:"versionStartExcluding"`
	VersionEndIncluding   string `json:"versionEndIncluding"`
	VersionEndExcluding   string `json:"versionEndExcluding"`
}

// record is the part of a CVE needed to check one product; this is also what
// the disk cache stores (a raw page is ~13 MB).
type record struct {
	ID       string         `json:"id"`
	Summary  string         `json:"summary"`
	Severity vuln.Severity  `json:"severity"`
	KEVAdded string         `json:"kevAdded,omitempty"`
	Ranges   []versionRange `json:"ranges"`
}

// versionRange is either an exact Version or a set of bounds; all fields
// empty means every version is affected.
type versionRange struct {
	Version        string `json:"version,omitempty"`
	StartIncluding string `json:"startIncluding,omitempty"`
	StartExcluding string `json:"startExcluding,omitempty"`
	EndIncluding   string `json:"endIncluding,omitempty"`
	EndExcluding   string `json:"endExcluding,omitempty"`
}

// CPE 2.3 attribute positions.
const (
	cpePart = iota + 2
	cpeVendor
	cpeProduct
	cpeVersion
	cpeUpdate
	_ // edition
	_ // language
	_ // sw_edition
	cpeTargetSW
)

// cpeAttr returns one attribute of a CPE 2.3 name ("" when absent).
func cpeAttr(cpe string, i int) string {
	parts := strings.Split(cpe, ":")
	if i < len(parts) {
		return parts[i]
	}
	return ""
}

var preRelease = regexp.MustCompile(`^(alpha|beta|rc|pre|dev)`)

// unversionedMaxAge limits records that claim "every version" is affected.
// Those are entries NVD never added version data to; without a limit a CVE
// from 2007 would be reported for a browser released this year.
const unversionedMaxAge = 2 * 365 * 24 * time.Hour

// newRecord keeps the ranges of cve that can apply to cpe on Windows.
func newRecord(cve nvdCVE, cpe string, now time.Time) (record, bool) {
	published, err := time.Parse("2006-01-02T15:04:05", strings.SplitN(cve.Published, ".", 2)[0])
	stale := err == nil && now.Sub(published) > unversionedMaxAge
	r := record{
		ID:       cve.ID,
		Summary:  englishDesc(cve),
		Severity: severityOf(cve),
		KEVAdded: cve.CISAExploitAdd,
	}
	for _, conf := range cve.Configurations {
		if conf.excludesWindows() {
			continue
		}
		for _, node := range conf.Nodes {
			for _, m := range node.CpeMatch {
				if vr, ok := m.rangeFor(cpe); ok && (vr != (versionRange{}) || !stale) {
					r.Ranges = append(r.Ranges, vr)
				}
			}
		}
	}
	return r, len(r.Ranges) > 0
}

// excludesWindows reports configurations such as "Chrome running on Android":
// an AND with a list of operating systems that does not include Windows.
func (c nvdConfig) excludesWindows() bool {
	if c.Operator != "AND" {
		return false
	}
	for _, node := range c.Nodes {
		if len(node.CpeMatch) == 0 {
			continue
		}
		otherOSOnly := true
		for _, m := range node.CpeMatch {
			if cpeAttr(m.Criteria, cpePart) != "o" ||
				cpeAttr(m.Criteria, cpeVendor) == "microsoft" {
				otherOSOnly = false
				break
			}
		}
		if otherOSOnly {
			return true
		}
	}
	return false
}

// rangeFor converts a match criterion into the versions of cpe it covers.
func (m nvdCpeMatch) rangeFor(cpe string) (versionRange, bool) {
	if !m.Vulnerable ||
		cpeAttr(m.Criteria, cpeVendor) != cpeAttr(cpe, cpeVendor) ||
		cpeAttr(m.Criteria, cpeProduct) != cpeAttr(cpe, cpeProduct) {
		return versionRange{}, false
	}
	switch sw := cpeAttr(m.Criteria, cpeTargetSW); {
	case sw == "", sw == "*", sw == "-", strings.HasPrefix(sw, "windows"):
	default:
		return versionRange{}, false // android, iphone_os, macos...
	}

	vr := versionRange{
		StartIncluding: m.VersionStartIncluding,
		StartExcluding: m.VersionStartExcluding,
		EndIncluding:   m.VersionEndIncluding,
		EndExcluding:   m.VersionEndExcluding,
	}
	if vr != (versionRange{}) {
		return vr, true
	}
	switch v := cpeAttr(m.Criteria, cpeVersion); v {
	case "", "*":
		return vr, true // every version
	case "-":
		// "-" is CPE's "not applicable": NVD does not know the version. It
		// is used for old, protocol-level CVEs and matches no real version.
		return versionRange{}, false
	default:
		if preRelease.MatchString(cpeAttr(m.Criteria, cpeUpdate)) {
			return versionRange{}, false // 3.12.0 rc1 is not 3.12.0
		}
		vr.Version = v
		return vr, true
	}
}

// affects reports whether version v is vulnerable, and the versions that fix it.
func (r record) affects(v string) (fixed []string, affected bool) {
	seen := map[string]bool{}
	for _, vr := range r.Ranges {
		if !vr.contains(v) {
			continue
		}
		affected = true
		if f := vr.EndExcluding; f != "" && !seen[f] {
			fixed = append(fixed, f)
			seen[f] = true
		}
	}
	return fixed, affected
}

func (vr versionRange) contains(v string) bool {
	switch {
	case vr.Version != "":
		return compareVersions(v, vr.Version) == 0
	case vr.StartIncluding != "" && compareVersions(v, vr.StartIncluding) < 0,
		vr.StartExcluding != "" && compareVersions(v, vr.StartExcluding) <= 0,
		vr.EndIncluding != "" && compareVersions(v, vr.EndIncluding) > 0,
		vr.EndExcluding != "" && compareVersions(v, vr.EndExcluding) >= 0:
		return false
	}
	return true
}

var versionRe = regexp.MustCompile(`\d+(\.\d+)*`)

// firstVersion drops text around the number: "ad 9.6.1" → "9.6.1".
func firstVersion(s string) string { return versionRe.FindString(s) }

// compareVersions iki version string'ini sayısal segment bazında karşılaştırır.
// -1: a<b, 0: a==b, 1: a>b
func compareVersions(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(as) {
			av, _ = strconv.Atoi(numericPrefix(as[i]))
		}
		if i < len(bs) {
			bv, _ = strconv.Atoi(numericPrefix(bs[i]))
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

// numericPrefix "6099abc" → "6099", "abc" → "".
func numericPrefix(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

func englishDesc(cve nvdCVE) string {
	for _, d := range cve.Descriptions {
		if d.Lang == "en" {
			return d.Value
		}
	}
	if len(cve.Descriptions) > 0 {
		return cve.Descriptions[0].Value
	}
	return ""
}

func severityOf(cve nvdCVE) vuln.Severity {
	sev := ""
	switch {
	case len(cve.Metrics.V31) > 0:
		sev = pickSeverity(cve.Metrics.V31[0])
	case len(cve.Metrics.V30) > 0:
		sev = pickSeverity(cve.Metrics.V30[0])
	case len(cve.Metrics.V40) > 0:
		sev = pickSeverity(cve.Metrics.V40[0])
	case len(cve.Metrics.V2) > 0:
		sev = pickSeverity(cve.Metrics.V2[0])
	}
	switch strings.ToUpper(sev) {
	case "CRITICAL":
		return vuln.SeverityCritical
	case "HIGH":
		return vuln.SeverityHigh
	case "MEDIUM":
		return vuln.SeverityMedium
	case "LOW":
		return vuln.SeverityLow
	default:
		return vuln.SeverityUnknown
	}
}

func pickSeverity(m nvdMetric) string {
	if m.CvssData.BaseSeverity != "" {
		return m.CvssData.BaseSeverity
	}
	return m.BaseSeverity
}
