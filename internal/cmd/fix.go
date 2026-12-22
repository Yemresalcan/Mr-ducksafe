package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/card"
	"github.com/yemresalcan/mr-ducksafe/internal/fix"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/priority"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/tui"
	"github.com/yemresalcan/mr-ducksafe/internal/winget"
)

var (
	flagFixApp    string
	flagFixDryRun bool
	flagFixNoCard bool
)

type updater interface {
	Upgrades(ctx context.Context) ([]winget.Upgrade, error)
	Upgrade(ctx context.Context, id string) error
}

// Replaced in tests: no test may touch the software on this machine.
var (
	newUpdater = func(cmd *cobra.Command) (updater, error) {
		return winget.New(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
	}
	scanNow = func(cmd *cobra.Command) (*scanengine.ScanResult, error) {
		st, err := openStore()
		if err != nil {
			return nil, err
		}
		defer st.Close()
		return scanApps(cmd, st, false, false)
	}
)

// NewFixCmd `mr-ducksafe fix` updates vulnerable applications.
func NewFixCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "fix",
		Short: i18n.T("fix.short"),
		Long:  i18n.T("fix.long"),
		Args:  cobra.NoArgs,
		RunE:  runFix,
	}
	c.Flags().StringVar(&flagFixApp, "app", "", i18n.T("flag.app"))
	c.Flags().BoolVar(&flagFixDryRun, "dry-run", false, i18n.T("flag.dryrun"))
	c.Flags().BoolVar(&flagFixNoCard, "no-card", false, i18n.T("flag.nocard"))
	return c
}

func runFix(cmd *cobra.Command, _ []string) error {
	// Updates always need a person's choice, so fail before the scan.
	if !flagFixDryRun && !isInteractive() {
		return errors.New(i18n.T("fix.noninteractive"))
	}
	up, err := newUpdater(cmd)
	if errors.Is(err, winget.ErrNotFound) {
		return errors.New(i18n.T("fix.nowinget"))
	} else if err != nil {
		return err
	}

	before, err := scanNow(cmd)
	if err != nil {
		return fmt.Errorf("%s %w", i18n.T("scan.failed"), err)
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	upgrades, err := up.Upgrades(ctx)
	if err != nil {
		return fmt.Errorf(i18n.T("fix.listfailed"), err)
	}

	var ready, manual []fix.Item
	for _, it := range fix.Plan(before, upgrades) {
		switch {
		case !strings.Contains(strings.ToLower(it.Name), strings.ToLower(flagFixApp)):
		case it.Upgrade != nil:
			ready = append(ready, it)
		default:
			manual = append(manual, it)
		}
	}
	writeFixPlan(out, ready, manual)
	if n := len(before.Incomplete()); n > 0 {
		fmt.Fprintf(out, "%s\n\n", color.YellowString("%s", i18n.Tn("fix.incomplete", n)))
	}
	if len(ready) == 0 {
		return nil
	}
	if flagFixDryRun {
		fmt.Fprintln(out, i18n.T("fix.dryrun"))
		return nil
	}

	chosen := askWhich(cmd.InOrStdin(), out, len(ready))
	if len(chosen) == 0 {
		fmt.Fprintln(out, i18n.T("fix.cancelled"))
		return nil
	}

	failed := map[int]error{}
	for _, i := range chosen {
		it := ready[i]
		fmt.Fprintf(out, "\n%s\n", color.New(color.Bold).Sprint(i18n.Tf("fix.updating", it.Name, it.Upgrade.Available)))
		if err := up.Upgrade(ctx, it.Upgrade.ID); err != nil {
			failed[i] = err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}

	// winget saying "installed" is not proof: scan again and compare.
	after := before
	if len(failed) < len(chosen) {
		fmt.Fprintln(out)
		if after, err = scanNow(cmd); err != nil {
			return fmt.Errorf(i18n.T("fix.rescan"), err)
		}
	}
	fmt.Fprintln(out)
	problems := 0
	for _, i := range chosen {
		if !writeOutcome(out, ready[i], failed[i], before, after) {
			problems++
		}
	}
	if len(failed) < len(chosen) && !flagFixNoCard {
		fmt.Fprintln(out)
		// The updates are done; a card that cannot be saved is no failure.
		if err := saveCard(out, card.FromScan(after), defaultCard); err != nil {
			fmt.Fprintln(cmd.ErrOrStderr(), err)
		}
	}
	if problems > 0 {
		return errors.New(i18n.Tf("fix.problems", problems))
	}
	return nil
}

func writeFixPlan(w io.Writer, ready, manual []fix.Item) {
	if len(ready)+len(manual) == 0 {
		fmt.Fprintf(w, "%s\n\n", i18n.T("fix.nothing"))
		return
	}
	if len(ready) > 0 {
		fmt.Fprintf(w, "%s\n\n", color.New(color.Bold).Sprint(i18n.Tn("fix.ready", len(ready))))
		tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
		for i, it := range ready {
			fmt.Fprintf(tw, "  %d\t%s\t%s → %s\t%s\n", i+1, it.Name, it.Upgrade.Installed, it.Upgrade.Available, why(it))
		}
		_ = tw.Flush()
		fmt.Fprintln(w)
	}
	if len(manual) > 0 {
		fmt.Fprintf(w, "%s\n\n", color.New(color.Bold).Sprint(i18n.Tf("fix.manual", len(manual))))
		tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
		for _, it := range manual {
			fmt.Fprintf(tw, "  -\t%s %s\t%s\t%s\n", it.Name, it.Version, why(it), it.URL)
		}
		_ = tw.Flush()
		fmt.Fprintln(w)
	}
}

// why says in a few words how urgent an update is.
func why(it fix.Item) string {
	switch priority.Level(it.Findings[0]) {
	case "exploited":
		return i18n.Tn("fix.why.exploited", len(it.Findings))
	case "likely":
		return i18n.Tn("fix.why.likely", len(it.Findings))
	}
	critical := 0
	for _, f := range it.Findings {
		if f.Severity == "critical" {
			critical++
		}
	}
	if critical > 0 {
		return i18n.Tn("fix.why.critical", len(it.Findings), critical)
	}
	return i18n.Tn("fix.why.other", len(it.Findings))
}

// askWhich returns the chosen indexes; none means cancel.
func askWhich(in io.Reader, out io.Writer, n int) []int {
	r := bufio.NewReader(in)
	for range 3 {
		fmt.Fprint(out, i18n.T("fix.ask"))
		line, err := r.ReadString('\n')
		if chosen, ok := parseChoice(line, n); ok {
			return chosen
		}
		if err != nil {
			break
		}
		fmt.Fprintln(out, i18n.Tf("fix.badchoice", n))
	}
	return nil
}

// parseChoice understands "1,3", "1 3" and "all"; an empty answer is a valid
// choice of nothing.
func parseChoice(s string, n int) ([]int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "all", "hepsi":
		all := make([]int, n)
		for i := range all {
			all[i] = i
		}
		return all, true
	case "", "q", "no", "n", "h", "hayır", "iptal", "cancel":
		return nil, true
	}
	var chosen []int
	seen := map[int]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		i, err := strconv.Atoi(part)
		if err != nil || i < 1 || i > n {
			return nil, false
		}
		if !seen[i] {
			seen[i] = true
			chosen = append(chosen, i-1)
		}
	}
	return chosen, len(chosen) > 0
}

