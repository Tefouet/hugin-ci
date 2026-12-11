package act

import (
	"path/filepath"
	"testing"
)

func TestPlatformsDefault(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	ps, fromActrc := Platforms(root, home, "", "", fileExists)
	if fromActrc || len(ps) != len(defaultPlatforms) || ps[0].Label != "ubuntu-latest" || ps[0].Image == "" {
		t.Fatalf("%v %v", ps, fromActrc)
	}
}

func TestPlatformsActrc(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	exists := func(p string) bool { return p == filepath.Join(home, ".actrc") }
	if ps, fromActrc := Platforms(root, home, "", "", exists); !fromActrc || ps != nil {
		t.Fatalf("%v %v", ps, fromActrc)
	}
}
