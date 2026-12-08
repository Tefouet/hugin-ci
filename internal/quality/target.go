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

// baseCandidates are tried in order when the remote sha gives no base.
var baseCandidates = []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master"}

// ResolveTarget picks the first ref whose LocalSHA == HEAD and resolves its base:
// RemoteSHA if non-zero and HasCommit; else merge-base with origin/HEAD,
// origin/main, origin/master (first that exists); else "".
// With refs == nil (verify, accept) the HEAD itself is the target.
func ResolveTarget(ctx context.Context, r gitx.Repo, refs []PushRef) (Target, error) {
	head, err := r.HeadSHA(ctx)
	if err != nil {
		return Target{}, err
	}
	if refs == nil {
		return Target{Ref: PushRef{LocalRef: "HEAD", LocalSHA: head}, Run: true, Base: resolveBase(ctx, r, "")}, nil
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

func resolveBase(ctx context.Context, r gitx.Repo, remoteSHA string) string {
	if remoteSHA != "" && !allZeros(remoteSHA) && r.HasCommit(ctx, remoteSHA) {
		return remoteSHA
	}
	for _, name := range baseCandidates {
		if sha, ok := r.MergeBase(ctx, "HEAD", name); ok {
			return sha
		}
	}
	return ""
}
