package raven

import (
	"math"
	"sync"
)

// Size picks one of the two drawings.
type Size int

const (
	Large Size = iota // the home screen
	Small             // the header of the other tabs
)

func cellWidth(size Size) int {
	if size == Small {
		return 10
	}
	return 28
}

// mask holds the pixels of each part at one size; two pixels per cell
// vertically, so pixels are square.
type mask struct {
	w, h    int // pixels
	scale   float64
	body    [][]bool // outline without the eye, head excluded
	head    [][]bool // head pixels (the eye is a hole)
	eye     [][]bool // pixels the blink fills
	legs    [][]bool
	bars    [3][][]bool
	headTop int // first row of the head
	headBot int // last row of the head
}

var (
	masksMu sync.Mutex
	masks   = map[Size]*mask{}
)

func maskFor(size Size) *mask {
	masksMu.Lock()
	defer masksMu.Unlock()
	if m, ok := masks[size]; ok {
		return m
	}
	m := build(size)
	masks[size] = m
	return m
}

func grid(w, h int) [][]bool {
	g := make([][]bool, h)
	for i := range g {
		g[i] = make([]bool, w)
	}
	return g
}

func build(size Size) *mask {
	w := cellWidth(size)
	scale := (maxX - minX) / float64(w)
	h := int(math.Ceil((maxY - minY) / scale))
	if h%2 == 1 {
		h++
	}
	m := &mask{w: w, h: h, scale: scale, body: grid(w, h), head: grid(w, h), eye: grid(w, h), legs: grid(w, h), headTop: h, headBot: -1}
	for i := range m.bars {
		m.bars[i] = grid(w, h)
	}
	for y := range h {
		for x := range w {
			p := m.center(x, y)
			if body.inside(p) {
				if inRect(eyeRect, p) {
					m.eye[y][x] = true
				} else if p.y < headBelow && p.x > headRight {
					m.head[y][x] = true
					m.headTop, m.headBot = min(m.headTop, y), max(m.headBot, y)
				} else {
					m.body[y][x] = true
				}
			}
			for _, r := range legRects {
				if inRect(r, p) {
					m.legs[y][x] = true
				}
			}
			for i, r := range barRects {
				if inRect(r, p) {
					m.bars[i][y][x] = true
				}
			}
		}
	}
	return m
}

func (m *mask) center(x, y int) point {
	return point{minX + (float64(x)+0.5)*m.scale, minY + (float64(y)+0.5)*m.scale}
}

// Dims returns the size of a frame, in terminal cells.
func Dims(size Size) (width, height int) {
	m := maskFor(size)
	return m.w, m.h / 2
}
