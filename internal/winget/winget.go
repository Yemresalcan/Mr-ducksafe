// Package winget lists and installs updates with the Windows Package Manager.
package winget

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// ErrNotFound means winget is not installed.
var ErrNotFound = errors.New("winget not found")

// Upgrade is an installed program that has a newer version.
type Upgrade struct {
	Name      string // display name, as in the Windows registry
	ID        string
	Installed string
	Available string
}

// Matches reports whether u is the program with the given registry name.
func (u Upgrade) Matches(name string) bool {
	if cut, ok := strings.CutSuffix(u.Name, "…"); ok { // winget shortened a long name
		return cut != "" && strings.HasPrefix(name, cut)
	}
	return u.Name == name
}

// ExitError is a failed winget run. The codes are documented in
// https://github.com/microsoft/winget-cli/blob/master/doc/windows/package-manager/winget/returnCodes.md
type ExitError struct{ Code uint32 }

func (e *ExitError) Error() string { return fmt.Sprintf("winget error 0x%08X", e.Code) }

// Client runs winget.
type Client struct {
	path           string
	in             io.Reader
	stdout, stderr io.Writer
}

// New finds winget. The streams are handed to winget while it installs, so
// the user sees its progress and answers its license questions.
func New(in io.Reader, stdout, stderr io.Writer) (*Client, error) {
	path, err := exec.LookPath("winget")
	if err != nil {
		return nil, ErrNotFound
	}
	return &Client{path: path, in: in, stdout: stdout, stderr: stderr}, nil
}

// Upgrades returns every program winget can update.
func (c *Client) Upgrades(ctx context.Context) ([]Upgrade, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, c.path, "upgrade", "--source", "winget", "--disable-interactivity") //nolint:gosec // G204: fixed arguments
	cmd.Stdout = &out
	if err := run(cmd); err != nil {
		return nil, err
	}
	return parseUpgrades(out.String()), nil
}

// Upgrade installs the newest version of one package.
func (c *Client) Upgrade(ctx context.Context, id string) error {
	cmd := exec.CommandContext(ctx, c.path, "upgrade", "--id", id, "--exact", "--source", "winget") //nolint:gosec // G204: no shell; id comes from winget
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.in, c.stdout, c.stderr
	return run(cmd)
}

func run(cmd *exec.Cmd) error {
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &ExitError{Code: uint32(exit.ExitCode())} //nolint:gosec // G115: winget codes are HRESULTs
	}
	return err
}

var (
	idRe   = regexp.MustCompile(`^[^\s.]+(\.[^\s.]+)+$`)
	ruleRe = regexp.MustCompile(`^-{10,}$`)
)

// parseUpgrades reads winget's table; it has no machine-readable output. The
// header is translated, so columns are found by position: Name, Id, Version,
// Available. A line that does not fit is skipped, never guessed.
func parseUpgrades(out string) []Upgrade {
	var lines [][]rune
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r ")
		if i := strings.LastIndex(l, "\r"); i >= 0 { // progress spinner before the text
			l = l[i+1:]
		}
		lines = append(lines, []rune(l))
	}
	var ups []Upgrade
	for i := 1; i < len(lines); i++ {
		if !ruleRe.MatchString(string(lines[i])) {
			continue
		}
		end := i + 1
		for end < len(lines) && !ruleRe.MatchString(string(lines[end])) {
			end++
		}
		ups = append(ups, parseTable(lines[i-1], lines[i+1:end])...)
	}
	return ups
}

func parseTable(header []rune, lines [][]rune) []Upgrade {
	var starts []int // positions where a header word begins
	for p := 1; p < len(header); p++ {
		if header[p-1] == ' ' && header[p] != ' ' {
			starts = append(starts, p)
		}
	}
	// The Id column is where most lines hold a package ID. Lines without one,
	// such as "6 upgrades available.", are not rows.
	idCol := 0
	var rows [][]rune
	for _, p := range starts {
		var match [][]rune
		for _, l := range lines {
			if idRe.MatchString(tokenAt(l, p)) {
				match = append(match, l)
			}
		}
		if len(match) > len(rows) {
			idCol, rows = p, match
		}
	}
	// A later header word starts a column only if every row has a gap before
	// it; this tells "Version Available" from one two-word title.
	cols := []int{idCol}
	for _, p := range starts {
		if p > idCol && !slices.ContainsFunc(rows, func(r []rune) bool { return p-1 < len(r) && r[p-1] != ' ' }) {
			cols = append(cols, p)
		}
	}
	if len(cols) < 3 {
		return nil
	}
	var ups []Upgrade
	for _, r := range rows {
		u := Upgrade{
			Name:      cell(r, 0, cols[0]),
			ID:        cell(r, cols[0], cols[1]),
			Installed: cell(r, cols[1], cols[2]),
			Available: cell(r, cols[2], len(r)),
		}
		if u.Name != "" && idRe.MatchString(u.ID) && u.Available != "" {
			ups = append(ups, u)
		}
	}
	return ups
}

// tokenAt returns the word that begins exactly at p.
func tokenAt(l []rune, p int) string {
	if p >= len(l) || l[p-1] != ' ' {
		return ""
	}
	end := p
	for end < len(l) && !unicode.IsSpace(l[end]) {
		end++
	}
	return string(l[p:end])
}

func cell(l []rune, from, to int) string {
	if from >= len(l) {
		return ""
	}
	return strings.TrimSpace(string(l[from:min(to, len(l))]))
}
