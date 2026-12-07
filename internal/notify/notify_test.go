package notify

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestEscapeAppleScript(t *testing.T) {
	cases := []struct{ in, want string }{
		{`a "b" \c`, `"a \"b\" \\c"`},
		{"plain", `"plain"`},
		{"line1\nline2\r\nline3", `"line1 line2  line3"`},
		{`\"`, `"\\\""`},
	}
	for _, c := range cases {
		if got := escapeAppleScript(c.in); got != c.want {
			t.Errorf("escapeAppleScript(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestAppleScriptArgs(t *testing.T) {
	got := appleScriptArgs("t", `b "x"`)
	want := []string{"-e", `display notification "b \"x\"" with title "t"`}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("appleScriptArgs = %q, want %q", got, want)
	}
}

func TestToastPassesTextThroughEnvOnly(t *testing.T) {
	title, body := `T"; calc #`, "B'$(x)"
	env := toastEnv(title, body)
	if !reflect.DeepEqual(env, []string{"HUGIN_CI_TITLE=" + title, "HUGIN_CI_BODY=" + body}) {
		t.Errorf("toastEnv = %q", env)
	}
	for _, s := range []string{title, body} {
		if strings.Contains(toastScript, s) {
			t.Errorf("script must not embed %q", s)
		}
	}
	for _, s := range []string{"ToastText02", "$env:HUGIN_CI_TITLE", "$env:HUGIN_CI_BODY"} {
		if !strings.Contains(toastScript, s) {
			t.Errorf("script missing %q", s)
		}
	}
}

func TestRecorder(t *testing.T) {
	r := &Recorder{}
	var n Notifier = r
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = n.Notify("t", "b") }()
	}
	wg.Wait()
	if len(r.Calls) != 20 || r.Calls[0] != [2]string{"t", "b"} {
		t.Errorf("Calls = %v", r.Calls)
	}
}
