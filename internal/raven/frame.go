package raven

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// State is what the raven shows.
type State int

const (
	Idle    State = iota // nothing running: the eye blinks now and then
	Running              // stands up on the beat and the bars light in turn
	Passed               // a small hop, then still
	Failed               // middle bar off
)

const (
	blinkEvery = 4 * time.Second
	blinkFor   = 150 * time.Millisecond
	blinkAt    = blinkEvery - blinkFor // first blink after entering Idle
	runPeriod  = 600 * time.Millisecond
	runStep    = 100 * time.Millisecond
	hopFor     = 300 * time.Millisecond
)

var colors = map[State]string{
	Idle:    "#14805e",
	Running: "#d4a72c",
	Passed:  "#14805e",
	Failed:  "#d1242f",
}

// pose is what a frame changes from the still drawing. The raven always
// moves as one piece, so its shape never breaks at these few pixels.
type pose struct {
	up      bool // the raven rises (by the mask's rise)
	stretch bool // the legs stay on the pipeline while it rises
	blink   bool
	bars    [3]bool
}

func poseAt(s State, t time.Duration) pose {
	p := pose{bars: [3]bool{true, true, true}}
	switch s {
	case Idle:
		p.blink = t%blinkEvery >= blinkAt
	case Running: // stands up on the beat while the steps light in turn
		ph := t % runPeriod
		if ph < runPeriod/2 {
			p.up, p.stretch = true, true
		}
		p.bars = [3]bool{}
		p.bars[int(ph/(runPeriod/3))] = true
	case Passed: // a small hop
		if t < hopFor {
			p.up = true
		}
	case Failed: // the middle step goes out
		p.bars[1] = false
	}
	return p
}

// NextChange returns how long the frame stays the same after t, or 0 when it
// never changes again.
func NextChange(s State, t time.Duration) time.Duration {
	switch s {
	case Idle:
		if ph := t % blinkEvery; ph < blinkAt {
			return blinkAt - ph
		} else {
			return blinkEvery - ph
		}
	case Running:
		return runStep
	case Passed:
		if t < hopFor {
			return hopFor - t
		}
	}
	return 0
}

// bodyLayer is the raven's body in pose p.
func bodyLayer(m *mask, p pose) [][]bool {
	g := grid(m.w, m.h)
	lift := m.lift(p)
	for y := range m.h {
		for x := range m.w {
			if m.body[y][x] && y-lift >= 0 {
				g[y-lift][x] = true
			}
		}
	}
	return g
}

// lift is how many pixels the raven rises in pose p.
func (m *mask) lift(p pose) int {
	if p.up {
		return m.rise
	}
	return 0
}

// quadrants maps the four pixels of a cell (bit 0 top left, 1 top right,
// 2 bottom left, 3 bottom right) to a character.
var quadrants = []rune(" ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█")

// Frame draws the raven in state s, t after entering it. Every line has the
// width Dims gives; with color, lines carry the state's colour.
func Frame(s State, t time.Duration, size Size, color bool) []string {
	m := maskFor(size)
	p := poseAt(s, t)
	g := bodyLayer(m, p)
	lift := m.lift(p)
	set := func(x, y int) {
		if y >= 0 && y < m.h {
			g[y][x] = true
		}
	}
	for y := range m.h {
		for x := range m.w {
			if p.blink && m.eye[y][x] {
				set(x, y-lift)
			}
			if m.legs[y][x] {
				set(x, y-lift)
				if p.stretch { // the legs reach down to the pipeline
					for d := range lift {
						set(x, y-d)
					}
				}
			}
			for i, on := range p.bars {
				if on && m.bars[i][y][x] {
					set(x, y)
				}
			}
		}
	}
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(colors[s]))
	lines := make([]string, m.h/2)
	var b strings.Builder
	for row := range lines {
		b.Reset()
		for c := range m.cols {
			if m.perCell == 2 {
				i := 0
				for bit, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					if g[2*row+d[1]][2*c+d[0]] {
						i |= 1 << bit
					}
				}
				b.WriteRune(quadrants[i])
				continue
			}
			top, bot := g[2*row][c], g[2*row+1][c]
			switch {
			case top && bot:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bot:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}
		lines[row] = b.String()
		if color {
			lines[row] = style.Render(lines[row])
		}
	}
	return lines
}
