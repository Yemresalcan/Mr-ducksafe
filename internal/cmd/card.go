package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/card"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
)

var flagCardOutput string

// NewCardCmd `mr-ducksafe card` saves the scan summary as a picture.
func NewCardCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "card",
		Short: i18n.T("card.short"),
		Long:  i18n.T("card.long"),
		Args:  cobra.NoArgs,
		RunE:  runCard,
	}
	c.Flags().StringVarP(&flagCardOutput, "output", "o", "ducksafe-card.png", i18n.T("flag.cardoutput"))
	return c
}

func runCard(cmd *cobra.Command, _ []string) error {
	result, err := scanNow(cmd)
	if err != nil {
		return fmt.Errorf("%s %w", i18n.T("scan.failed"), err)
	}
	stats := card.FromScan(result)
	if stats.Checked == 0 {
		return errors.New(i18n.T("card.empty"))
	}

	var png bytes.Buffer
	if err := card.Write(&png, stats); err != nil {
		return err
	}
	path, err := filepath.Abs(flagCardOutput)
	if err != nil {
		return fmt.Errorf(i18n.T("card.err.output"), err)
	}
	if err := os.WriteFile(path, png.Bytes(), 0o600); err != nil {
		return fmt.Errorf(i18n.T("card.err.output"), err)
	}

	out := cmd.OutOrStdout()
	fmt.Fprintln(out, stats.Headline())
	for _, line := range stats.Lines() {
		fmt.Fprintln(out, "  "+line)
	}
	fmt.Fprintf(out, "\n%s\n%s\n", i18n.Tf("card.saved", path), i18n.T("card.safe"))
	if stats.Vulnerable > 0 {
		fmt.Fprintln(out, i18n.T("card.fixfirst"))
	}
	return nil
}
