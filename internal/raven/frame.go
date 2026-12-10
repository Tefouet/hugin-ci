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
	Running              // the head bobs and the bars light in turn
	Passed               // a small hop, then still
	Failed               // head down, middle bar off
)

const (
	blinkEvery = 4 * time.Second
	blinkFor   = 150 * time.Millisecond
	blinkAt    = blinkEvery - blinkFor // first blink after entering Idle
	tiltEvery  = 9 * time.Second
	tiltAt     = 6 * time.Second
	tiltFor    = 500 * time.Millisecond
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

// pose is what a frame changes from the still drawing.
type pose struct {
	bodyDy, headDy int // pixels, negative is up
	blink          bool
	bars           [3]bool
}

func poseAt(s State, t time.Duration) pose {
	p := pose{bars: [3]bool{true, true, true}}
	switch s {
	case Idle:
		p.blink = t%blinkEvery >= blinkAt
		if ph := t % tiltEvery; ph >= tiltAt && ph < tiltAt+tiltFor {
			p.headDy = 1
		}
	case Running:
		ph := t % runPeriod
		if ph < runPeriod/2 {
			p.headDy = -1
		}
		p.bars = [3]bool{}
		p.bars[int(ph/(runPeriod/3))] = true
	case Passed:
		if t < hopFor {
			p.bodyDy = -1
		}
	case Failed:
		p.headDy = 1
		p.bars[1] = false
	}
	return p
}

// NextChange returns how long the frame stays the same after t, or 0 when it
// never changes again.
func NextChange(s State, t time.Duration) time.Duration {
	switch s {
	case Idle:
		var blink, tilt time.Duration
		if ph := t % blinkEvery; ph < blinkAt {
			blink = blinkAt - ph
		} else {
			blink = blinkEvery - ph
		}
		switch ph := t % tiltEvery; {
		case ph < tiltAt:
			tilt = tiltAt - ph
		case ph < tiltAt+tiltFor:
			tilt = tiltAt + tiltFor - ph
		default:
			tilt = tiltEvery - ph
		}
		return min(blink, tilt)
	case Running:
		return runStep
	case Passed:
		if t < hopFor {
			return hopFor - t
		}
	}
	return 0
}

// Frame draws the raven in state s, t after entering it. Every line has the
// width Dims gives; with color, lines carry the state's colour.
func Frame(s State, t time.Duration, size Size, color bool) []string {
	m := maskFor(size)
	p := poseAt(s, t)
	g := grid(m.w, m.h)
	set := func(x, y int) {
		if y >= 0 && y < m.h {
			g[y][x] = true
		}
	}
	for y := range m.h {
		for x := range m.w {
			if m.body[y][x] || m.legs[y][x] {
				set(x, y+p.bodyDy)
			}
			for i, on := range p.bars {
				if on && m.bars[i][y][x] {
					set(x, y)
				}
			}
			if m.head[y][x] || (p.blink && m.eye[y][x]) {
				set(x, y+p.bodyDy+p.headDy)
				if p.headDy < 0 && y == m.headBot { // stretch the neck instead of leaving a gap
					set(x, y+p.bodyDy)
				}
			}
		}
	}
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(colors[s]))
	lines := make([]string, m.h/2)
	var b strings.Builder
	for row := range lines {
		b.Reset()
		for x := range m.w {
			top, bot := g[2*row][x], g[2*row+1][x]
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
