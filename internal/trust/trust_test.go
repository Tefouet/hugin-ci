package trust

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/checks"
)

var (
	lint = checks.TrustItem{Check: "node", Command: "pnpm run lint => eslint ."}
	test = checks.TrustItem{Check: "node", Command: "pnpm run test => vitest run"}
	bail = checks.TrustItem{Check: "node", Command: "pnpm run test => vitest run --bail"}
)

func TestFingerprintOrderIndependent(t *testing.T) {
	a := Fingerprint([]checks.TrustItem{lint, test})
	if b := Fingerprint([]checks.TrustItem{test, lint}); a != b || len(a) != 64 {
		t.Fatalf("%q vs %q", a, b)
	}
	if c := Fingerprint([]checks.TrustItem{lint, bail}); c == a {
		t.Fatal("different items, same fingerprint")
	}
}

func TestCompare(t *testing.T) {
	d := Compare([]checks.TrustItem{lint, test}, []checks.TrustItem{lint, bail})
	if !slices.Equal(d.Added, []checks.TrustItem{bail}) || !slices.Equal(d.Removed, []checks.TrustItem{test}) {
		t.Fatalf("%+v", d)
	}
}

func TestStoreApproveGet(t *testing.T) {
	s := Open(t.TempDir())
	root := t.TempDir()
	if _, ok, err := s.Get(root); ok || err != nil {
		t.Fatalf("empty store: ok %v err %v", ok, err)
	}
	if err := s.Approve(root, []checks.TrustItem{lint, test}); err != nil {
		t.Fatal(err)
	}
	e, ok, err := s.Get(root)
	if !ok || err != nil || e.Fingerprint != Fingerprint([]checks.TrustItem{lint, test}) || len(e.Items) != 2 || e.ApprovedAt.IsZero() {
		t.Fatalf("entry %+v ok %v err %v", e, ok, err)
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(s.path), "trust.json"))
	if err != nil || (info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
		t.Fatalf("file mode %v err %v", info, err)
	}
}

func TestStoreForget(t *testing.T) {
	s := Open(t.TempDir())
	root := t.TempDir()
	s.Approve(root, []checks.TrustItem{lint})
	if err := s.Forget(root); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Get(root); ok {
		t.Fatal("still approved")
	}
}

func TestStoreList(t *testing.T) {
	s := Open(t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	s.Approve(a, []checks.TrustItem{lint})
	s.Approve(b, []checks.TrustItem{test})
	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list %v err %v", list, err)
	}
}

func TestStoreCorruptFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trust.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	root := t.TempDir()
	if _, ok, err := s.Get(root); ok || !errors.Is(err, ErrCorrupt) {
		t.Fatalf("ok %v err %v", ok, err)
	}
	if err := s.Approve(root, []checks.TrustItem{lint}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(root); !ok || err != nil {
		t.Fatalf("after approve: ok %v err %v", ok, err)
	}
}

func TestStoreConcurrentApprove(t *testing.T) {
	dir := t.TempDir()
	a, b := t.TempDir(), t.TempDir()
	var wg sync.WaitGroup
	for _, root := range []string{a, b} {
		wg.Go(func() {
			s := Open(dir)
			for i := range 50 {
				if err := s.Approve(root, []checks.TrustItem{{Check: "node", Command: fmt.Sprint(i)}}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	list, err := Open(dir).List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list %v err %v", list, err)
	}
}
