package storage

import (
	"math"
	"strconv"
	"strings"
)

var units = map[string][]string{
	"en": {"B", "KB", "MB", "GB", "TB"},
	"fr": {"o", "Ko", "Mo", "Go", "To"},
}

// FormatBytes writes a byte count for people: one decimal at most, in the
// language's units and decimal mark, halves rounded up. The app's storage-model.ts matches it.
func FormatBytes(n int64, lang string) string {
	names, ok := units[lang]
	if !ok {
		names = units["en"]
	}
	value, unit := float64(n), 0
	for value >= 1024 && unit < len(names)-1 {
		value /= 1024
		unit++
	}
	text := strconv.FormatFloat(value, 'f', 0, 64)
	if unit > 0 {
		text = strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(math.Round(value*10)/10, 'f', 1, 64), "0"), ".")
	}
	if lang == "fr" {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text + " " + names[unit]
}
