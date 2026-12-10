// Package i18n provides the English/French message catalogs used for every
// user-facing string.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
)

//go:embed locales/*.json
var catalogFS embed.FS

var (
	mu       sync.RWMutex
	lang     = "en"
	messages = map[string]string{}
)

// EnvVar names the variable that chooses the language of hugin-ci alone; the
// desktop app sets it so the CLI it runs speaks the window's language.
const EnvVar = "HUGIN_CI_LANG"

// Init selects the language and loads its catalog. Detection order:
// override, HUGIN_CI_LANG, LC_ALL, LC_MESSAGES, LANG, then the OS preference.
// Any value starting with "fr" selects French, everything else English.
func Init(override string) {
	l := normalize(detect(override))
	cat := load(l)
	mu.Lock()
	lang, messages = l, cat
	mu.Unlock()
}

// Lang returns the active language, "en" or "fr".
func Lang() string {
	mu.RLock()
	defer mu.RUnlock()
	return lang
}

// T returns the message for key formatted with args (fmt.Sprintf).
// An unknown key returns the key itself.
func T(key string, args ...any) string {
	mu.RLock()
	msg, ok := messages[key]
	mu.RUnlock()
	if !ok {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}

// Messages returns a copy of the active translations with the given key prefix.
func Messages(prefix string) map[string]string {
	mu.RLock()
	defer mu.RUnlock()
	selected := make(map[string]string)
	for key, message := range messages {
		if strings.HasPrefix(key, prefix) {
			selected[key] = message
		}
	}
	return selected
}

func detect(override string) string {
	if override != "" {
		return override
	}
	for _, name := range []string{EnvVar, "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return osLanguage()
}

func normalize(v string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(v)), "fr") {
		return "fr"
	}
	return "en"
}

func load(l string) map[string]string {
	cat := map[string]string{}
	data, err := catalogFS.ReadFile("locales/" + l + ".json")
	if err != nil {
		return cat
	}
	_ = json.Unmarshal(data, &cat)
	return cat
}

// Variants returns the message for key in every embedded locale, sorted by
// language code. Locales that lack the key are skipped.
func Variants(key string) []string {
	entries, err := catalogFS.ReadDir("locales")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries { // ReadDir returns entries sorted by file name
		code := strings.TrimSuffix(e.Name(), ".json")
		if msg, ok := load(code)[key]; ok {
			out = append(out, msg)
		}
	}
	return out
}
