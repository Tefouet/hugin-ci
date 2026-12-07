//go:build darwin

package i18n

import "testing"

func TestFirstAppleLanguage(t *testing.T) {
	cases := map[string]string{
		"(\n    \"fr-CA\",\n    \"en-CA\"\n)\n": "fr-CA",
		"(\n    en,\n    fr\n)\n":               "en",
		"(\n)\n":                                "",
		"":                                      "",
	}
	for in, want := range cases {
		if got := firstAppleLanguage(in); got != want {
			t.Errorf("firstAppleLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}
