Regenerates `internal/toolget/pins.json` from `pins.yaml`: it downloads every asset, checks it against the publisher's checksum and records the extracted binary's SHA-256.
Run from the repository root: `go run ./tools/pins`
Needs network access to github.com; the file is written only when every asset checks out.
