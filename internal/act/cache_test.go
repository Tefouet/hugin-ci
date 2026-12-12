package act

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestPurgeRemovesTheVolume(t *testing.T) {
	var got []string
	err := purge(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
		got = args
		return []byte(PackageVolume + "\n"), nil
	})
	if err != nil || !slices.Equal(got, []string{"volume", "rm", PackageVolume}) {
		t.Fatalf("args %v, err %v", got, err)
	}
}

func TestPurgeOfAMissingVolumeSucceeds(t *testing.T) {
	err := purge(context.Background(), func(context.Context, ...string) ([]byte, error) {
		return []byte("Error response from daemon: get hugin-ci-packages: no such volume\n"), errors.New("exit status 1")
	})
	if err != nil {
		t.Fatalf("err %v", err)
	}
}

func TestPurgeOfAVolumeInUse(t *testing.T) {
	err := purge(context.Background(), func(context.Context, ...string) ([]byte, error) {
		return []byte("Error response from daemon: remove hugin-ci-packages: volume is in use - [3f2a]\n"), errors.New("exit status 1")
	})
	if !errors.Is(err, ErrPackageCacheInUse) {
		t.Fatalf("err %v", err)
	}
}

func TestPurgeReportsOtherFailures(t *testing.T) {
	err := purge(context.Background(), func(context.Context, ...string) ([]byte, error) {
		return []byte("Cannot connect to the Docker daemon\n"), errors.New("exit status 1")
	})
	if err == nil || errors.Is(err, ErrPackageCacheInUse) || !strings.Contains(err.Error(), "Cannot connect to the Docker daemon") {
		t.Fatalf("err %v", err)
	}
}

func TestPurgeReadsOtherEngines(t *testing.T) {
	for out, want := range map[string]error{
		"Error: No such volume: hugin-ci-packages":                       nil,
		"Error: hugin-ci-packages: volume is being used: container 3f2a": ErrPackageCacheInUse,
	} {
		err := purge(context.Background(), func(context.Context, ...string) ([]byte, error) {
			return []byte(out), errors.New("exit status 1")
		})
		if !errors.Is(err, want) && err != want {
			t.Errorf("%q: %v", out, err)
		}
	}
}
