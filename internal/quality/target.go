// Package quality computes the quality gate: what a push changes and how the
// changed code measures up.
package quality

import (
	"bufio"
	"context"
	"io"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
)

// PushRef is one "<lref> <lsha> <rref> <rsha>" line of the pre-push stdin.
type PushRef struct{ LocalRef, LocalSHA, RemoteRef, RemoteSHA string }

// Deletes reports whether the push removes the remote ref (local sha all zeros).
func (p PushRef) Deletes() bool { return allZeros(p.LocalSHA) }

func allZeros(sha string) bool {
	return sha != "" && strings.Trim(sha, "0") == ""
}

// ParsePush reads "<lref> <lsha> <rref> <rsha>" lines. Blank lines are
// skipped and CRLF or extra spaces tolerated. A malformed line, or a read
// error, sets malformed: callers then run the checks, as in phase 1.
func ParsePush(r io.Reader) (refs []PushRef, malformed bool) {
	if r == nil {
		return nil, false
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text()) // \r is a space for Fields
		if len(f) == 0 {
			continue
		}
		if len(f) != 4 {
			malformed = true
			continue
		}
		refs = append(refs, PushRef{LocalRef: f[0], LocalSHA: f[1], RemoteRef: f[2], RemoteSHA: f[3]})
	}
	return refs, malformed || sc.Err() != nil
}

// Target is the pushed ref the gate applies to.
type Target struct {
	Ref     PushRef  // zero when Run is false
	Run     bool     // a pushed ref matches HEAD
	Base    string   // "" = no base
	Skipped []string // LocalRefs of non-delete refs whose LocalSHA is not HEAD
}

// FirstPush reports whether the gate has nothing to compare with on a push
// that creates the branch on the remote: no remote sha and no origin ref,
// as on the first push to a new, empty repository. Measuring would count
// the whole project as changed. A verify (no remote sha at all) keeps
// measuring all the code against the absolute thresholds.
func (t Target) FirstPush() bool {
	return t.Run && t.Base == "" && allZeros(t.Ref.RemoteSHA)
}

// baseCandidates are tried in order when the remote sha gives no base.
var baseCandidates = []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master"}

// ResolveTarget picks the first ref whose LocalSHA == HEAD and resolves its base:
// RemoteSHA if non-zero, present and an ancestor of HEAD; else merge-base with
// origin/HEAD, origin/main, origin/master (first that exists); else merge-base
// with RemoteSHA when present (rebased branch, no origin ref); else "".
// With refs == nil (verify, accept) the HEAD itself is the target, and the
// remote sha is the one a push of the current branch would most likely
// report (see trackedSHA), so verify and accept measure against the same
// base as the pre-push gate.
func ResolveTarget(ctx context.Context, r gitx.Repo, refs []PushRef) (Target, error) {
	head, err := r.HeadSHA(ctx)
	if err != nil {
		return Target{}, err
	}
	if refs == nil {
		return Target{Ref: PushRef{LocalRef: "HEAD", LocalSHA: head}, Run: true, Base: resolveBase(ctx, r, trackedSHA(ctx, r))}, nil
	}
	var t Target
	var others []string
	for _, ref := range refs {
		if ref.Deletes() {
			continue
		}
		if ref.LocalSHA == head {
			// The first match is the target; later ones push the same
			// content under another name and are covered by its gate.
			if !t.Run {
				t.Ref, t.Run = ref, true
			}
			continue
		}
		others = append(others, ref.LocalRef)
	}
	t.Skipped = others
	if t.Run {
		t.Base = resolveBase(ctx, r, t.Ref.RemoteSHA)
	}
	return t, nil
}

// resolveBase picks the base for the sha the remote (or its local copy) has.
// A known sha that is an ancestor of HEAD is the base. When it is not (the
// branch was rebased and force-pushed, so the old tip is off HEAD's
// history), the fork point from the default branch is the base, so main's
// commits are not counted as the user's changes; with no default branch ref,
// the merge-base with the old sha itself.
func resolveBase(ctx context.Context, r gitx.Repo, remoteSHA string) string {
	known := remoteSHA != "" && !allZeros(remoteSHA) && r.HasCommit(ctx, remoteSHA)
	if known && r.IsAncestor(ctx, remoteSHA, "HEAD") {
		return remoteSHA
	}
	for _, name := range baseCandidates {
		if sha, ok := r.MergeBase(ctx, "HEAD", name); ok {
			return sha
		}
	}
	if known {
		if sha, ok := r.MergeBase(ctx, "HEAD", remoteSHA); ok {
			return sha
		}
	}
	return ""
}

// trackedSHA is the local copy of what the remote has for the current
// branch, standing in for the pre-push remote sha when there is no push:
// the remote-tracking ref `git push` would update (@{push}); else the
// upstream (@{upstream}) when it is an ancestor of HEAD, which rules out a
// branch that tracks a main that moved on (its merge-base is the right
// base then). "" when neither applies (detached HEAD, no remote branch).
func trackedSHA(ctx context.Context, r gitx.Repo) string {
	rev := func(spec string) string {
		out, err := r.Git(ctx, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if sha := rev("@{push}"); sha != "" {
		return sha
	}
	if sha := rev("@{upstream}"); sha != "" {
		if r.IsAncestor(ctx, sha, "HEAD") {
			return sha
		}
	}
	return ""
}
