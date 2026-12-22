package report

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/fatih/color"
	"github.com/yemresalcan/mr-ducksafe/internal/advice"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/priority"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// appGroup bir uygulamanın tüm bulgularının özeti.
type appGroup struct {
	name      string
	version   string
	counts    map[string]int
	worst     string
	summaries []string
	top       store.Finding // most urgent finding
	exploited []string      // CVEs known to be exploited
}

func writeSummary(w io.Writer, r *scanengine.ScanResult, opts Options) error {
	if opts.NoColor {
		color.NoColor = true
	}

	groups := groupByApp(r.Findings)

	if len(groups) == 0 {
		if len(r.Incomplete()) == 0 {
			fmt.Fprintln(w, i18n.Tf("sum.clean", color.GreenString("✓"), len(r.Apps), len(r.Checked)))
		}
		writeIncomplete(w, r)
		writeUnmatched(w, r, opts)
		return nil
	}

	fmt.Fprintf(w, "%s\n\n", i18n.Tf("sum.title",
		color.New(color.Bold).Sprintf("%d", len(groups)), len(r.Findings)))

	for _, g := range groups {
		fmt.Fprintf(w, "  %s  %s  %s\n",
			colorSeverity(g.worst),
			color.New(color.Bold).Sprint(g.name),
			color.New(color.Faint).Sprint(g.version),
		)
		fmt.Fprintf(w, "          %s\n", countsLine(g.counts))
		fmt.Fprintf(w, "          %s %s\n", color.New(color.Faint).Sprint(i18n.T("sum.urgency")), advice.Urgency(priority.Level(g.top)))
		if line := exploitLine(g); line != "" {
			fmt.Fprintf(w, "          %s %s\n", color.New(color.Faint).Sprint(i18n.T("sum.exploit")), line)
		}
		fmt.Fprintf(w, "          %s %s\n", color.New(color.Faint).Sprint(i18n.T("sum.risk")), advice.RiskLine(g.worst, g.summaries))
		fmt.Fprintf(w, "          %s %s\n\n", color.New(color.Faint).Sprint(i18n.T("sum.fix")), remediationLine(r, g.name))
	}

	writeIncomplete(w, r)
	fmt.Fprintln(w, color.New(color.Faint).Sprint(i18n.T("sum.details")))
	writeUnmatched(w, r, opts)
	return nil
}

func writeUnmatched(w io.Writer, r *scanengine.ScanResult, opts Options) {
	if len(r.Unmatched) == 0 {
		return
	}
	if !opts.ShowUnmatched {
		fmt.Fprintln(w, color.New(color.Faint).Sprint(i18n.Tf("sum.notchecked", len(r.Unmatched))))
		return
	}
	fmt.Fprintln(w, i18n.Tf("sum.unmatched", len(r.Unmatched)))
	for _, u := range r.Unmatched {
		fmt.Fprintf(w, "  - %s %s\n", u.Name, u.Version)
	}
}

// writeIncomplete names the apps whose result is unknown, so that a failed
// lookup is never mistaken for a clean one.
func writeIncomplete(w io.Writer, r *scanengine.ScanResult) {
	incomplete := r.Incomplete()
	if len(incomplete) == 0 {
		return
	}
	reasons := map[string]string{}
	for _, warn := range r.Warnings {
		if warn.AppName != "" && warn.Cause != nil {
			reasons[warn.AppName] = warn.Cause.Error()
		}
	}
	fmt.Fprintln(w, color.YellowString("%s", i18n.Tf("sum.incomplete", len(incomplete))))
	for _, a := range incomplete {
		line := strings.TrimSpace(a.Name + " " + a.Version)
		if reason := reasons[a.Name]; reason != "" {
			line += " — " + reason
		}
		fmt.Fprintf(w, "  - %s\n", line)
	}
	fmt.Fprintln(w)
}

// exploitLine explains why an app is urgent beyond its severity.
func exploitLine(g appGroup) string {
	const shown = 3
	if n := len(g.exploited); n > 0 {
		ids := strings.Join(g.exploited[:min(n, shown)], ", ")
		if n > shown {
			ids += fmt.Sprintf(" +%d", n-shown)
		}
		return color.RedString("%s", i18n.Tf("exploit.kev", ids))
	}
	if priority.Level(g.top) == "likely" {
		return color.YellowString("%s", i18n.Tf("exploit.epss", *g.top.EPSS*100, g.top.CVEID))
	}
	return ""
}

func groupByApp(findings []store.Finding) []appGroup {
	byName := map[string]*appGroup{}
	for _, f := range findings {
		g, ok := byName[f.AppName]
		if !ok {
			g = &appGroup{name: f.AppName, version: f.AppVersion, counts: map[string]int{}, top: f}
			byName[f.AppName] = g
		}
		g.counts[f.Severity]++
		if f.Summary != "" {
			g.summaries = append(g.summaries, f.Summary)
		}
		if f.KEVAdded != "" {
			g.exploited = append(g.exploited, f.CVEID)
		}
		if priority.Compare(f, g.top) < 0 {
			g.top = f
		}
		if g.worst == "" || priority.Severity(f.Severity) > priority.Severity(g.worst) {
			g.worst = f.Severity
		}
	}

	out := make([]appGroup, 0, len(byName))
	for _, g := range byName {
		out = append(out, *g)
	}
	// En acil üstte; eşitlikte bulgu sayısı çok olan, sonra isim sırası.
	slices.SortFunc(out, func(a, b appGroup) int {
		return cmp.Or(
			priority.Compare(a.top, b.top),
			cmp.Compare(total(b.counts), total(a.counts)),
			cmp.Compare(a.name, b.name),
		)
	})
	return out
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func countsLine(c map[string]int) string {
	parts := []string{}
	if c["critical"] > 0 {
		parts = append(parts, color.RedString("%s", i18n.Tf("count.critical", c["critical"])))
	}
	if c["high"] > 0 {
		parts = append(parts, color.HiRedString("%s", i18n.Tf("count.high", c["high"])))
	}
	if c["medium"] > 0 {
		parts = append(parts, color.YellowString("%s", i18n.Tf("count.medium", c["medium"])))
	}
	if c["low"] > 0 {
		parts = append(parts, color.BlueString("%s", i18n.Tf("count.low", c["low"])))
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " · "
		}
		out += p
	}
	return out
}

func remediationLine(r *scanengine.ScanResult, appName string) string {
	rem, ok := r.Remediation[appName]
	if ok && rem.WingetID != "" {
		return color.CyanString("winget upgrade --id %s", rem.WingetID)
	}
	if ok && rem.UpdateURL != "" {
		return i18n.T("sum.update") + color.CyanString(rem.UpdateURL)
	}
	return i18n.T("sum.updateapp")
}
