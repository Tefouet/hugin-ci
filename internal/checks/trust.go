package checks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
)

// TrustItem is one command a language check takes from the repository.
type TrustItem struct{ Check, Command string }

// TrustItems lists, for each language check PrePush would run, what the
// repository decides it runs: the commands of .hugin-ci.yml, the package.json
// scripts with their bodies, or a built-in marker for the other languages so
// that a repository never approved still needs an approval. A package.json
// that cannot be parsed is an item of its own (its SHA-256). The error is
// kept for future sources; today it is always nil.
func TrustItems(r gitx.Repo, c config.Config) ([]TrustItem, error) {
	var items []TrustItem
	for _, l := range detected(r, c) {
		if cmds := c.Commands[l.id]; len(cmds) > 0 {
			for _, cmd := range cmds {
				items = append(items, TrustItem{l.id, cmd})
			}
			continue
		}
		if l.id != "node" {
			items = append(items, TrustItem{l.id, "hugin-ci built-in " + l.id})
			continue
		}
		pkg, err := readPackageJSON(r.Root)
		if err != nil {
			// The node check fails on it, but the others still run: the
			// file stands for itself, so any edit to it needs an approval.
			data, _ := os.ReadFile(filepath.Join(r.Root, "package.json"))
			sum := sha256.Sum256(data)
			items = append(items, TrustItem{"node", "unparseable package.json sha256:" + hex.EncodeToString(sum[:])})
			continue
		}
		manager := nodeManager(r.Root, pkg)
		for _, s := range nodeScripts(pkg) {
			// npm and yarn run pre<s> and post<s> around <s>.
			for _, name := range []string{"pre" + s, s, "post" + s} {
				if body, ok := pkg.Scripts[name]; ok {
					items = append(items, TrustItem{"node", manager + " run " + name + " => " + scriptBody(body)})
				}
			}
		}
	}
	return items, nil
}

// scriptBody is the script text, or the raw JSON when it is not a string.
func scriptBody(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
