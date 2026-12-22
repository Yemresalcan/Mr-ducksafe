package card

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

// The duck is the project logo (site/favicon.svg), mirrored so that it looks
// at the text. Coordinates below are those of the 64×64 logo.
const (
	duckScale = 10.6
	duckLeft  = 604.0 // where logo x=64 ends up
	duckTop   = -8.0
)

type pen struct {
	z      *vector.Rasterizer
	lx, ly float64 // current point in logo coordinates
}

func (p *pen) at(x, y float64) (float32, float32) {
	return float32(duckLeft + (64-x)*duckScale), float32(duckTop + y*duckScale)
}

func (p *pen) move(x, y float64) {
	p.lx, p.ly = x, y
	a, b := p.at(x, y)
	p.z.MoveTo(a, b)
}

func (p *pen) line(x, y float64) {
	p.lx, p.ly = x, y
	a, b := p.at(x, y)
	p.z.LineTo(a, b)
}

func (p *pen) cube(x1, y1, x2, y2, x, y float64) {
	a, b := p.at(x1, y1)
	c, d := p.at(x2, y2)
	e, f := p.at(x, y)
	p.z.CubeTo(a, b, c, d, e, f)
	p.lx, p.ly = x, y
}

// rel is a cubic curve relative to the current point, like "c" in SVG.
func (p *pen) rel(x1, y1, x2, y2, x, y float64) {
	lx, ly := p.lx, p.ly
	p.cube(lx+x1, ly+y1, lx+x2, ly+y2, lx+x, ly+y)
}

func shape(img draw.Image, c color.Color, path func(p *pen)) {
	z := vector.NewRasterizer(Width, Height)
	path(&pen{z: z})
	z.ClosePath()
	z.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{})
}

func circle(img draw.Image, c color.Color, x, y, r float64) {
	const k = 0.5523
	shape(img, c, func(p *pen) {
		p.move(x+r, y)
		p.cube(x+r, y+k*r, x+k*r, y+r, x, y+r)
		p.cube(x-k*r, y+r, x-r, y+k*r, x-r, y)
		p.cube(x-r, y-k*r, x-k*r, y-r, x, y-r)
		p.cube(x+k*r, y-r, x+r, y-k*r, x+r, y)
	})
}

func polygon(img draw.Image, c color.Color, pts ...[2]float64) {
	shape(img, c, func(p *pen) {
		p.move(pts[0][0], pts[0][1])
		for _, q := range pts[1:] {
			p.line(q[0], q[1])
		}
	})
}

// stroke is a straight line with round ends.
func stroke(img draw.Image, c color.Color, x1, y1, x2, y2, width float64) {
	l := math.Hypot(x2-x1, y2-y1)
	nx, ny := -(y2-y1)/l*width/2, (x2-x1)/l*width/2
	polygon(img, c, [2]float64{x1 + nx, y1 + ny}, [2]float64{x2 + nx, y2 + ny}, [2]float64{x2 - nx, y2 - ny}, [2]float64{x1 - nx, y1 - ny})
	circle(img, c, x1, y1, width/2)
	circle(img, c, x2, y2, width/2)
}

func drawDuck(img draw.Image, m Mood, bg color.Color) {
	shape(img, ink, func(p *pen) {
		p.move(27, 14)
		p.rel(6.6, 0, 11, 4.6, 11, 10.5)
		p.rel(0, 2.2, -.6, 4, -1.6, 5.6)
		p.rel(6.4, .2, 12.6, -1.6, 15.6, -4.6)
		p.rel(1.6, 11.6, -6.6, 22.5, -21.5, 22.5)
		p.cube(19.4, 48, 13, 42.7, 13, 35.4)
		p.rel(0, -4.6, 2.6, -8.1, 6.6, -10.1)
		p.rel(-.3, -.9, -.6, -1.9, -.6, -3)
		p.cube(19, 17.6, 22.4, 14, 27, 14)
	})

	if m != Panicked { // closed beak
		shape(img, ink, func(p *pen) {
			p.move(37.5, 21.5)
			p.line(46, 23.6)
			p.rel(.9, .2, .9, 1.5, 0, 1.8)
			p.line(37.9, 27.5)
		})
	}

	switch m {
	case Calm: // sunglasses
		stroke(img, bg, 20.8, 20, 34.4, 20, 1.1)
		lens := func(c color.Color, in float64) {
			shape(img, c, func(p *pen) {
				p.move(24.4+in, 19.5+in)
				p.line(35.2-in, 19.5+in)
				p.cube(35.4-in, 23.4, 33.8-in, 26.4-in, 30-in/2, 26.4-in)
				p.cube(26.6+in/2, 26.4-in, 24.6+in, 23.6, 24.4+in, 19.5+in)
			})
		}
		lens(bg, 0)
		lens(ink, 1.1)
		stroke(img, bg, 28.4, 23.6, 30.4, 21.8, .8)
	case Nervous: // looks back over its shoulder, sweating
		circle(img, bg, 29, 21.4, 3.2)
		circle(img, ink, 30.6, 21.8, 1.4)
		shape(img, ink, func(p *pen) {
			p.move(16, 12)
			p.cube(14.8, 14.6, 13.6, 15.8, 13.6, 17.4)
			p.cube(13.6, 18.9, 14.7, 19.8, 16, 19.8)
			p.cube(17.3, 19.8, 18.4, 18.9, 18.4, 17.4)
			p.cube(18.4, 15.8, 17.2, 14.6, 16, 12)
		})
	case Panicked: // wide eye, open beak, alarm lines
		circle(img, bg, 29.4, 20.8, 4)
		circle(img, ink, 30.2, 20.8, 1.1)
		polygon(img, ink, [2]float64{36, 19}, [2]float64{46.4, 17.6}, [2]float64{37.6, 24.4})
		polygon(img, ink, [2]float64{37, 23.4}, [2]float64{43.6, 26.8}, [2]float64{36.4, 28})
		stroke(img, ink, 27, 11, 27, 6.6, 1.2)
		stroke(img, ink, 33.6, 12.4, 35.8, 8.6, 1.2)
		stroke(img, ink, 20.4, 12.4, 18.2, 8.6, 1.2)
	}
}
