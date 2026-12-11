package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/act"
)

var goodDigest = "sha256:" + strings.Repeat("0123456789abcdef", 4)

// fakeRegistry answers the token and manifest requests of Docker Hub with
// digest, points the URLs at itself and returns a client that reaches it.
func fakeRegistry(t *testing.T, digest string) *http.Client {
	t.Helper()
	url, c := serveHandler(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") != "repository:catthehacker/ubuntu:pull" {
				http.Error(w, "scope", http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{"token":"t"}`))
		case r.Method == http.MethodHead && strings.HasPrefix(r.URL.Path, "/v2/catthehacker/ubuntu/manifests/"):
			accept := r.Header.Get("Accept")
			if r.Header.Get("Authorization") != "Bearer t" ||
				!strings.Contains(accept, "application/vnd.oci.image.index.v1+json") ||
				!strings.Contains(accept, "application/vnd.docker.distribution.manifest.list.v2+json") {
				http.Error(w, "denied", http.StatusUnauthorized)
				return
			}
			if digest != "" {
				w.Header().Set("Docker-Content-Digest", digest)
			}
		default:
			http.NotFound(w, r)
		}
	})
	oldToken, oldManifest := tokenURL, manifestURL
	t.Cleanup(func() { tokenURL, manifestURL = oldToken, oldManifest })
	tokenURL = url + "/token?service=registry.docker.io&scope=repository:%s:pull"
	manifestURL = url + "/v2/%s/manifests/%s"
	return c
}

var testImages = []imageSource{
	{Label: "ubuntu-latest", Image: "catthehacker/ubuntu", Tag: "act-latest"},
	{Label: "ubuntu-24.04", Image: "catthehacker/ubuntu", Tag: "act-24.04"},
}

func TestResolveDigest(t *testing.T) {
	c := fakeRegistry(t, goodDigest)
	got, err := resolveDigest(context.Background(), c, "catthehacker/ubuntu", "act-24.04")
	if err != nil || got != goodDigest {
		t.Fatalf("%q %v", got, err)
	}
	pins, err := buildImages(context.Background(), c, testImages)
	if err != nil || len(pins) != 2 || pins[1] != (act.ImagePin{Label: "ubuntu-24.04", Image: "catthehacker/ubuntu", Tag: "act-24.04", Digest: goodDigest}) {
		t.Fatalf("%+v %v", pins, err)
	}
}

func TestResolveDigestRejects(t *testing.T) {
	for name, digest := range map[string]string{"missing": "", "malformed": "sha256:XYZ", "short": "sha256:abc"} {
		t.Run(name, func(t *testing.T) {
			c := fakeRegistry(t, digest)
			out := filepath.Join(t.TempDir(), "images.json")
			if err := runImages(context.Background(), c, testImages, out); err == nil {
				t.Fatal("no error")
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("file written: %v", err)
			}
		})
	}
}

func TestImagesWrite(t *testing.T) {
	out := filepath.Join(t.TempDir(), "images.json")
	pins := []act.ImagePin{
		{Label: "ubuntu-latest", Image: "catthehacker/ubuntu", Tag: "act-latest", Digest: goodDigest},
		{Label: "ubuntu-22.04", Image: "catthehacker/ubuntu", Tag: "act-22.04", Digest: goodDigest},
	}
	if err := writeImages(out, pins); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	want := `[
  {
    "label": "ubuntu-22.04",
    "image": "catthehacker/ubuntu",
    "tag": "act-22.04",
    "digest": "` + goodDigest + `"
  },
  {
    "label": "ubuntu-latest",
    "image": "catthehacker/ubuntu",
    "tag": "act-latest",
    "digest": "` + goodDigest + `"
  }
]
`
	if string(data) != want {
		t.Fatalf("got\n%s", data)
	}
}
