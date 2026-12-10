package tui

// logView scrolls through a run's log; top is the first line shown.
type logView struct {
	lines []string
	top   int
}

// key moves the view by rows lines per page; it reports whether k moved it.
func (v *logView) key(k string, rows int) bool {
	last := max(0, len(v.lines)-rows)
	switch k {
	case "up", "k":
		v.top--
	case "down", "j":
		v.top++
	case "pgup":
		v.top -= rows
	case "pgdown", "space":
		v.top += rows
	case "g", "home":
		v.top = 0
	case "G", "end":
		v.top = last
	default:
		return false
	}
	v.top = min(max(v.top, 0), last)
	return true
}
