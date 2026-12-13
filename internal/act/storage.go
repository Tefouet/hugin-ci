package act

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ToolVolume is the volume act keeps the setup-* tools in.
const ToolVolume = "act-toolcache"

// actCacheDirs are act's folders: the actions/cache server's store and the
// downloaded actions, under XDG_CACHE_HOME or ~/.cache as act places them.
func actCacheDirs(home, xdgCache string) []string {
	base := xdgCache
	if base == "" {
		base = filepath.Join(home, ".cache")
	}
	return []string{filepath.Join(base, "actcache"), filepath.Join(base, "act")}
}

func cacheDirs() []string {
	home, _ := os.UserHomeDir()
	return actCacheDirs(home, os.Getenv("XDG_CACHE_HOME"))
}

// WorkflowCacheBytes measures act's folders on this machine. The Docker
// volumes are not counted: Docker does not say their size cheaply.
func WorkflowCacheBytes() int64 { return dirsSize(cacheDirs()) }

func dirsSize(dirs []string) int64 {
	var n int64
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if info, err := d.Info(); err == nil {
					n += info.Size()
				}
			}
			return nil
		})
	}
	return n
}

// PurgeWorkflowCaches empties what workflow runs keep between them: the
// package and tool volumes, the actions/cache store and the downloaded
// actions. Everything that can go goes, even when a volume is in use.
func PurgeWorkflowCaches(ctx context.Context) error {
	return purgeWorkflowCaches(ctx, docker, cacheDirs())
}

func purgeWorkflowCaches(ctx context.Context, run dockerFunc, dirs []string) error {
	var errs []error
	for _, volume := range []string{PackageVolume, ToolVolume} {
		errs = append(errs, removeDocker(ctx, run, "volume", volume))
	}
	for _, dir := range dirs {
		errs = append(errs, os.RemoveAll(dir))
	}
	return errors.Join(errs...)
}

// RunnerImages are the runner images hugin-ci pins, as "image@sha256:…".
func RunnerImages() []string {
	var refs []string
	for _, p := range ImagePins() {
		refs = append(refs, p.Image+"@"+p.Digest)
	}
	return refs
}

// PurgeRunnerImages removes the pinned runner images; the next run pulls
// them again.
func PurgeRunnerImages(ctx context.Context) error {
	return purgeImages(ctx, docker, RunnerImages())
}

func purgeImages(ctx context.Context, run dockerFunc, refs []string) error {
	var errs []error
	for _, ref := range refs {
		errs = append(errs, removeDocker(ctx, run, "image", ref))
	}
	return errors.Join(errs...)
}
