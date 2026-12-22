package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
)

var flagHistoryLimit int

// NewHistoryCmd `mr-ducksafe history` komutu.
func NewHistoryCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "history",
		Short: i18n.T("history.short"),
		RunE:  runHistory,
	}
	c.Flags().IntVar(&flagHistoryLimit, "limit", 20, i18n.T("flag.limit"))
	return c
}

func runHistory(cmd *cobra.Command, _ []string) error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	ctx := cmd.Context()
	scans, err := st.ListScans(ctx, flagHistoryLimit)
	if err != nil {
		return err
	}
	if len(scans) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), i18n.T("history.empty"))
		return nil
	}

	tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, i18n.T("history.header"))
	for _, s := range scans {
		duration := "-"
		if s.FinishedAt != nil {
			duration = s.FinishedAt.Sub(s.StartedAt).Round(1e9).String()
		}
		findings := "-"
		if n, err := st.CountFindings(ctx, s.ID); err == nil {
			findings = fmt.Sprintf("%d", n)
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n",
			s.ID,
			s.StartedAt.Local().Format("2006-01-02 15:04:05"),
			s.Status,
			duration,
			findings,
		)
	}
	return tw.Flush()
}
