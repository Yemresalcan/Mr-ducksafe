package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// filterByApp sonucu sadece adı filtreyi (case-insensitive) içeren
// uygulamanın bulgularına daraltır.
func filterByApp(r *scanengine.ScanResult, filter string) *scanengine.ScanResult {
	f := strings.ToLower(filter)
	out := *r // sığ kopya; slice'ları aşağıda değiştiriyoruz
	var findings []store.Finding
	for _, fn := range r.Findings {
		if strings.Contains(strings.ToLower(fn.AppName), f) {
			findings = append(findings, fn)
		}
	}
	out.Findings = findings
	out.Checked = nil
	for _, a := range r.Checked {
		if strings.Contains(strings.ToLower(a.Name), f) {
			out.Checked = append(out.Checked, a)
		}
	}
	return &out
}

func writeTable(w io.Writer, r *scanengine.ScanResult, opts Options) error {
	if opts.NoColor {
		color.NoColor = true
	}

	if opts.AppFilter != "" {
		r = filterByApp(r, opts.AppFilter)
	}

	counts := r.CountBySeverity()
	fmt.Fprintln(w, i18n.Tf("tbl.title", r.ScanID, len(r.Apps), len(r.Unmatched)))
	fmt.Fprintf(w, "%s %s %d  %s %d  %s %d  %s %d\n\n",
		i18n.T("tbl.findings"),
		color.RedString(i18n.T("tbl.critical")), counts["critical"],
		color.HiRedString(i18n.T("tbl.high")), counts["high"],
		color.YellowString(i18n.T("tbl.medium")), counts["medium"],
		color.BlueString(i18n.T("tbl.low")), counts["low"],
	)

	if opts.AppFilter != "" && len(r.Findings) == 0 && len(r.Checked) == 0 {
		fmt.Fprintln(w, i18n.Tf("tbl.nosuchapp", opts.AppFilter))
	} else if len(r.Findings) == 0 && len(r.Incomplete()) > 0 {
		// Not clean, just unknown: explained below.
	} else if len(r.Findings) == 0 {
		fmt.Fprintln(w, color.GreenString(i18n.T("tbl.none")))
	} else {
		t := tablewriter.NewWriter(w)
		t.Header([]string{"Sev", i18n.T("tbl.h.exploit"), i18n.T("tbl.h.app"), i18n.T("tbl.h.ver"), "CVE", i18n.T("tbl.h.fix"), i18n.T("tbl.h.sum")})

		for _, f := range r.Findings {
			summary := f.Summary
			if len(summary) > 70 {
				summary = summary[:67] + "..."
			}
			_ = t.Append([]string{
				colorSeverity(f.Severity), exploitCell(f),
				f.AppName, f.AppVersion, f.CVEID, f.FixedVersion, summary,
			})
		}
		_ = t.Render()
	}

	if opts.ShowUnmatched && len(r.Unmatched) > 0 {
		fmt.Fprintln(w, i18n.Tf("tbl.unmatched", len(r.Unmatched)))
		for _, u := range r.Unmatched {
			fmt.Fprintf(w, "  - %s %s (%s)\n", u.Name, u.Version, u.Publisher)
		}
	}

	writeIncomplete(w, r)
	if len(r.Warnings) > 0 {
		fmt.Fprintln(w, i18n.Tf("tbl.warnings", len(r.Warnings)))
	}
	return nil
}

// exploitCell is "KEV" for exploited CVEs, otherwise the EPSS probability.
func exploitCell(f store.Finding) string {
	switch {
	case f.KEVAdded != "":
		return "KEV"
	case f.EPSS != nil:
		return fmt.Sprintf("%.1f%%", *f.EPSS*100)
	}
	return ""
}

func colorSeverity(s string) string {
	switch s {
	case "critical":
		return color.RedString(i18n.T("sev.critical"))
	case "high":
		return color.HiRedString(i18n.T("sev.high"))
	case "medium":
		return color.YellowString(i18n.T("sev.medium"))
	case "low":
		return color.BlueString(i18n.T("sev.low"))
	default:
		return color.WhiteString(i18n.T("sev.unknown"))
	}
}
