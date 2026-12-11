package main

import "image/color"

var (
	green = color.NRGBA{0x14, 0x80, 0x5e, 255}
	mint  = color.NRGBA{0x6f, 0xd0, 0xa6, 255}
	raven = color.NRGBA{0x0c, 0x1d, 0x15, 255}
	ink   = color.NRGBA{0x17, 0x20, 0x1d, 255}
	black = color.NRGBA{0, 0, 0, 255}
	white = color.NRGBA{255, 255, 255, 255}
)

// The raven, facing right, on a 256 grid. The throat is one smooth curve
// into the lower mandible: notched hackles there read as an open mouth.
const birdD = `M 238 76 Q 214 52 178 46 C 166 40 148 40 140 52 Q 132 62 130 74 L 80 128 L 26 178 L 20 192 L 34 192 L 88 162
C 114 176 152 176 172 154 Q 191 134 194 114 Q 196 103 201 97 L 237 78 Z`
const eyeD = `M 160 60 H 172 V 72 H 160 Z`
const legsD = `M 124 166 H 133 V 204 H 124 Z M 146 160 H 155 V 204 H 146 Z`
const barD = `M 20 202 H 78 V 216 H 20 Z M 98 202 H 158 V 216 H 98 Z M 178 202 H 236 V 216 H 178 Z`
