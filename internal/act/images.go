package act

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// ImagePin is a runner image pinned by digest; tools/pins -images writes
// them to images.json.
type ImagePin struct {
	Label  string `json:"label"`
	Image  string `json:"image"`
	Tag    string `json:"tag"`
	Digest string `json:"digest"`
}

//go:embed images.json
var imagesJSON []byte

// ImagePins returns the pinned runner images: ubuntu-latest first, then the
// versions from the newest.
func ImagePins() []ImagePin {
	var pins []ImagePin
	if err := json.Unmarshal(imagesJSON, &pins); err != nil {
		panic("act: images.json: " + err.Error()) // embedded at build time; a test reads it
	}
	order := func(label string) string {
		if strings.HasSuffix(label, "-latest") {
			return "\xff"
		}
		return label
	}
	for i := 1; i < len(pins); i++ { // insertion sort, newest first
		for j := i; j > 0 && order(pins[j].Label) > order(pins[j-1].Label); j-- {
			pins[j], pins[j-1] = pins[j-1], pins[j]
		}
	}
	return pins
}
