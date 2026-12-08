package quality

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/config"
)

func TestMissingToolsGoLibraryNoDeadcode(t *testing.T) {
	notFound := func(string) (string, error) { return "", errors.New("absent") }
	q := config.Quality{DeadCode: true}
	run := func(files map[string]string) []string {
		root := t.TempDir()
		var tracked []string
		for name, body := range files {
			p := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			tracked = append(tracked, name)
		}
		return MissingTools(root, tracked, q, notFound)
	}
	lib := map[string]string{"go.mod": "module x\n", "lib.go": "package lib\n"}
	if got := run(lib); len(got) != 0 {
		t.Fatalf("library: deadcode must not be suggested, got %v", got)
	}
	withMain := map[string]string{"go.mod": "module x\n", "lib.go": "package lib\n", "cmd/x/main.go": "package main\n\nfunc main() {}\n"}
	if got := run(withMain); !reflect.DeepEqual(got, []string{"deadcode"}) {
		t.Fatalf("main package: want deadcode, got %v", got)
	}
	ignored := map[string]string{"go.mod": "module x\n", "lib.go": "package lib\n",
		"a_test.go": "package main\n", "testdata/m/main.go": "package main\n", "broken.go": "not go"}
	if got := run(ignored); len(got) != 0 {
		t.Fatalf("test and testdata files do not count, got %v", got)
	}
}
