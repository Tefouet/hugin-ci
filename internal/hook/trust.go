package hook

import (
	"context"
	"fmt"
	"io"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/trust"
)

// trustID is the check ID of the approval step in a run's events.
const trustID = "trust"

// trustGate compares the commands the checks are about to take from the
// repository with the approved set. In "warn" mode, and for runs the user
// started (verify, the app), it prints what is new or changed and approves
// it. In "ask" mode a pre-push with new or changed commands is blocked: it
// returns the translated reason, "" otherwise.
func trustGate(e Env, repo gitx.Repo, cfg config.Config, m mode, out io.Writer) (blocked string) {
	if cfg.Hooks.Trust == "off" || e.DataDir == "" || (m.kind != "pre-push" && m.kind != "verify") {
		return ""
	}
	items, err := checks.TrustItems(repo, cfg)
	if err != nil || len(items) == 0 {
		return "" // the check itself reports the error
	}
	store := trust.Open(e.DataDir)
	entry, ok, err := store.Get(repo.Root)
	if err != nil {
		fmt.Fprintln(e.Stderr, i18n.T("trust.err.read", err))
	}
	if ok && entry.Fingerprint == trust.Fingerprint(items) {
		return ""
	}
	if ok {
		fmt.Fprintln(out, i18n.T("trust.changed"))
	} else {
		fmt.Fprintln(out, i18n.T("trust.new"))
	}
	printDiff(out, trust.Compare(entry.Items, items))
	if cfg.Hooks.Trust == "ask" && m.kind == "pre-push" {
		reason := i18n.T("trust.ask.blocked")
		fmt.Fprintln(out, reason)
		fmt.Fprintln(out, i18n.T("trust.ask.fix"))
		return reason
	}
	if err := store.Approve(repo.Root, items); err != nil {
		fmt.Fprintln(e.Stderr, i18n.T("trust.err.write", err))
	}
	return ""
}

func printDiff(out io.Writer, d trust.Diff) {
	for _, it := range d.Removed {
		fmt.Fprintf(out, "  - %s: %s\n", it.Check, it.Command)
	}
	for _, it := range d.Added {
		fmt.Fprintf(out, "  + %s: %s\n", it.Check, it.Command)
	}
}

// approveRepo approves the current commands of the repository at dir.
func approveRepo(e Env, dir string) error {
	repo, err := gitx.Open(context.Background(), dir)
	if err != nil {
		return err
	}
	cfg, err := config.Load(repo.Root, e.ConfigDir)
	if err != nil {
		return err
	}
	items, err := checks.TrustItems(repo, cfg)
	if err != nil {
		return err
	}
	return trust.Open(e.DataDir).Approve(repo.Root, items)
}

// Trust is the trust command: with list, it prints the approved projects;
// with forget, it removes one; otherwise it shows the commands of the
// repository at e.Dir, what changed since the last approval, and approves
// them.
func Trust(ctx context.Context, e Env, list bool, forget string) int {
	store := trust.Open(e.DataDir)
	switch {
	case list:
		entries, err := store.List()
		if err != nil {
			fmt.Fprintln(e.Stderr, i18n.T("trust.err.read", err))
			return 2
		}
		if len(entries) == 0 {
			fmt.Fprintln(e.Stdout, i18n.T("trust.list.empty"))
		}
		for _, en := range entries {
			fp := en.Fingerprint
			if len(fp) > 12 { // a hand-edited file may hold less
				fp = fp[:12]
			}
			fmt.Fprintf(e.Stdout, "%s  %s  %s\n", en.ApprovedAt.Local().Format("2006-01-02 15:04"), fp, en.Root)
		}
		return 0
	case forget != "":
		if err := store.Forget(forget); err != nil {
			fmt.Fprintln(e.Stderr, i18n.T("trust.err.write", err))
			return 2
		}
		fmt.Fprintln(e.Stdout, i18n.T("trust.forgotten", forget))
		return 0
	}
	repo, cfg, code, ok := setup(ctx, e, false)
	if !ok {
		return code
	}
	items, err := checks.TrustItems(repo, cfg)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return 2
	}
	if len(items) == 0 {
		fmt.Fprintln(e.Stdout, i18n.T("hook.noplan"))
		return 0
	}
	entry, ok, err := store.Get(repo.Root)
	if err != nil {
		fmt.Fprintln(e.Stderr, i18n.T("trust.err.read", err))
	}
	if ok && entry.Fingerprint == trust.Fingerprint(items) {
		fmt.Fprintln(e.Stdout, i18n.T("trust.already"))
		return 0
	}
	if ok {
		fmt.Fprintln(e.Stdout, i18n.T("trust.changed"))
	} else {
		fmt.Fprintln(e.Stdout, i18n.T("trust.new"))
	}
	printDiff(e.Stdout, trust.Compare(entry.Items, items))
	if err := store.Approve(repo.Root, items); err != nil {
		fmt.Fprintln(e.Stderr, i18n.T("trust.err.write", err))
		return 2
	}
	fmt.Fprintln(e.Stdout, i18n.T("trust.approved"))
	return 0
}
