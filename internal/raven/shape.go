// Package raven draws the hugin-ci logo raven in terminal half blocks and
// animates it according to the state of a run.
package raven

// The shapes below are copied from docs/brand/hugin-ci-logo.svg (the symbol
// part, viewBox units). Curves are flattened when the package loads.

type point struct{ x, y float64 }

type polygon []point

// Bounds of the symbol, in viewBox units.
const (
	minX, maxX = 20.0, 238.0
	minY, maxY = 40.0, 216.0
)

// headBelow and headRight bound the head: body pixels above headBelow and
// right of headRight move with the head.
const (
	headBelow = 84.0
	headRight = 128.0
)

var eyeRect = [4]float64{160, 60, 172, 72} // x0, y0, x1, y1

var legRects = [][4]float64{{124, 166, 133, 204}, {146, 160, 155, 204}}

var barRects = [3][4]float64{{20, 202, 78, 216}, {98, 202, 158, 216}, {178, 202, 236, 216}}

const curveSteps = 8

// body is the raven's outline, beak at the right; the eye is a hole in it.
var body = func() polygon {
	b := pathBuilder{}
	b.move(238, 76)
	b.quad(214, 52, 178, 46)
	b.cubic(166, 40, 148, 40, 140, 52)
	b.quad(132, 62, 130, 74)
	for _, p := range [][2]float64{
		{80, 128}, {26, 178}, {20, 192}, {34, 192}, {88, 162},
	} {
		b.line(p[0], p[1])
	}
	b.cubic(114, 176, 152, 176, 172, 154)
	b.quad(184, 140, 187, 122)
	for _, p := range [][2]float64{
		{197, 116}, {188, 110}, {199, 102}, {191, 96}, {204, 94},
	} {
		b.line(p[0], p[1])
	}
	return b.poly
}()

type pathBuilder struct{ poly polygon }

func (b *pathBuilder) last() point       { return b.poly[len(b.poly)-1] }
func (b *pathBuilder) move(x, y float64) { b.poly = append(b.poly, point{x, y}) }
func (b *pathBuilder) line(x, y float64) { b.poly = append(b.poly, point{x, y}) }

func (b *pathBuilder) quad(cx, cy, x, y float64) {
	p0 := b.last()
	for i := 1; i <= curveSteps; i++ {
		t := float64(i) / curveSteps
		u := 1 - t
		b.line(u*u*p0.x+2*u*t*cx+t*t*x, u*u*p0.y+2*u*t*cy+t*t*y)
	}
}

func (b *pathBuilder) cubic(c1x, c1y, c2x, c2y, x, y float64) {
	p0 := b.last()
	for i := 1; i <= curveSteps; i++ {
		t := float64(i) / curveSteps
		u := 1 - t
		b.line(u*u*u*p0.x+3*u*u*t*c1x+3*u*t*t*c2x+t*t*t*x,
			u*u*u*p0.y+3*u*u*t*c1y+3*u*t*t*c2y+t*t*t*y)
	}
}

// inside reports whether p is inside the polygon (even-odd rule).
func (pg polygon) inside(p point) bool {
	in := false
	for i, j := 0, len(pg)-1; i < len(pg); j, i = i, i+1 {
		a, b := pg[i], pg[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

func inRect(r [4]float64, p point) bool {
	return p.x >= r[0] && p.x < r[2] && p.y >= r[1] && p.y < r[3]
}
