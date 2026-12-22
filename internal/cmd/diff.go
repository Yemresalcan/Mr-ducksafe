package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/diff"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// NewDiffCmd `mr-ducksafe diff [old-id new-id]` compares two scans.
func NewDiffCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diff [old-id new-id]",
		Short: i18n.T("diff.short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 && len(args) != 2 {
				return errors.New(i18n.T("diff.args"))
			}
			return nil
		},
		RunE: runDiff,
	}
}

func runDiff(cmd *cobra.Command, args []string) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	ctx := cmd.Context()
	var ids [2]int64
	if len(args) == 2 {
		for i, a := range args {
			if ids[i], err = strconv.ParseInt(a, 10, 64); err != nil {
				return errors.New(i18n.T("diff.args"))
			}
		}
	} else if ids, err = lastTwoScans(ctx, st); err != nil {
		return err
	}

	older, oldScan, err := loadSnapshot(ctx, st, ids[0])
	if err != nil {
		return err
	}
	newer, newScan, err := loadSnapshot(ctx, st, ids[1])
	if err != nil {
		return err
	}
	const day = "2006-01-02 15:04"
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s\n\n", i18n.Tf("diff.title",
		oldScan.ID, oldScan.StartedAt.Local().Format(day),
		newScan.ID, newScan.StartedAt.Local().Format(day)))
	writeDiff(w, diff.Compare(older, newer))
	return nil
}

// lastTwoScans returns the two newest comparable scans, older one first.
func lastTwoScans(ctx context.Context, st store.Store) ([2]int64, error) {
	scans, err := st.ListScans(ctx, 1000)
	if err != nil {
		return [2]int64{}, err
	}
	var found []int64
	for _, s := range scans {
		if s.Status != store.StatusSuccess {
			continue
		}
		apps, err := st.CheckedApps(ctx, s.ID)
		if err != nil {
			return [2]int64{}, err
		}
		if len(apps) == 0 {
			continue // v0.1 scan
		}
		if found = append(found, s.ID); len(found) == 2 {
			return [2]int64{found[1], found[0]}, nil
		}
	}
	return [2]int64{}, errors.New(i18n.T("diff.needtwo"))
}

func loadSnapshot(ctx context.Context, st store.Store, id int64) (diff.Snapshot, store.Scan, error) {
	scan, findings, err := st.GetScan(ctx, id)
	if err != nil {
		return diff.Snapshot{}, scan, fmt.Errorf(i18n.T("diff.noscan"), id, err)
	}
	apps, err := st.CheckedApps(ctx, id)
	if err != nil {
		return diff.Snapshot{}, scan, err
	}
	if scan.Status != store.StatusSuccess || len(apps) == 0 {
		return diff.Snapshot{}, scan, errors.New(i18n.Tf("diff.unusable", id))
	}
	return diff.Snapshot{Checked: apps, Findings: findings}, scan, nil
}

func writeDiff(w io.Writer, r diff.Result) {
	if len(r.New)+len(r.Fixed)+len(r.Removed)+len(r.Unknown) == 0 {
		fmt.Fprintln(w, i18n.T("diff.same"))
	}
	writeDiffGroup(w, color.RedString("+"), "diff.new", r.New)
	writeDiffGroup(w, color.GreenString("✓"), "diff.fixed", r.Fixed)
	writeDiffGroup(w, color.GreenString("-"), "diff.removed", r.Removed)
	writeDiffGroup(w, color.YellowString("?"), "diff.unknown", r.Unknown)
	fmt.Fprintln(w, i18n.Tf("diff.open", len(r.Open)))
}

// writeDiffGroup prints one line per application with its most urgent CVEs.
func writeDiffGroup(w io.Writer, sign, title string, findings []store.Finding) {
	if len(findings) == 0 {
		return
	}
	fmt.Fprintf(w, "%s %s\n", sign, color.New(color.Bold).Sprint(i18n.Tf(title, len(findings))))
	const shown = 3
	var order []string
	byApp := map[string][]string{}
	for _, f := range findings {
		app := strings.TrimSpace(f.AppName + " " + f.AppVersion)
		if _, ok := byApp[app]; !ok {
			order = append(order, app)
		}
		id := f.CVEID
		if f.KEVAdded != "" {
			id += " " + color.RedString("KEV")
		}
		byApp[app] = append(byApp[app], id)
	}
	for _, app := range order {
		ids := byApp[app]
		more := ""
		if len(ids) > shown {
			more = fmt.Sprintf(" +%d", len(ids)-shown)
			ids = ids[:shown]
		}
		fmt.Fprintf(w, "    %s: %s%s\n", app, strings.Join(ids, ", "), more)
	}
	fmt.Fprintln(w)
}
