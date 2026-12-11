Regenerates `internal/toolget/pins.json` from `pins.yaml`: it downloads every asset, checks it against the publisher's checksum and records the extracted binary's SHA-256.
Run from the repository root: `go run ./tools/pins`
Needs network access to github.com; the file is written only when every asset checks out.

`go run ./tools/pins -images` regenerates `internal/act/images.json` from `images.yaml`: it asks Docker Hub for the digest of each runner image tag (the multi-platform index) and records it, so `hugin-ci act` runs jobs in exactly that image. Needs network access to auth.docker.io and registry-1.docker.io; nothing is written unless every tag resolves to a valid `sha256:` digest. Run it when a pinned image should move to a newer build.
