package act

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDefaultPlatformsPinned(t *testing.T) {
	re := regexp.MustCompile(`^[a-z0-9.-]+=catthehacker/ubuntu@sha256:[0-9a-f]{64}$`)
	var labels []string
	for _, p := range defaultPlatforms {
		if !re.MatchString(p) {
			t.Errorf("not pinned by digest: %q", p)
		}
		label, _, _ := strings.Cut(p, "=")
		labels = append(labels, label)
	}
	if want := []string{"ubuntu-latest", "ubuntu-24.04", "ubuntu-22.04", "ubuntu-20.04"}; !slices.Equal(labels, want) {
		t.Errorf("labels %v, want %v", labels, want)
	}
}

func TestPlatformArgsActrcUnchanged(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	exists := func(p string) bool { return p == filepath.Join(root, ".actrc") }
	if args := platformArgs(root, home, "", "", exists); len(args) != 0 {
		t.Fatalf("%v", args)
	}
	if args := platformArgs(root, home, "", "", func(string) bool { return false }); len(args) != 8 || args[0] != "-P" {
		t.Fatalf("%v", args)
	}
}
