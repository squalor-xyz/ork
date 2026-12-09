// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/runrec"
)

// runrecSourcePath holds the run record types, and stateDocPath documents
// their JSON fields one by one (S912).
const (
	runrecSourcePath = "internal/runrec/record.go"
	stateDocPath     = "docs/state.md"
)

// runrecJSONFields maps each JSON name of a struct field in Go source src to
// the name of its struct type. A field with no json tag, or tagged "-", is
// left out. It reports false when src does not parse.
func runrecJSONFields(src []byte) (map[string]string, bool) {
	file, err := parser.ParseFile(token.NewFileSet(), "record.go", src, 0)
	if err != nil {
		return nil, false
	}
	fields := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok {
			return true
		}
		st, ok := spec.Type.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range st.Fields.List {
			if field.Tag == nil {
				continue
			}
			tag, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				continue
			}
			name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			fields[name] = spec.Name.Name
		}
		return true
	})
	return fields, true
}

// undocumentedRunrecFields returns, sorted, each JSON name in work and not in
// base that stateDoc does not hold as a whole word, as "NAME (TYPE)". It
// returns nil when none is missing.
func undocumentedRunrecFields(work, base map[string]string, stateDoc string) []string {
	var missing []string
	for name, typ := range work {
		if _, ok := base[name]; ok {
			continue
		}
		word := regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(name) + `([^A-Za-z0-9_]|$)`)
		if !word.MatchString(stateDoc) {
			missing = append(missing, name+" ("+typ+")")
		}
	}
	slices.Sort(missing)
	return missing
}

// stateDocsSection names, for the reviewer, each JSON field this branch adds
// to a struct in internal/runrec/record.go that docs/state.md in the worktree
// does not name (S912). The section is advisory: a failed read or parse omits
// it and never pauses the run. It returns nil when no new field is missing.
func (e *Engine) stateDocsSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	if change.Err != nil || change.MergeBase == "" || !slices.Contains(change.Paths, runrecSourcePath) {
		return nil
	}
	work, err := os.ReadFile(filepath.Join(rec.Worktree, filepath.FromSlash(runrecSourcePath)))
	if err != nil {
		return nil
	}
	base, err := e.gitRead(ctx, rec.Worktree, "show", change.MergeBase+":"+runrecSourcePath)
	if err != nil {
		return nil
	}
	doc, err := os.ReadFile(filepath.Join(rec.Worktree, filepath.FromSlash(stateDocPath)))
	if err != nil {
		return nil
	}
	have, ok := runrecJSONFields(work)
	if !ok {
		return nil
	}
	before, ok := runrecJSONFields([]byte(base))
	if !ok {
		return nil
	}
	missing := undocumentedRunrecFields(have, before, string(doc))
	if len(missing) == 0 {
		return nil
	}
	var body strings.Builder
	body.WriteString("This branch adds these JSON fields to the run record types in internal/runrec/record.go, and docs/state.md does not name them:\n\n")
	for _, m := range missing {
		name, typ, _ := strings.Cut(m, " ")
		body.WriteString("- `" + name + "` " + typ + "\n")
	}
	body.WriteString("\ndocs/state.md documents run.json field by field. A missing field is a [fix] unless the slice says why it is left out. " +
		"This check is advisory and does not block the run.")
	return &BriefSection{Title: "Run record fields missing from docs/state.md", Body: body.String()}
}
