package card

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/sfnt"

	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

var samples = map[string]Stats{
	"calm":       {Checked: 20},
	"nervous":    {Checked: 20, Vulnerable: 4},
	"panicked":   {Checked: 20, Vulnerable: 7, Exploited: 3},
	"incomplete": {Checked: 1, Vulnerable: 1, Exploited: 1, Incomplete: 12},
}

func TestFromScanAndMood(t *testing.T) {
	r := &scanengine.ScanResult{
		Checked: []store.CheckedApp{{Name: "Git", OK: true}, {Name: "Go", OK: true}, {Name: "VLC"}},
		Findings: []store.Finding{
			{AppName: "Git", CVEID: "CVE-1", KEVAdded: "2026-01-01"},
			{AppName: "Git", CVEID: "CVE-2", KEVAdded: "2026-01-01"},
			{AppName: "Go", CVEID: "CVE-3"},
		},
	}
	if got, want := FromScan(r), (Stats{Checked: 2, Vulnerable: 2, Exploited: 1, Incomplete: 1}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	for _, tc := range []struct {
		s    Stats
		want Mood
	}{
		{Stats{Checked: 5}, Calm},
		{Stats{Checked: 5, Incomplete: 1}, Nervous}, // unknown is not clean
		{Stats{Checked: 5, Vulnerable: 1}, Nervous},
		{Stats{Checked: 5, Vulnerable: 1, Exploited: 1}, Panicked},
	} {
		if got := tc.s.Mood(); got != tc.want {
			t.Errorf("%+v: mood %d, want %d", tc.s, got, tc.want)
		}
	}
}

// Set CARD_DIR to look at the pictures.
func TestWrite(t *testing.T) {
	defer i18n.Set(i18n.EN)
	for _, lang := range []i18n.Lang{i18n.EN, i18n.TR} {
		i18n.Set(lang)
		for name, s := range samples {
			var buf bytes.Buffer
			if err := Write(&buf, s); err != nil {
				t.Fatal(err)
			}
			if dir := os.Getenv("CARD_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, name+"-"+string(lang)+".png"), buf.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, chunk := range []string{"tEXt", "iTXt", "zTXt", "eXIf", "tIME"} {
				if bytes.Contains(buf.Bytes(), []byte(chunk)) {
					t.Errorf("%s: the card carries metadata (%s)", name, chunk)
				}
			}
			img, err := png.Decode(&buf)
			if err != nil || img.Bounds().Dx() != Width || img.Bounds().Dy() != Height {
				t.Errorf("%s: %v %v", name, err, img.Bounds())
			}
		}
	}
}

func TestTextFitsAndHasGlyphs(t *testing.T) {
	defer i18n.Set(i18n.EN)
	head, _ := face(gobold.TTF, 84)
	for _, lang := range []i18n.Lang{i18n.EN, i18n.TR} {
		i18n.Set(lang)
		for name, s := range samples {
			// The next line would start at y; the address is about 30px high.
			if _, y, err := render(s); err != nil || y > siteBaseline {
				t.Errorf("%s/%s: text reaches the address (y=%d, err=%v)", lang, name, y, err)
			}
			if n := len(wrap(head, s.Headline(), textWidth)); n > 2 {
				t.Errorf("%s/%s: headline takes %d lines", lang, name, n)
			}
			for _, ttf := range [][]byte{gobold.TTF, gomedium.TTF} {
				f, err := sfnt.Parse(ttf)
				if err != nil {
					t.Fatal(err)
				}
				for _, text := range append(s.Lines(), s.Headline()) {
					for _, r := range text {
						if i, err := f.GlyphIndex(nil, r); err != nil || i == 0 {
							t.Errorf("%s/%s: the font has no %q", lang, name, r)
						}
					}
				}
			}
		}
	}
}
