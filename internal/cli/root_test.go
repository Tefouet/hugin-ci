package cli

import (
	"bytes"
	"runtime/debug"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	var out, errb bytes.Buffer
	code := Execute([]string{"version"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr=%q", code, errb.String())
	}
	if got := strings.TrimSpace(out.String()); got != "hugin-ci dev" {
		t.Fatalf("stdout = %q, want %q", got, "hugin-ci dev")
	}
}

func TestResolveVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true }
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	cases := []struct {
		ldflags string
		bi      func() (*debug.BuildInfo, bool)
		want    string
	}{
		{"1.2.3", info("v9.9.9"), "1.2.3"},
		{"dev", info("v1.4.0"), "v1.4.0"},
		{"dev", info("(devel)"), "dev"},
		{"dev", info(""), "dev"},
		{"dev", none, "dev"},
	}
	for _, c := range cases {
		if got := resolveVersion(c.ldflags, c.bi); got != c.want {
			t.Errorf("resolveVersion(%q) = %q, want %q", c.ldflags, got, c.want)
		}
	}
}

func TestUnknownCommandFails(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Execute([]string{"nope"}, &out, &errb); code == 0 {
		t.Fatal("expected non-zero exit code")
	}
	if errb.Len() == 0 {
		t.Fatal("expected an error message on stderr")
	}
}

func TestHelpIsLocalized(t *testing.T) {
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	var out, errb bytes.Buffer
	if code := Execute([]string{"--help"}, &out, &errb); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(out.String(), "hooks Git globaux") {
		t.Fatalf("help not in French: %q", out.String())
	}
}
