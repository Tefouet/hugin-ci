package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/Tefouet/hugin-ci/internal/act"
)

const (
	imagesSource = "tools/pins/images.yaml"
	imagesOutput = "internal/act/images.json"
)

// Docker Hub endpoints; tests point them at a local server. %s: the image,
// then the tag.
var (
	tokenURL    = "https://auth.docker.io/token?service=registry.docker.io&scope=repository:%s:pull"
	manifestURL = "https://registry-1.docker.io/v2/%s/manifests/%s"
)

// imageSource is one runner image of images.yaml.
type imageSource struct {
	Label string `yaml:"label"`
	Image string `yaml:"image"`
	Tag   string `yaml:"tag"`
}

var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// manifestAccept asks for the multi-platform index, whose digest is the one
// docker pulls by on every platform.
const manifestAccept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// resolveDigest returns the digest Docker Hub serves for image:tag.
func resolveDigest(ctx context.Context, c *http.Client, image, tag string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(tokenURL, image), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	var tok struct {
		Token string `json:"token"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tok)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || err != nil || tok.Token == "" {
		return "", fmt.Errorf("%s: token: %s", image, resp.Status)
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodHead, fmt.Sprintf(manifestURL, image, tag), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	req.Header.Set("Accept", manifestAccept)
	resp, err = c.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s:%s: manifest: %s", image, tag, resp.Status)
	}
	digest := resp.Header.Get("Docker-Content-Digest")
	if !digestRe.MatchString(digest) {
		return "", fmt.Errorf("%s:%s: no valid Docker-Content-Digest (%q)", image, tag, digest)
	}
	return digest, nil
}

// buildImages resolves every image; one failure aborts with no pins.
func buildImages(ctx context.Context, c *http.Client, src []imageSource) ([]act.ImagePin, error) {
	var pins []act.ImagePin
	for _, s := range src {
		d, err := resolveDigest(ctx, c, s.Image, s.Tag)
		if err != nil {
			return nil, err
		}
		pins = append(pins, act.ImagePin{Label: s.Label, Image: s.Image, Tag: s.Tag, Digest: d})
	}
	return pins, nil
}

// writeImages writes pins to path sorted by label, 2-space indented.
func writeImages(path string, pins []act.ImagePin) error {
	if len(pins) == 0 {
		return errors.New("no image: " + path + " not written")
	}
	pins = append([]act.ImagePin(nil), pins...)
	sort.Slice(pins, func(i, j int) bool { return pins[i].Label < pins[j].Label })
	out, err := json.MarshalIndent(pins, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// runImages resolves src and writes out; nothing is written on any error.
func runImages(ctx context.Context, c *http.Client, src []imageSource, out string) error {
	pins, err := buildImages(ctx, c, src)
	if err != nil {
		return err
	}
	return writeImages(out, pins)
}

// readImages reads images.yaml.
func readImages() ([]imageSource, error) {
	data, err := os.ReadFile(imagesSource)
	if err != nil {
		return nil, err
	}
	var src []imageSource
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&src); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", imagesSource, err)
	}
	return src, nil
}
