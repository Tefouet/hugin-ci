package raven

import (
	"math"
	"sync"
)

// Size picks one of the two drawings.
type Size int

const (
	Large Size = iota // the home screen: the raven on its pipeline, half blocks
	Small             // the header of the other tabs: the raven alone, quadrants
)

// mask holds the pixels of each part at one size. Large uses half blocks
// (one pixel wide, two per cell vertically); Small uses quadrant blocks (two
// by two per cell) so the beak and the eye survive at ten-odd columns. Cells
// are about twice as tall as wide, so pixels keep the logo's proportions.
type mask struct {
	cols    int      // cells
	perCell int      // pixels per cell horizontally: 1 (half blocks) or 2 (quadrants)
	rise    int      // pixels the raven rises when it moves: a whole cell row, or 0
	w, h    int      // pixels
	body    [][]bool // the raven's outline without the eye
	eye     [][]bool // pixels the blink fills
	legs    [][]bool
	bars    [3][][]bool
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
	// Large keeps a free cell row on top so the raven can rise into it. It
	// moves by whole cells: a one-pixel move would pair the pixels of each
	// cell differently and change the drawing. Small has no room and stays
	// still; its colour and blink still follow the run.
	m := &mask{cols: 28, perCell: 1, rise: 2}
	bottom, pipeline := maxY, true
	if size == Small {
		// The brand's rule below 32 px: the raven alone, without its pipeline.
		m.cols, m.perCell, m.rise, bottom, pipeline = 12, 2, 0, bodyMaxY, false
	}
	m.w = m.cols * m.perCell
	sx := (maxX - minX) / float64(m.w)
	sy := sx * float64(m.perCell) // a pixel is half a cell high
	top := minY - float64(m.rise)*sy
	m.h = int(math.Round((bottom - top) / sy))
	if m.h%2 == 1 {
		m.h++
	}
	m.body, m.eye, m.legs = grid(m.w, m.h), grid(m.w, m.h), grid(m.w, m.h)
	for i := range m.bars {
		m.bars[i] = grid(m.w, m.h)
	}
	for y := range m.h {
		for x := range m.w {
			p := point{minX + (float64(x)+0.5)*sx, top + (float64(y)+0.5)*sy}
			if body.inside(p) {
				if inRect(eyeRect, p) {
					m.eye[y][x] = true
				} else {
					m.body[y][x] = true
				}
			}
			if !pipeline {
				continue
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

// Dims returns the size of a frame, in terminal cells.
func Dims(size Size) (width, height int) {
	m := maskFor(size)
	return m.cols, m.h / 2
}
