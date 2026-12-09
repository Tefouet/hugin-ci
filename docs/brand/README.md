# hugin-ci brand

![Logo board](board.png)

## The idea

Huginn is one of Odin's two ravens: the one for thought, which flies over the
world and comes back to report what it saw. The mark is a raven perched on a
pipeline of three steps, watching your CI. The square eye is a single pixel.

## Files

| File | Use |
|---|---|
| `hugin-ci-logo.svg` | Logo with the name, on light backgrounds |
| `hugin-ci-logo-dark.svg` | Logo with the name, on dark backgrounds |
| `hugin-ci-logo-black.svg`, `-white.svg` | One colour: print, engraving, photos |
| `hugin-ci-symbol.svg`, `-dark.svg` | The raven on its pipeline, from 32 px |
| `hugin-ci-symbol-black.svg`, `-white.svg` | The same, one colour |
| `hugin-ci-small.svg`, `-black.svg` | The raven alone, below 32 px: sidebar, menu bar, favicon |
| `hugin-ci-appicon.svg` | Source of the app icon (macOS grid: 824 px body on 1024) |

## Colours

| Name | HEX | RGB | Use |
|---|---|---|---|
| Green | `#14805e` | 20 128 94 | Symbol on light backgrounds, app icon tile |
| Mint | `#6fd0a6` | 111 208 166 | Symbol on dark backgrounds |
| Raven | `#0c1d15` | 12 29 21 | The raven on the green tile |
| Ink | `#17201d` | 23 32 29 | The name on light backgrounds |
| Paper | `#e9eeea` | 233 238 234 | The name on dark backgrounds |

These are the app's own accent and text colours, so the logo and the
interface stay one system.

## Type

The name is set in Go Mono Bold (BSD licence, part of `golang.org/x/image`),
converted to outlines: no font is needed to display the logo.

## Rules

- **Clear space:** keep at least one eye-width × 2 (about the height of a pipeline
  segment) free around the logo.
- **Minimum size:** the symbol from 32 px; below that, use the raven alone
  (`hugin-ci-small`). The logo with the name from 120 px wide.
- **Backgrounds:** green or black on light; mint or white on dark. On photos,
  one colour.
- **Don't:** stretch, rotate or outline it; recolour the eye; add shadows or
  gradients; separate the raven from its pipeline in the full symbol; set the
  name in another font.

## Regenerating

Every file is drawn by `tools/logokit` from the paths in `design.go`:

```sh
cd tools/logokit && go run . /tmp/hugin-logo
cp /tmp/hugin-logo/*.svg /tmp/hugin-logo/board.png ../../docs/brand/
cp /tmp/hugin-logo/appicon.png ../../desktop/build/
cp /tmp/hugin-logo/tray/*.png ../../desktop/build/tray/
cd ../../desktop && wails3 generate icons -input build/appicon.png \
  -macfilename build/darwin/icons.icns -windowsfilename build/windows/icon.ico
```

The sidebar mark is `hugin-ci-small-black.svg` inlined as a CSS mask
(`--raven` in `desktop/frontend/src/style.css`); update it there too.

The macOS app uses `icons.icns` only: there is no `Assets.car`, because
building one needs Xcode's `actool`.

Trademark clearance has not been checked.
