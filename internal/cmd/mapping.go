package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/matcher"
	"github.com/yemresalcan/mr-ducksafe/internal/nvd"
)

var flagMappingOnline bool

// NewMappingCmd `mr-ducksafe mapping check` helps contributors validate
// mappings.yaml before opening a pull request.
func NewMappingCmd() *cobra.Command {
	c := &cobra.Command{Use: "mapping", Short: i18n.T("mapping.short")}
	check := &cobra.Command{
		Use:   "check [mappings.yaml]",
		Short: i18n.T("mapping.check.short"),
		Args:  cobra.MaximumNArgs(1),
		RunE:  runMappingCheck,
	}
	check.Flags().BoolVar(&flagMappingOnline, "online", false, i18n.T("flag.online"))
	c.AddCommand(check)
	return c
}

func runMappingCheck(cmd *cobra.Command, args []string) error {
	data := matcher.EmbeddedMappings()
	if len(args) == 1 {
		b, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		data = b
	}
	out := cmd.OutOrStdout()
	products, problems := matcher.Check(data)
	if flagMappingOnline {
		client := nvd.NewClient()
		for _, cpe := range products {
			ok, err := client.ProductExists(cmd.Context(), cpe)
			if err != nil {
				return err
			}
			if !ok {
				problems = append(problems, i18n.Tf("mapping.nocpe", cpe))
			}
		}
	}
	for _, p := range problems {
		fmt.Fprintln(out, "✗", p)
	}
	if len(problems) > 0 {
		return errors.New(i18n.Tf("mapping.failed", len(problems)))
	}
	fmt.Fprintln(out, i18n.Tf("mapping.ok", len(products)))
	return nil
}
