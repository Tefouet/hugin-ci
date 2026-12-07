//go:build darwin

package i18n

import (
	"os/exec"
	"strings"
)

// osLanguage returns the first entry of the macOS AppleLanguages preference,
// whose output looks like: ("fr-CA", "en-CA") spread over several lines.
func osLanguage() string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	return firstAppleLanguage(string(out))
}

func firstAppleLanguage(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.Trim(strings.TrimSpace(line), "(),")
		line = strings.Trim(strings.TrimSpace(line), `"`)
		if line != "" {
			return line
		}
	}
	return ""
}
