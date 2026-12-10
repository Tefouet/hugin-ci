package i18n

import (
	"encoding/json"
	"strings"
	"testing"
)

func keysOf(t *testing.T, name string) map[string]bool {
	t.Helper()
	data, err := catalogFS.ReadFile("locales/" + name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	keys := map[string]bool{}
	for k := range m {
		keys[k] = true
	}
	return keys
}

func TestCatalogsHaveSameKeys(t *testing.T) {
	en, fr := keysOf(t, "en.json"), keysOf(t, "fr.json")
	if len(en) == 0 {
		t.Fatal("en catalog is empty")
	}
	for k := range en {
		if !fr[k] {
			t.Errorf("key %q missing from fr.json", k)
		}
	}
	for k := range fr {
		if !en[k] {
			t.Errorf("key %q missing from en.json", k)
		}
	}
}

func TestDetectOrder(t *testing.T) {
	t.Run("LC_ALL wins", func(t *testing.T) {
		t.Setenv("LC_ALL", "fr_FR.UTF-8")
		t.Setenv("LC_MESSAGES", "en_US")
		t.Setenv("LANG", "en_US")
		Init("")
		if got := Lang(); got != "fr" {
			t.Fatalf("Lang() = %q, want fr", got)
		}
	})
	t.Run("empty LC_ALL falls through to LANG", func(t *testing.T) {
		t.Setenv("LC_ALL", "")
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", "en_US")
		Init("")
		if got := Lang(); got != "en" {
			t.Fatalf("Lang() = %q, want en", got)
		}
	})
	t.Run("LC_MESSAGES before LANG", func(t *testing.T) {
		t.Setenv("LC_ALL", "")
		t.Setenv("LC_MESSAGES", "fr_CA")
		t.Setenv("LANG", "en_US")
		Init("")
		if got := Lang(); got != "fr" {
			t.Fatalf("Lang() = %q, want fr", got)
		}
	})
	t.Run("HUGIN_CI_LANG beats the locale", func(t *testing.T) {
		t.Setenv(EnvVar, "fr")
		t.Setenv("LC_ALL", "en_US.UTF-8")
		Init("")
		if got := Lang(); got != "fr" {
			t.Fatalf("Lang() = %q, want fr", got)
		}
	})
	t.Run("override beats env", func(t *testing.T) {
		t.Setenv("LC_ALL", "")
		t.Setenv("LANG", "en_US")
		Init("fr")
		if got := Lang(); got != "fr" {
			t.Fatalf("Lang() = %q, want fr", got)
		}
	})
}

func TestTranslates(t *testing.T) {
	Init("fr")
	fr := T("version.short")
	Init("en")
	en := T("version.short")
	if fr == en || fr == "version.short" || en == "version.short" {
		t.Fatalf("expected distinct translations, got fr=%q en=%q", fr, en)
	}
}

func TestFormatArgs(t *testing.T) {
	Init("en")
	if got := T("no.such.%s", "x"); got != "no.such.%s" {
		t.Fatalf("unknown key = %q", got)
	}
}

func TestUnknownKeyReturnsKey(t *testing.T) {
	Init("en")
	if got := T("does.not.exist"); got != "does.not.exist" {
		t.Fatalf("T = %q, want the key", got)
	}
}

func TestFrenchNoCommittez(t *testing.T) {
	data, err := catalogFS.ReadFile("locales/fr.json")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range m {
		if strings.Contains(v, "ommittez") || strings.Contains(v, "ommitez") {
			t.Errorf("fr key %q says committez: %q", k, v)
		}
	}
}

func TestScanHTMLKeysPresent(t *testing.T) {
	for _, f := range []string{"en.json", "fr.json"} {
		keys := keysOf(t, f)
		for _, k := range []string{"scan.html.noscore", "scan.html.formula.title", "scan.html.hotspots.title"} {
			if !keys[k] {
				t.Errorf("%s: missing %q", f, k)
			}
		}
	}
}

func TestVariants(t *testing.T) {
	got := Variants("checks.status.failed")
	want := []string{"✗ failed (%s)", "✗ échec (%s)"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Variants = %q, want %q", got, want)
	}
	if got := Variants("no.such.key"); len(got) != 0 {
		t.Errorf("unknown key gave %q", got)
	}
}
