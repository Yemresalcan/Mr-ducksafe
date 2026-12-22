package winget

import (
	"slices"
	"testing"
)

// Real output of winget 1.30, shortened. The first line carries the spinner.
const english = "   - \r   \\ \r                    \rName                                                         Id                                      Version               Available\r\n" +
	"------------------------------------------------------------------------------------------------------------------------------------------------\r\n" +
	"Go Programming Language amd64 go1.26.3                       GoLang.Go                               1.26.3                1.27.5\r\n" +
	"Lens 2026.10.121159-latest                                   Mirantis.Lens                           2026.10.121159-latest 2026.12.180832-latest\r\n" +
	"Linux için Windows Alt Sistemi                               Microsoft.WSL                           2.6.1.0               3.0.5\r\n" +
	"Microsoft Visual C++ v14 Redistributable (x64) - 14.51.36247 Microsoft.VCRedist.2015+.x64            14.51.36247.0         14.52.37029.0\r\n" +
	"Node.js                                                      OpenJS.NodeJS.22                        22.23.2               22.24.0\r\n" +
	"Zoom Workplace                                               Zoom.Zoom.EXE                           6.6.6 (19875)         7.3.0 (55563)\r\n" +
	"6 upgrades available.\r\n"

func TestParseUpgrades(t *testing.T) {
	want := []Upgrade{
		{"Go Programming Language amd64 go1.26.3", "GoLang.Go", "1.26.3", "1.27.5"},
		{"Lens 2026.10.121159-latest", "Mirantis.Lens", "2026.10.121159-latest", "2026.12.180832-latest"},
		{"Linux için Windows Alt Sistemi", "Microsoft.WSL", "2.6.1.0", "3.0.5"},
		{"Microsoft Visual C++ v14 Redistributable (x64) - 14.51.36247", "Microsoft.VCRedist.2015+.x64", "14.51.36247.0", "14.52.37029.0"},
		{"Node.js", "OpenJS.NodeJS.22", "22.23.2", "22.24.0"},
		{"Zoom Workplace", "Zoom.Zoom.EXE", "6.6.6 (19875)", "7.3.0 (55563)"},
	}
	if got := parseUpgrades(english); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// Translated two-word titles, narrow columns and a second table that follows
// a sentence.
func TestParseUpgrades_TranslatedAndSecondTable(t *testing.T) {
	out := `Paket Adı Kimlik  Sürüm  Yeni Sürüm
-----------------------------------
Git       Git.Git 2.50.0 2.56.1
VLC       A.VLC   3.0.21 3.0.24
2 yükseltme mevcut.

The following packages have an upgrade available, but require explicit targeting for upgrade:
Name    Id              Version Available
-----------------------------------------
Discord Discord.Discord 1.0.1   1.0.2
`
	want := []Upgrade{
		{"Git", "Git.Git", "2.50.0", "2.56.1"},
		{"VLC", "A.VLC", "3.0.21", "3.0.24"},
		{"Discord", "Discord.Discord", "1.0.1", "1.0.2"},
	}
	if got := parseUpgrades(out); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseUpgrades_NoTable(t *testing.T) {
	for _, out := range []string{"", "No installed package found matching input criteria.\r\n", "----------\n", "Name Id\n----------\nA B.C\n"} {
		if got := parseUpgrades(out); len(got) != 0 {
			t.Errorf("%q: got %+v", out, got)
		}
	}
}

func TestMatches(t *testing.T) {
	for _, tc := range []struct {
		row, name string
		want      bool
	}{
		{"Git", "Git", true},
		{"Git", "GitHub CLI", false},
		{"Mozilla Fire…", "Mozilla Firefox (x64 tr)", true},
		{"…", "Git", false},
	} {
		if got := (Upgrade{Name: tc.row}).Matches(tc.name); got != tc.want {
			t.Errorf("%q matches %q = %v", tc.row, tc.name, got)
		}
	}
}
