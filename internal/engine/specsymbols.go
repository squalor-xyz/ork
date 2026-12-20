// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/token"
	"regexp"
	"strings"

	"github.com/squalor-xyz/ork/internal/codemap"
)

// specSymbolSpan is an inline backtick span that opens and closes on one line.
var specSymbolSpan = regexp.MustCompile("`([^`\n]*)`")

// specSymbolCall is an identifier directly followed by an opening parenthesis.
// A qualified call such as runrec.RoleTempRoot(x) yields its last part.
var specSymbolCall = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\(`)

// specSymbolNote is the Files resolution paragraph that names each call in the
// spec's Files, Failing tests and Implement sections whose name the worktree
// defines only with other letter case (S1248, adj 1327). It is "" when no call
// draws one.
func specSymbolNote(root, sliceJSON string) string {
	var names []string
	add := func(body string) {
		for _, span := range specSymbolSpan.FindAllStringSubmatch(body, -1) {
			for _, m := range specSymbolCall.FindAllStringSubmatch(span[1], -1) {
				if !token.IsKeyword(m[1]) {
					names = append(names, m[1])
				}
			}
		}
	}
	add(filesBodyFromSlice(sliceJSON))
	sections := sliceChecklistSections(sliceJSON)
	add(sections["Failing tests"])
	add(sections["Implement"])
	hits := codemap.CaseOnlyNames(root, names)
	if len(hits) == 0 {
		return ""
	}
	parts := make([]string, 0, len(hits))
	for _, h := range hits {
		parts = append(parts, fmt.Sprintf("the spec spells `%s`, and `%s` defines `%s`", h.Name, h.Path, h.Defined))
	}
	return "Spec symbol case: " + strings.Join(parts, "; ") + ". Use the defined spelling, unless a step of the slice adds the spec's spelling as a new name."
}
