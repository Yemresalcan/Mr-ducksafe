package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/spf13/cobra"
	"github.com/yemresalcan/mr-ducksafe/internal/config"
	"github.com/yemresalcan/mr-ducksafe/internal/epss"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/matcher"
	"github.com/yemresalcan/mr-ducksafe/internal/nvd"
	"github.com/yemresalcan/mr-ducksafe/internal/report"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/scanner"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
	"github.com/yemresalcan/mr-ducksafe/internal/tui"
	"github.com/yemresalcan/mr-ducksafe/internal/vuln"
)

var (
	flagScanFormat        string
	flagScanFailOn        string
	flagScanShowUnmatched bool
	flagScanDetails       bool
	flagScanApp           string
	flagScanOutput        string
	flagScanRefresh       bool
	flagScanNoEPSS        bool
)

// NewScanCmd `mr-ducksafe scan` komutu.
func NewScanCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "scan",
		Short: i18n.T("scan.short"),
		RunE:  runScan,
	}
	c.Flags().StringVar(&flagScanFormat, "format", "table", i18n.T("flag.format"))
	c.Flags().StringVar(&flagScanFailOn, "fail-on", "", i18n.T("flag.failon"))
	c.Flags().BoolVar(&flagScanShowUnmatched, "show-unmatched", false, i18n.T("flag.showunmatched"))
	c.Flags().BoolVar(&flagScanDetails, "details", false, i18n.T("flag.details"))
	c.Flags().StringVar(&flagScanApp, "app", "", i18n.T("flag.app"))
	c.Flags().StringVarP(&flagScanOutput, "output", "o", "", i18n.T("flag.output"))
	c.Flags().BoolVar(&flagScanRefresh, "refresh", false, i18n.T("flag.refresh"))
	c.Flags().BoolVar(&flagScanNoEPSS, "no-epss", false, i18n.T("flag.noepss"))
	return c
}

func runScan(cmd *cobra.Command, _ []string) error {
	// A typo here would otherwise make a CI check pass forever.
	if _, ok := failRank[flagScanFailOn]; !ok && flagScanFailOn != "" {
		return fmt.Errorf(i18n.T("scan.err.failon"), flagScanFailOn)
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	stderr := cmd.ErrOrStderr()
	result, err := scanApps(cmd, st, flagScanRefresh, flagScanNoEPSS)
	if err != nil {
		fmt.Fprintln(stderr, i18n.T("scan.failed"), err)
		exitFunc(2)
	}

	out := cmd.OutOrStdout()
	if flagScanOutput != "" {
		f, err := os.Create(flagScanOutput) //nolint:gosec // G304: the path is chosen by the user via --output
		if err != nil {
			return fmt.Errorf(i18n.T("scan.err.output"), err)
		}
		defer f.Close()
		out = f
	}
	if err := report.Write(out, result, report.Format(flagScanFormat), report.Options{
		ShowUnmatched: flagScanShowUnmatched,
		Details:       flagScanDetails,
		AppFilter:     flagScanApp,
	}); err != nil {
		return err
	}
	if flagScanOutput != "" {
		fmt.Fprintln(stderr, i18n.Tf("scan.written", flagScanOutput))
	}

	if shouldFail(result, flagScanFailOn) {
		exitFunc(1)
	} else if flagScanFailOn != "" && len(result.Incomplete()) > 0 {
		// Below the threshold, but only as far as we could look.
		exitFunc(2)
	}
	return nil
}

// scanApps runs one full scan and stores it in st.
func scanApps(cmd *cobra.Command, st store.Store, refresh, noEPSS bool) (*scanengine.ScanResult, error) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	sc, err := scanner.New()
	if err != nil {
		return nil, err
	}
	m, err := matcher.NewDefaultMatcher()
	if err != nil {
		return nil, err
	}
	cacheDir, err := config.CacheDir()
	if err != nil {
		return nil, err
	}
	stderr := cmd.ErrOrStderr()
	tty := tui.IsTTY(os.Stderr)
	showBanner(stderr, tty)

	nvdClient := nvd.NewClient().WithCache(cacheDir)
	nvdClient.Refresh = refresh
	if !nvdClient.HasAPIKey() {
		fmt.Fprintln(stderr, i18n.T("scan.tip.nokey"))
		fmt.Fprintln(stderr, i18n.T("scan.tip.getkey"))
	}
	eng := scanengine.New(sc, m, vuln.NewCachedClient(nvdClient), st)
	if !noEPSS {
		scores := epss.NewClient(cacheDir)
		scores.Refresh = refresh
		eng.EPSS = scores
	}
	return runWithProgress(ctx, eng, stderr, tty)
}

// runWithProgress engine.Run'ı bir progress channel ile çalıştırır ve
// aşama olaylarını canlı spinner'a çevirir.
func runWithProgress(ctx context.Context, eng *scanengine.Engine, w io.Writer, tty bool) (*scanengine.ScanResult, error) {
	prog := tui.NewProgress(w, tty)
	prog.Update(i18n.T("progress.scanning"))
	prog.Start()

	ch := make(chan scanengine.Progress, 16)
	var (
		result *scanengine.ScanResult
		runErr error
		wg     sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		result, runErr = eng.Run(ctx, ch)
		close(ch)
	}()

	for p := range ch {
		switch p.Stage {
		case scanengine.StageScan:
			prog.Complete(i18n.Tf("progress.scanned", p.Total))
			prog.Update(i18n.T("progress.matching"))
		case scanengine.StageMatch:
			prog.Complete(i18n.Tf("progress.matched", p.Done))
			prog.Update(i18n.T("progress.nvdstart"))
		case scanengine.StageQuery:
			prog.Update(i18n.Tf("progress.nvd", p.Done, p.Total))
		}
	}
	wg.Wait()

	if runErr == nil && result != nil {
		prog.Complete(i18n.Tf("progress.done", len(result.Findings)))
	}
	prog.Stop()
	return result, runErr
}

// failRank holds the --fail-on values. "kev" only counts CVEs that are known
// to be exploited, whatever their severity.
var failRank = map[string]int{"low": 1, "medium": 2, "high": 3, "critical": 4, "kev": 5}

func shouldFail(r *scanengine.ScanResult, threshold string) bool {
	if threshold == "" {
		return false
	}
	for _, f := range r.Findings {
		if threshold == "kev" {
			if f.KEVAdded != "" {
				return true
			}
		} else if failRank[f.Severity] >= failRank[threshold] {
			return true
		}
	}
	return false
}
