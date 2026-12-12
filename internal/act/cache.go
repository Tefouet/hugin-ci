package act

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ErrPackageCacheInUse: a running job container still uses the volume.
var ErrPackageCacheInUse = errors.New("the package cache is in use by a running job")

// PurgePackageCache removes the package volume. The next run fills it again
// from the network. A volume that does not exist is already purged.
func PurgePackageCache(ctx context.Context) error {
	return purge(ctx, func(ctx context.Context, args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	})
}

func purge(ctx context.Context, docker func(context.Context, ...string) ([]byte, error)) error {
	out, err := docker(ctx, "volume", "rm", PackageVolume)
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "no such volume"):
		return nil
	case strings.Contains(lower, "volume is in use"), strings.Contains(lower, "volume is being used"):
		return ErrPackageCacheInUse
	case msg == "":
		return err
	}
	return fmt.Errorf("%s: %w", msg, err)
}
