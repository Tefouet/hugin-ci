package checks

import (
	"encoding/json"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
)

// TrustItem is one command a language check takes from the repository.
type TrustItem struct{ Check, Command string }

// TrustItems lists, for each language check PrePush would run, what the
// repository decides it runs: the commands of .hugin-ci.yml, the package.json
// scripts with their bodies, or a built-in marker for the other languages so
// that a repository never approved still needs an approval. It fails when the
// package.json the node check would read cannot be parsed.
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
			return nil, err
		}
		manager := nodeManager(r.Root, pkg)
		for _, s := range nodeScripts(pkg) {
			items = append(items, TrustItem{"node", manager + " run " + s + " => " + scriptBody(pkg.Scripts[s])})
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
