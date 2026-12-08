package scan

import (
	"context"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/quality"
)

// Churn counts, per tracked file, the non-merge commits since since that
// touched it. Renames are detected (-M) and followed: commits made under an
// older name count for the file's current name. Only paths in the current
// tracked list are kept, so files deleted since are absent. A repository
// with no commit yet gives an empty map.
//
// It reads `git log --name-status` rather than --name-only, which names
// only the new path of a rename and so cannot carry older commits over.
func Churn(ctx context.Context, repo gitx.Repo, since time.Time) (map[string]int, error) {
	out := map[string]int{}
	if !repo.HasCommit(ctx, "HEAD") {
		return out, nil
	}
	tracked, err := quality.TrackedFiles(ctx, repo)
	if err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(tracked))
	for _, f := range tracked {
		keep[f] = true
	}
	log, err := repo.Git(ctx, "-c", "core.quotePath=false", "log", "--no-merges", "-M", "--no-color",
		"--no-ext-diff", "--since="+since.Format(time.RFC3339), "--name-status", "-z", "--format=%x01", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	// Newest first: a rename old -> new maps old to whatever new is now
	// called, for the older commits that follow.
	alias := map[string]string{}
	resolve := func(p string) string {
		if n, ok := alias[p]; ok {
			return n
		}
		return p
	}
	seen := map[string]bool{} // paths counted for the current commit
	count := func(p string) {
		if p = resolve(p); !seen[p] {
			seen[p] = true
			out[p]++
		}
	}
	fields := strings.Split(string(log), "\x00")
	for i := 0; i < len(fields); i++ {
		f := strings.TrimLeft(fields[i], "\n")
		switch {
		case f == "":
		case f == "\x01":
			clear(seen)
		case (f[0] == 'R' || f[0] == 'C') && i+2 < len(fields):
			from, to := fields[i+1], fields[i+2]
			i += 2
			count(to)
			if f[0] == 'R' {
				alias[from] = resolve(to)
			}
		case i+1 < len(fields):
			i++
			count(fields[i])
		}
	}
	for p := range out {
		if !keep[p] {
			delete(out, p)
		}
	}
	return out, nil
}
