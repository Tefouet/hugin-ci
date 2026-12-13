package act

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestActCacheDirs(t *testing.T) {
	if got := actCacheDirs("/home/u", ""); !slices.Equal(got, []string{"/home/u/.cache/actcache", "/home/u/.cache/act"}) {
		t.Errorf("default: %v", got)
	}
	if got := actCacheDirs("/home/u", "/xdg"); !slices.Equal(got, []string{"/xdg/actcache", "/xdg/act"}) {
		t.Errorf("XDG_CACHE_HOME: %v", got)
	}
}

func TestPurgeWorkflowCaches(t *testing.T) {
	dir := t.TempDir()
	cached := filepath.Join(dir, "actcache")
	if err := os.MkdirAll(filepath.Join(cached, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cached, "x", "blob"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirs := []string{cached, filepath.Join(dir, "missing")}
	if n := dirsSize(dirs); n != 5 {
		t.Fatalf("size %d", n)
	}
	var removed []string
	err := purgeWorkflowCaches(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
		removed = append(removed, strings.Join(args, " "))
		return nil, nil
	}, dirs)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []string{"volume rm hugin-ci-packages", "volume rm act-toolcache"}) {
		t.Fatalf("docker %v", removed)
	}
	if _, err := os.Stat(cached); !os.IsNotExist(err) {
		t.Fatalf("folder still there: %v", err)
	}
}

// A volume in use stops nothing else: the folders are still emptied.
func TestPurgeWorkflowCachesInUse(t *testing.T) {
	cached := filepath.Join(t.TempDir(), "act")
	if err := os.MkdirAll(cached, 0o755); err != nil {
		t.Fatal(err)
	}
	err := purgeWorkflowCaches(context.Background(), func(context.Context, ...string) ([]byte, error) {
		return []byte("Error response from daemon: remove act-toolcache: volume is in use - [3f2a]"), errors.New("exit status 1")
	}, []string{cached})
	if !errors.Is(err, ErrInUse) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(cached); !os.IsNotExist(err) {
		t.Fatalf("folder still there: %v", err)
	}
}

func TestPurgeRunnerImages(t *testing.T) {
	var refs []string
	err := purgeImages(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
		refs = append(refs, args[len(args)-1])
		if args[0] != "image" || args[1] != "rm" {
			t.Fatalf("args %v", args)
		}
		return []byte("Error response from daemon: No such image: x"), errors.New("exit status 1")
	}, []string{"a@sha256:1", "b@sha256:2"})
	if err != nil || !slices.Equal(refs, []string{"a@sha256:1", "b@sha256:2"}) {
		t.Fatalf("refs %v, err %v", refs, err)
	}
	err = purgeImages(context.Background(), func(context.Context, ...string) ([]byte, error) {
		return []byte("Error response from daemon: conflict: unable to remove repository reference \"a\" (must force) - container 3f2a is using its referenced image 9c1b"), errors.New("exit status 1")
	}, []string{"a@sha256:1"})
	if !errors.Is(err, ErrInUse) {
		t.Fatalf("in use: %v", err)
	}
	if len(RunnerImages()) == 0 || !strings.Contains(RunnerImages()[0], "@sha256:") {
		t.Fatalf("runner images %v", RunnerImages())
	}
}
