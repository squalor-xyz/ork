// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// TestAPIColorMath checks the WCAG contrast, the HSL hue and the hex parser
// behind `ork api color` (S1228, step 4).
func TestAPIColorMath(t *testing.T) {
	white, black := [3]float64{255, 255, 255}, [3]float64{0, 0, 0}
	near := func(got, want, tol float64) bool { return math.Abs(got-want) <= tol }
	if got := contrastRatio(black, white); !near(got, 21, 0.01) {
		t.Fatalf("contrast of black and white = %v, want 21", got)
	}
	if got := contrastRatio([3]float64{0x77, 0x77, 0x77}, white); !near(got, 4.48, 0.01) {
		t.Fatalf("contrast of #777777 on white = %v, want 4.48", got)
	}
	// Channels of 10 sit on the linear part of the WCAG curve, so the ratio of
	// #0a0a0a on white is 19.798 (S1228, step 2).
	if dark, _ := parseHexColor("#0a0a0a"); !near(contrastRatio(dark, white), 19.798, 0.001) {
		t.Fatalf("contrast of #0a0a0a on white = %v, want 19.798", contrastRatio(dark, white))
	}
	if got := contrastRatio(white, white); !near(got, 1, 0.0001) {
		t.Fatalf("contrast of a color with itself = %v, want 1", got)
	}
	for hex, want := range map[string]float64{"#ff0000": 0, "#00ff00": 120, "#0000ff": 240} {
		c, ok := parseHexColor(hex)
		if !ok {
			t.Fatalf("parseHexColor(%q) rejected", hex)
		}
		hue, gray := hslHue(c)
		if gray || !near(hue, want, 0.0001) {
			t.Fatalf("hslHue(%s) = %v gray %v, want %v", hex, hue, gray, want)
		}
	}
	// A red maximum with green below blue has a negative raw hue; it must wrap
	// into [0, 360) (S1228, step 2).
	wrapped, _ := parseHexColor("#ff0010")
	if hue, _ := hslHue(wrapped); !near(hue, 356.24, 0.01) {
		t.Fatalf("hslHue(#ff0010) = %v, want 356.24", hue)
	}
	gray, _ := parseHexColor("#808080")
	if _, isGray := hslHue(gray); !isGray {
		t.Fatal("hslHue(#808080) is not gray")
	}
	for _, s := range []string{"#fff", "FFFFFF"} {
		if _, ok := parseHexColor(s); !ok {
			t.Fatalf("parseHexColor(%q) rejected", s)
		}
	}
	for _, s := range []string{"#ffff", "#gggggg", ""} {
		if _, ok := parseHexColor(s); ok {
			t.Fatalf("parseHexColor(%q) accepted", s)
		}
	}
}

// TestAPIColorCommand runs `ork api color` through the run helper (S1228,
// step 4). The cases after the first two cover the usage errors of step 1.
func TestAPIColorCommand(t *testing.T) {
	code, stdout, stderr := run(t, apiFixture(t), "api", "color", "#ff0000", "--against", "#ffffff")
	if code != 0 || stderr != "" || stdout != "#ff0000 hue 0.0 contrast 4.00:1 against #ffffff\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = run(t, apiFixture(t), "api", "color", "#808080")
	if code != 0 || stderr != "" || stdout != "#808080 hue none (gray)\n" {
		t.Fatalf("gray text: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = run(t, apiFixture(t), "api", "color", "#FFF", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	colors, _ := doc["colors"].([]any)
	if len(colors) != 1 || colors[0].(map[string]any)["hex"] != "#ffffff" || colors[0].(map[string]any)["gray"] != true {
		t.Fatalf("colors = %v, want one gray #ffffff", colors)
	}
	if _, has := colors[0].(map[string]any)["contrast"]; has {
		t.Fatalf("color has a contrast key without --against: %v", colors[0])
	}
	if _, has := doc["against"]; has {
		t.Fatal("document has an against key without --against")
	}

	seventeen := []string{"api", "color"}
	for range 17 {
		seventeen = append(seventeen, "#fff")
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"api", "color"}, "api color needs a HEX"},
		{[]string{"api", "color", "zz"}, `bad HEX "zz"`},
		{[]string{"api", "color", "#ff0000", "--against", "zz"}, `bad HEX "zz"`},
		{seventeen, "api color takes at most 16 HEX"},
	} {
		code, stdout, stderr := run(t, apiFixture(t), tc.args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, tc.want) {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q, want exit 2 with %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}
