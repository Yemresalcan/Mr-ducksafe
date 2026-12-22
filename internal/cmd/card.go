package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/card"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
)

const defaultCard = "ducksafe-card.png"

var flagCardOutput string

// openFile is replaced in tests, which must not open windows.
var openFile = shellOpen

// NewCardCmd `mr-ducksafe card` saves the scan summary as a picture.
func NewCardCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "card",
		Short: i18n.T("card.short"),
		Long:  i18n.T("card.long"),
		Args:  cobra.NoArgs,
		RunE:  runCard,
	}
	c.Flags().StringVarP(&flagCardOutput, "output", "o", defaultCard, i18n.T("flag.cardoutput"))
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
	out := cmd.OutOrStdout()
	if err := saveCard(out, stats, flagCardOutput); err != nil {
		return err
	}
	if stats.Vulnerable > 0 {
		fmt.Fprintln(out, i18n.T("card.fixfirst"))
	}
	return nil
}

// saveCard draws the card, saves it and shows it to a person at a terminal.
func saveCard(out io.Writer, stats card.Stats, path string) error {
	var img bytes.Buffer
	if err := card.Write(&img, stats); err != nil {
		return err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf(i18n.T("card.err.output"), err)
	}
	if err := os.WriteFile(path, img.Bytes(), 0o600); err != nil {
		return fmt.Errorf(i18n.T("card.err.output"), err)
	}

	fmt.Fprintln(out, stats.Headline())
	for _, line := range stats.Lines() {
		fmt.Fprintln(out, "  "+line)
	}
	fmt.Fprintf(out, "\n%s\n%s\n", i18n.Tf("card.saved", path), i18n.T("card.safe"))

	// Windows decides by extension what "open" means, so a name such as
	// card.bat must not be opened. The path is printed if opening fails.
	if isInteractive() && strings.EqualFold(filepath.Ext(path), ".png") {
		_ = openFile(path)
	}
	return nil
}
