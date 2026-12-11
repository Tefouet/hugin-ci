package act

import "strings"

// Platform maps a runner label to the image act runs its jobs in.
type Platform struct{ Label, Image string }

// Platforms returns the images hugin-ci gives act for a Docker run: the
// pinned defaults, or nil and fromActrc when an actrc keeps the user's own
// choice.
func Platforms(root, home, configDir, xdg string, exists func(string) bool) (ps []Platform, fromActrc bool) {
	for _, path := range actrcPaths(root, home, configDir, xdg) {
		if exists(path) {
			return nil, true
		}
	}
	for _, p := range defaultPlatforms {
		label, image, _ := strings.Cut(p, "=")
		ps = append(ps, Platform{label, image})
	}
	return ps, false
}
