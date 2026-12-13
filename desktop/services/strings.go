package services

import (
	"maps"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Strings are the app's messages, with the storage ones it shares with the
// CLI.
func Strings() map[string]string {
	m := i18n.Messages("app.")
	maps.Copy(m, i18n.Messages("storage."))
	return m
}
