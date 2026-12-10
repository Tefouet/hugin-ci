package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func init() { i18n.Init("en") }

// press builds a key press from its Bubble Tea name ("right", "shift+tab",
// "ctrl+c", "q").
func press(name string) tea.KeyPressMsg {
	var k tea.Key
	if mod, rest, ok := strings.Cut(name, "+"); ok {
		switch mod {
		case "shift":
			k.Mod = tea.ModShift
		case "ctrl":
			k.Mod = tea.ModCtrl
		}
		name = rest
	}
	switch name {
	case "right":
		k.Code = tea.KeyRight
	case "left":
		k.Code = tea.KeyLeft
	case "up":
		k.Code = tea.KeyUp
	case "down":
		k.Code = tea.KeyDown
	case "tab":
		k.Code = tea.KeyTab
	case "enter":
		k.Code = tea.KeyEnter
	case "esc":
		k.Code = tea.KeyEsc
	case "pgdown":
		k.Code = tea.KeyPgDown
	case "pgup":
		k.Code = tea.KeyPgUp
	default:
		k.Code = []rune(name)[0]
		if k.Mod == 0 {
			k.Text = name
		}
	}
	return tea.KeyPressMsg(k)
}

func testModel(t *testing.T, o Options) *Model {
	t.Helper()
	if o.Now == nil {
		start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
		o.Now = func() time.Time { return start }
	}
	if o.History == nil {
		o.History = &fakeHistory{}
	}
	if o.Launcher == nil {
		o.Launcher = &fakeLauncher{}
	}
	m := New(o)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

// send applies messages in order and returns the last command.
func send(m *Model, msgs ...tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	for _, msg := range msgs {
		_, cmd = m.Update(msg)
	}
	return cmd
}

func content(m *Model) string { return m.View().Content }

func TestTabsNavigation(t *testing.T) {
	m := testModel(t, Options{})
	steps := []struct {
		key  string
		want Tab
	}{
		{"right", TabVerify}, {"tab", TabWorkflows}, {"shift+tab", TabVerify}, {"left", TabHome},
		{"left", TabLive}, {"right", TabHome}, {"3", TabWorkflows}, {"5", TabLive},
	}
	for _, s := range steps {
		send(m, press(s.key))
		if m.tab != s.want {
			t.Fatalf("after %q: tab %d, want %d", s.key, m.tab, s.want)
		}
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitWithoutRun(t *testing.T) {
	for _, k := range []string{"q", "ctrl+c"} {
		m := testModel(t, Options{})
		if !isQuit(send(m, press(k))) {
			t.Fatalf("%q does not quit", k)
		}
	}
}

func TestHelpToggle(t *testing.T) {
	m := testModel(t, Options{})
	title := i18n.T("ui.help.title")
	if strings.Contains(content(m), title) {
		t.Fatal("help shown before ?")
	}
	send(m, press("?"))
	if !strings.Contains(content(m), title) {
		t.Fatalf("help missing after ?:\n%s", content(m))
	}
	send(m, press("?"))
	if strings.Contains(content(m), title) {
		t.Fatal("help still shown after a second ?")
	}
}

func TestAnimToggle(t *testing.T) {
	m := testModel(t, Options{Anim: true})
	if m.Init() == nil {
		t.Fatal("animation on, but no frame scheduled")
	}
	send(m, press("a"))
	if cmd := send(m, frameMsg{gen: m.frameGen}); cmd != nil {
		t.Fatal("animation off, but a frame was scheduled")
	}
	if !strings.Contains(content(m), "█") {
		t.Fatal("raven gone with the animation off")
	}
}

func TestNarrowTerminal(t *testing.T) {
	m := testModel(t, Options{Project: "optistore", Branch: "main"})
	send(m, tea.WindowSizeMsg{Width: 40, Height: 10})
	for i, line := range strings.Split(content(m), "\n") {
		if w := lipgloss.Width(line); w > 40 {
			t.Fatalf("line %d is %d wide: %q", i, w, line)
		}
	}
	if strings.Contains(content(m), "█") {
		t.Fatal("raven shown in a 40x10 terminal")
	}
}

func TestNoColor(t *testing.T) {
	m := testModel(t, Options{Color: false})
	if strings.Contains(content(m), "\x1b[") {
		t.Fatal("escape sequence with colour off")
	}
}

func TestHeaderNamesProject(t *testing.T) {
	m := testModel(t, Options{Project: "optistore", Branch: "main"})
	if !strings.Contains(content(m), "optistore · main") {
		t.Fatalf("header without project and branch:\n%s", content(m))
	}
}
