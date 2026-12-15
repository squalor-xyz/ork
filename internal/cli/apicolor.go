// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// apiColorMax is the most HEX values `ork api color` takes (S1228).
const apiColorMax = 16

// apiColorItem is one color in `ork api color --json`. Contrast is set only
// with --against.
type apiColorItem struct {
	Hex      string   `json:"hex"`
	Hue      float64  `json:"hue"`
	Gray     bool     `json:"gray"`
	Contrast *float64 `json:"contrast,omitempty"`
}

// apiColorDoc is the JSON of `ork api color`.
type apiColorDoc struct {
	Colors  []apiColorItem `json:"colors"`
	Against string         `json:"against,omitempty"`
}

// parseHexColor reads #RGB or #RRGGBB, with or without the leading #, in any
// hex case, and returns the 0-255 channels. Anything else is false (S1228).
func parseHexColor(s string) ([3]float64, bool) {
	h := strings.TrimPrefix(s, "#")
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6:
	default:
		return [3]float64{}, false
	}
	var c [3]float64
	for i := range c {
		v, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return [3]float64{}, false
		}
		c[i] = float64(v)
	}
	return c, true
}

// relLuminance is the WCAG 2.x relative luminance of a color (S1228).
func relLuminance(c [3]float64) float64 {
	var lin [3]float64
	for i, v := range c {
		s := v / 255
		if s <= 0.04045 {
			lin[i] = s / 12.92
		} else {
			lin[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// contrastRatio is the WCAG 2.x contrast ratio of two colors, from 1 to 21
// (S1228).
func contrastRatio(a, b [3]float64) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// hslHue is the HSL hue of a color in degrees, in [0, 360). gray is true when
// the channels are equal, and the hue is then 0 (S1228).
func hslHue(c [3]float64) (hue float64, gray bool) {
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	if mx == mn {
		return 0, true
	}
	d := mx - mn
	switch mx {
	case r:
		hue = math.Mod((g-b)/d, 6) * 60
	case g:
		hue = ((b-r)/d + 2) * 60
	default:
		hue = ((r-g)/d + 4) * 60
	}
	if hue < 0 {
		hue += 360
	}
	return hue, false
}

// hexString writes the channels as #rrggbb.
func hexString(c [3]float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(c[0]), int(c[1]), int(c[2]))
}

// apiColor is `ork api color HEX... [--against HEX] [--json]` (S1228). It
// prints each color's HSL hue and, with --against, its WCAG contrast ratio
// against that color. The HEX values are checked by api. It reads no files and
// needs no daemon.
func (a *App) apiColor(o *output, hexes []string, against string) int {
	var doc apiColorDoc
	var againstRGB [3]float64
	if against != "" {
		againstRGB, _ = parseHexColor(against)
		doc.Against = hexString(againstRGB)
	}
	for _, s := range hexes {
		c, _ := parseHexColor(s)
		hue, gray := hslHue(c)
		item := apiColorItem{Hex: hexString(c), Hue: hue, Gray: gray}
		if against != "" {
			r := contrastRatio(c, againstRGB)
			item.Contrast = &r
		}
		doc.Colors = append(doc.Colors, item)
	}
	if o.json {
		return o.printJSON(doc)
	}
	for _, item := range doc.Colors {
		line := item.Hex + " hue "
		if item.Gray {
			line += "none (gray)"
		} else {
			line += fmt.Sprintf("%.1f", item.Hue)
		}
		if item.Contrast != nil {
			line += fmt.Sprintf(" contrast %.2f:1 against %s", *item.Contrast, doc.Against)
		}
		fmt.Fprintln(o.stdout, line)
	}
	return ExitOK
}
