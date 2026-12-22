// Package card draws a scan summary as a picture people can share. It only
// ever receives numbers, so a card cannot reveal which programs are installed.
package card

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/priority"
	"github.com/yemresalcan/mr-ducksafe/internal/scanengine"
	"github.com/yemresalcan/mr-ducksafe/internal/tui"
)

// Width and Height fit the link previews of the large social networks.
const (
	Width  = 1200
	Height = 630

	margin       = 72
	textWidth    = 610
	siteBaseline = Height - 62
	site         = "ducksafe.yesoftware.dev"
)

// Mood is how the duck feels about the result.
type Mood int

// Moods, from good to bad.
const (
	Calm     Mood = iota // every known program was checked, nothing found
	Nervous              // something is vulnerable or could not be checked
	Panicked             // attackers already use one of the vulnerabilities
)

// Stats are the numbers on the card. All of them count programs.
type Stats struct {
	Checked    int // successfully looked up
	Vulnerable int
	Exploited  int // vulnerable to something attackers already use
	Incomplete int // recognized, but could not be checked
}

// FromScan counts the programs in a scan result.
func FromScan(r *scanengine.ScanResult) Stats {
	vulnerable, exploited := map[string]bool{}, map[string]bool{}
	for _, f := range r.Findings {
		vulnerable[f.AppName] = true
		if priority.Level(f) == "exploited" {
			exploited[f.AppName] = true
		}
	}
	incomplete := len(r.Incomplete())
	return Stats{
		Checked:    len(r.Checked) - incomplete,
		Vulnerable: len(vulnerable),
		Exploited:  len(exploited),
		Incomplete: incomplete,
	}
}

// Mood never calls an unfinished check calm.
func (s Stats) Mood() Mood {
	switch {
	case s.Exploited > 0:
		return Panicked
	case s.Vulnerable > 0 || s.Incomplete > 0:
		return Nervous
	}
	return Calm
}

// Headline is the duck's mood in words.
func (s Stats) Headline() string {
	return i18n.T([]string{"card.calm", "card.nervous", "card.panicked"}[s.Mood()])
}

// Lines explain the headline.
func (s Stats) Lines() []string {
	var lines []string
	switch {
	case s.Exploited > 0:
		lines = append(lines, i18n.Tn("card.exploited", s.Exploited))
	case s.Vulnerable > 0:
		lines = append(lines, i18n.Tn("card.vulnerable", s.Vulnerable))
	default:
		lines = append(lines, i18n.T("card.none"))
	}
	checked := i18n.Tn("card.checked", s.Checked)
	if s.Incomplete > 0 {
		checked += i18n.Tf("card.incomplete", s.Incomplete)
	}
	return append(lines, checked)
}

var (
	ink         = color.RGBA{0x0B, 0x0D, 0x17, 0xFF}
	backgrounds = [...]color.RGBA{
		Calm:     {0xA6, 0xE3, 0xA1, 0xFF},
		Nervous:  {0xFF, 0xC9, 0x3C, 0xFF},
		Panicked: {0xF3, 0x8B, 0xA8, 0xFF},
	}
)

// Write draws the card as a PNG.
func Write(w io.Writer, s Stats) error {
	img, _, err := render(s)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

// render also returns the baseline below the last line of text.
func render(s Stats) (*image.RGBA, int, error) {
	bg := backgrounds[s.Mood()]
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)

	drawWordmark(img, margin, margin, 5)
	drawDuck(img, s.Mood(), bg)

	headline, err := face(gobold.TTF, 84)
	if err != nil {
		return nil, 0, err
	}
	first, err := face(gobold.TTF, 36)
	if err != nil {
		return nil, 0, err
	}
	rest, err := face(gomedium.TTF, 30)
	if err != nil {
		return nil, 0, err
	}

	y := drawText(img, headline, s.Headline(), 204, 90)
	y += 2
	for i, line := range s.Lines() {
		f, step := rest, 42
		if i == 0 {
			f, step = first, 46
		}
		y = drawText(img, f, line, y, step)
		y += 8
	}
	drawText(img, first, site, siteBaseline, 0)
	return img, y, nil
}

func face(ttf []byte, size float64) (font.Face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
}

// drawText writes wrapped text; y is the first baseline. It returns the
// baseline for the line that follows.
func drawText(img draw.Image, f font.Face, text string, y, step int) int {
	for _, line := range wrap(f, text, textWidth) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: f, Dot: fixed.P(margin, y)}
		d.DrawString(line)
		y += step
	}
	return y
}

func wrap(f font.Face, text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		next := strings.TrimSpace(line + " " + word)
		if line != "" && font.MeasureString(f, next).Ceil() > width {
			lines = append(lines, line)
			next = word
		}
		line = next
	}
	return append(lines, line)
}

func drawWordmark(img draw.Image, x, y, size int) {
	for r, row := range tui.Pixels("MR.DUCKSAFE") {
		for c, p := range row {
			if p == '#' {
				px := image.Rect(x+c*size, y+r*size, x+(c+1)*size, y+(r+1)*size)
				draw.Draw(img, px, image.NewUniform(ink), image.Point{}, draw.Src)
			}
		}
	}
}
