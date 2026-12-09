// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"testing"
)

func TestAnchorQuoteStaysInItsClause(t *testing.T) {
	const tick = "`"
	const anchor = tick + "docs/a.md:1" + tick
	const gate = tick + "The gate uses the reviewer's lineup." + tick
	root := t.TempDir()
	writeAnchorFixture(t, root)
	cases := []struct {
		name, body string
		want       []string
	}{
		{"semicolon", "1. In " + anchor + " the usage line; replace " + gate + " with " + tick + "x" + tick + ".", nil},
		{"sentence", "1. In " + anchor + " the usage line. Then replace " + gate + " with " + tick + "x" + tick + ".", nil},
		{"named semicolon", "1. In " + anchor + " the usage line; after the S813 paragraph add text.", nil},
		{"named sentence", "1. In " + anchor + " the usage line. Then change the S813 paragraph.", nil},
		{"double quoted period", "1. In " + anchor + ", replace \"A. B\" with \"x\".",
			[]string{"- " + anchor + " does not hold `A. B`; it is not in the file."}},
		{"backticked punctuation", "1. In " + anchor + ", replace " + tick + "a. b; c" + tick + " with " + tick + "x" + tick + ".",
			[]string{"- " + anchor + " does not hold `a. b; c`; it is not in the file."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anchorQuoteFindings(root, tc.body, ""); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

// TestAnchorQuoteClausePunctuationGuards prevents cutting inside quoted text.
// ork:passes-on-base
func TestAnchorQuoteClausePunctuationGuards(t *testing.T) {
	const tick = "`"
	const anchor = tick + "docs/a.md:1" + tick
	const gate = tick + "The gate uses the reviewer's lineup." + tick
	root := t.TempDir()
	writeAnchorFixture(t, root)
	cases := []struct {
		name, body string
		want       []string
	}{
		{"double quoted semicolon", "1. In " + anchor + ", replace \"a; b\" with \"x\".",
			[]string{"- " + anchor + " does not hold `a; b`; it is not in the file."}},
		{"backtick inside double quotes", "1. In " + anchor + ", replace \"a`b; c. d\" with \"x\".",
			[]string{"- " + anchor + " does not hold `a`b; c. d`; it is not in the file."}},
		{"double quote inside backticks", "1. In " + anchor + ", replace " + tick + "a\"b; c. d" + tick + " with \"x\".",
			[]string{"- " + anchor + " does not hold `a\"b; c. d`; it is not in the file."}},
		{"period without space", "1. In " + anchor + " e.g, replace " + gate + " with \"x\".",
			[]string{"- " + anchor + " does not hold " + gate + "; it is at line 5."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anchorQuoteFindings(root, tc.body, ""); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}

func TestAnchorQuoteExtendTheLine(t *testing.T) {
	const tick = "`"
	const anchor = tick + "docs/a.md:1-3" + tick
	const gate = "The gate uses the reviewer's lineup."
	root := t.TempDir()
	writeAnchorFixture(t, root)
	cases := []struct{ name, body string }{
		{"extend the line", "4. " + anchor + ": extend the line \"" + gate + "\" so it reads \"x\"."},
		{"extend", "4. " + anchor + ": extend \"" + gate + "\" so it reads \"x\"."},
		{"change the sentence", "4. " + anchor + ": change the sentence " + tick + gate + tick + " to " + tick + "x" + tick + "."},
		{"extend the paragraph", "4. " + anchor + ": extend the paragraph \"" + gate + "\" so it reads \"x\"."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := []string{"- " + anchor + " does not hold " + tick + gate + tick + "; it is at line 5."}
			if got := anchorQuoteFindings(root, tc.body, ""); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q; want %q", got, want)
			}
		})
	}
}
