package tui

import (
	"strings"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// digestShown is how many hex digits of an image digest the line keeps.
const digestShown = 12

// provenanceLine says what a run ran: its commit, a changed tree, the tools
// and act's images. The app's provenance.ts writes the same text.
func provenanceLine(p record.Provenance) string {
	if !p.Recorded {
		return i18n.T("app.provenance.none")
	}
	line := i18n.T("app.provenance.ran")
	if c := p.Info.Commit; c != "" {
		if len(c) > 7 {
			c = c[:7]
		}
		if p.Info.Dirty {
			c += "+dirty"
		}
		line = i18n.T("app.provenance.on", c)
	}
	var tools, images []string
	for _, u := range p.Tools {
		switch u.Source {
		case "pinned":
			images = append(images, u.Tool+": "+shortImage(u.Version))
		case "actrc":
			images = append(images, "actrc")
		default:
			t := u.Tool
			if u.Version != "" {
				t += " " + u.Version
			}
			tools = append(tools, t+" ("+u.Source+")")
		}
	}
	if len(tools) > 0 {
		line += i18n.T("app.provenance.with", strings.Join(tools, ", "))
	}
	if len(images) > 0 {
		line += i18n.T("app.provenance.images", strings.Join(images, ", "))
	}
	return line
}

// shortImage cuts an image digest to its first 12 hex digits.
func shortImage(image string) string {
	name, digest, ok := strings.Cut(image, "@sha256:")
	if !ok || len(digest) <= digestShown {
		return image
	}
	return name + "@sha256:" + digest[:digestShown] + "…"
}
