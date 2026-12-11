package services

import (
	"context"
	"errors"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/trust"
)

// Trust shows and approves the repository commands a blocked push was
// waiting for.
type Trust struct{ dataDir, configDir string }

func NewTrust(dataDir, configDir string) *Trust { return &Trust{dataDir, configDir} }

// TrustView is what changed since the last approval, one "<check>: <command>"
// per line. Pending is false when everything is approved. Fingerprint names
// the commands shown; Approve takes it back.
type TrustView struct {
	Pending        bool
	Added, Removed []string
	Fingerprint    string
}

func (t *Trust) items(root string) (gitx.Repo, []checks.TrustItem, error) {
	repo, err := gitx.Open(context.Background(), root)
	if err != nil {
		return gitx.Repo{}, nil, err
	}
	cfg, err := config.Load(repo.Root, t.configDir)
	if err != nil {
		return gitx.Repo{}, nil, err
	}
	items, err := checks.TrustItems(repo, cfg)
	return repo, items, err
}

func (t *Trust) Pending(root string) (TrustView, error) {
	repo, items, err := t.items(root)
	if err != nil || len(items) == 0 {
		return TrustView{}, err
	}
	// An unreadable trust.json counts as empty: everything is pending.
	entry, ok, _ := trust.Open(t.dataDir).Get(repo.Root)
	fp := trust.Fingerprint(items)
	if ok && entry.Fingerprint == fp {
		return TrustView{Fingerprint: fp}, nil
	}
	d := trust.Compare(entry.Items, items)
	return TrustView{Pending: true, Added: itemLines(d.Added), Removed: itemLines(d.Removed), Fingerprint: fp}, nil
}

// Approve approves the current commands of root if they are still the ones
// shown (fingerprint, from Pending); otherwise it refuses, so the user looks
// again.
func (t *Trust) Approve(root, fingerprint string) error {
	repo, items, err := t.items(root)
	if err != nil {
		return err
	}
	if trust.Fingerprint(items) != fingerprint {
		return errors.New(i18n.T("app.trust.changed"))
	}
	return trust.Open(t.dataDir).Approve(repo.Root, items)
}

func itemLines(items []checks.TrustItem) []string {
	lines := []string{}
	for _, it := range items {
		lines = append(lines, it.Check+": "+it.Command)
	}
	return lines
}