// writeOutcome prints one result line and reports whether all is well.
func writeOutcome(w io.Writer, it fix.Item, failure error, before, after *scanengine.ScanResult) bool {
	bad, warn, good := color.RedString("✗"), color.YellowString("!"), color.GreenString("✓")
	if failure != nil {
		fmt.Fprintln(w, bad, i18n.Tf("fix.failed", it.Name, wingetReason(failure)))
		return false
	}
	o := fix.Verify(it, before, after)
	switch {
	case !o.Verified:
		fmt.Fprintln(w, warn, i18n.Tf("fix.unverified", it.Name))
	case o.Open == 0:
		fmt.Fprintln(w, good, i18n.Tn("fix.done", o.Closed, it.Name))
		return true
	case o.Version == it.Version:
		fmt.Fprintln(w, warn, i18n.Tf("fix.sameversion", it.Name, o.Version))
	default:
		fmt.Fprintln(w, warn, i18n.Tf("fix.partly", it.Name, o.Closed, o.Open))
	}
	return false
}

// wingetReason explains the failures a user can do something about.
func wingetReason(err error) string {
	var exit *winget.ExitError
	if !errors.As(err, &exit) {
		return err.Error()
	}
	key := map[uint32]string{
		0x8A150011: "fix.err.hash",
		0x8A150019: "fix.err.admin",
		0x8A15002B: "fix.err.none",
		0x8A15004F: "fix.err.none",
		0x8A150068: "fix.err.pinned",
		0x8A150101: "fix.err.inuse",
		0x8A150102: "fix.err.busy",
		0x8A150103: "fix.err.inuse",
		0x8A150105: "fix.err.disk",
		0x8A150107: "fix.err.network",
		0x8A150109: "fix.err.reboot",
		0x8A15010A: "fix.err.reboot",
		0x8A15010B: "fix.err.reboot",
		0x8A15010C: "fix.err.cancelled",
		0x8A15010F: "fix.err.policy",
		0x8A150111: "fix.err.inuse",
	}[exit.Code]
	if key == "" {
		return exit.Error()
	}
	return i18n.T(key)
}

// showBanner prints the logo once, on a terminal only.
func showBanner(w io.Writer, tty bool) {
	if tty && !welcomed {
		welcomed = true
		fmt.Fprint(w, tui.Banner(Version))
	}
}
