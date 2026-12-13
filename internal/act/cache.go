package act

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ErrInUse: a container still uses the volume or the image.
var ErrInUse = errors.New("in use by a container")

type dockerFunc func(context.Context, ...string) ([]byte, error)

// docker runs the Docker CLI with a time limit.
func docker(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return exec.CommandContext(ctx, "docker", args...).CombinedOutput()
}

// PurgePackageCache removes the package volume. The next run fills it again
// from the network. A volume that does not exist is already purged.
func PurgePackageCache(ctx context.Context) error {
	return purge(ctx, docker)
}

func purge(ctx context.Context, run dockerFunc) error {
	return removeDocker(ctx, run, "volume", PackageVolume)
}

// removeDocker removes a volume or an image. One already gone is removed;
// one a container uses (running, or left by a stopped run) is ErrInUse.
// Docker Engine, older Docker CLIs and Podman word these differently.
func removeDocker(ctx context.Context, run dockerFunc, kind, name string) error {
	out, err := run(ctx, kind, "rm", name)
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "no such volume"), strings.Contains(lower, "no such image"):
		return nil
	case strings.Contains(lower, "volume is in use"), strings.Contains(lower, "volume is being used"),
		strings.Contains(lower, "is using its referenced image"), strings.Contains(lower, "image is in use"),
		strings.Contains(lower, "image is being used"):
		return ErrInUse
	case msg == "":
		return err
	}
	return fmt.Errorf("%s: %w", msg, err)
}
