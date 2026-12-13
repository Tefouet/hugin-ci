package services

import (
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func TestStringsAppAndStorageKeys(t *testing.T) {
	defer i18n.Init(i18n.Lang())
	for _, lang := range []string{"en", "fr"} {
		i18n.Init(lang)
		got := Strings()
		for _, key := range []string{"app.name", "app.nohistory", "app.log.gone", "storage.history"} {
			if got[key] == "" || got[key] != i18n.T(key) {
				t.Fatalf("%s: %s = %q", lang, key, got[key])
			}
		}
		for key := range got {
			if !strings.HasPrefix(key, "app.") && !strings.HasPrefix(key, "storage.") {
				t.Errorf("unexpected key %q", key)
			}
		}
		delete(got, "app.name")
		if Strings()["app.name"] == "" {
			t.Fatal("client modified active catalog")
		}
	}
}
