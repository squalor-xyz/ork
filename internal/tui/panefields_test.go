// SPDX-License-Identifier: GPL-3.0-or-later

package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// paneFieldWriters maps each runPane field to the functions allowed to write it.
//
// A writer is a function that assigns the field, changes it with ++ or --, or
// sets it in a keyed runPane literal. Adding a writer to one mode can change
// what another mode reads as its starting value, so a new writer is a reviewed
// choice: check every reader of the field, then list the writer here (S515, adj
// 717). A field with no writer still needs its key, with an empty list.
var paneFieldWriters = map[string][]string{
	// The run question's opt-out. openPane starts it on and ctrl+a flips it
	// (S355). No other mode writes it: finding mode uses findingAdj, so a
	// finding's Owner key never changes what the run question files.
	"adj": {"Model.openPane", "Model.paneKey"},
	// Answer tracking. callAction starts an answer, Update settles it when the
	// call returns and refreshAnswerStatus follows the run's state after it,
	// so the three write the group together.
	"answerDone":       {"Model.Update", "Model.callAction"},
	"answerKey":        {"Model.callAction"},
	"answerNotice":     {"Model.Update", "Model.callAction"},
	"answerPermission": {"Model.callAction"},
	"answerState":      {"Model.callAction", "Model.refreshAnswerStatus"},
	"answerStatus":     {"Model.Update", "Model.callAction", "Model.refreshAnswerStatus"},
	"answerWait":       {"Model.callAction"},
	"answered":         {"Model.Update", "Model.callAction", "Model.refreshAnswerStatus"},
	// Render answers by card round and name; only the render fetch writes them.
	"fetched": {"Model.fetchRender", "Model.renderArrived"},
	// The one-based finding being answered: paneKey sets it on the Owner key
	// and clears it on esc, Update clears it when the answer is recorded.
	"finding": {"Model.Update", "Model.paneKey"},
	// The finding answer's decision key flag, kept apart from adj so finding
	// mode leaves ctrl+a's setting alone (S355).
	"findingAdj": {"Model.paneKey"},
	// The fix note field of the approval card: the card opens it, and a send,
	// a result or leaving the card closes it.
	"fixing":   {"Model.Update", "Model.callAction", "Model.paneKey", "Model.startFix"},
	"freeText": {"Model.paneKey"},
	// The text field is shared by the fix note, the free-text answer and the
	// finding answer, so every mode that opens or closes one resets it.
	"input": {"Model.Update", "Model.callAction", "Model.paneKey", "Model.startFix"},
	// The land check; the sequence number keeps an old reply from replacing a
	// new one.
	"landCheck": {"Model.fetchLandCheck", "Model.landCheckArrived"},
	"landSeq":   {"Model.fetchLandCheck"},
	"ledger":    {"Model.openPane"},
	// The switch notice, written when the pane follows a newer run and cleared
	// by the first key.
	"notice":   {"Model.followNewestRun", "Model.paneKey"},
	"noticeAt": {"Model.followNewestRun"},
	// The typed check number of a card with ten or more checks. The card, the
	// report view and the draw all drop it so a number never outlives its card.
	"number": {"Model.cardKey", "Model.dropNumber", "Model.markDigit", "Model.paneLinesAs", "Model.reportKey"},
	// The scroll offset is shared by the body, the render view and the report
	// view; every view that opens resets it to the top.
	"offset":  {"Model.nextRender", "Model.paneKey", "Model.paneLinesAs", "Model.reportKey"},
	"project": {"Model.openPane"},
	// The render view, opened by nextRender and left by the card, paneKey and
	// settleRender.
	"render":      {"Model.nextRender", "Model.paneKey", "Model.settleRender"},
	"renderRound": {"Model.nextRender"},
	// The report view and its cache.
	"reportLayout": {"Model.fetchReport", "Model.reportLines"},
	"reportName":   {"Model.paneKey", "Model.reportKey", "Model.settleReport"},
	"reports":      {"Model.fetchReport", "Model.reportArrived"},
	"room":         {"Model.paneLinesAs"},
	"run":          {"Model.openPane"},
}

// paneWriteSite is one function that writes one runPane field.
type paneWriteSite struct {
	Func  string // Recv.Func, or Func for a plain function
	Field string
	Pos   string // file:line of the first write, for the message
}

// paneStructFields returns the field names of the runPane struct declared in f,
// or nil when f does not declare it.
func paneStructFields(f *ast.File) []string {
	var fields []string
	ast.Inspect(f, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != "runPane" {
			return true
		}
		if st, ok := ts.Type.(*ast.StructType); ok {
			for _, fl := range st.Fields.List {
				for _, name := range fl.Names {
					fields = append(fields, name.Name)
				}
			}
		}
		return false
	})
	return fields
}

// paneBase reports whether x is a runPane value: m.pane, or a name the
// function bound to it. Name alone is not enough, because the roadmap and
// decision panes share names such as offset and room.
func paneBase(x ast.Expr, aliases map[string]bool) bool {
	switch x := x.(type) {
	case *ast.ParenExpr:
		return paneBase(x.X, aliases)
	case *ast.Ident:
		return aliases[x.Name]
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		return ok && id.Name == "m" && x.Sel.Name == "pane"
	}
	return false
}

// paneTarget returns the runPane field a write target reaches, or "". It looks
// through index expressions and nested selectors, so m.pane.fetched[k] = v and
// m.pane.input.x = v both write a field.
func paneTarget(e ast.Expr, aliases map[string]bool, fields map[string]bool) string {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			if paneBase(x.X, aliases) {
				if fields[x.Sel.Name] {
					return x.Sel.Name
				}
				return ""
			}
			e = x.X
		default:
			return ""
		}
	}
}

// funcName is Recv.Func for a method and Func for a plain function.
func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.Ident:
			return x.Name + "." + fd.Name.Name
		default:
			return fd.Name.Name
		}
	}
}

// paneFieldWriteSites returns one site per function and runPane field that the
// function writes: an assignment, a ++ or --, or a keyed runPane literal. A
// write through a function literal belongs to the enclosing declaration.
func paneFieldWriteSites(fset *token.FileSet, f *ast.File, fields []string) []paneWriteSite {
	known := map[string]bool{}
	for _, name := range fields {
		known[name] = true
	}
	var sites []paneWriteSite
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		fn := funcName(fd)
		seen := map[string]bool{}
		add := func(field string, pos token.Pos) {
			if field == "" || seen[field] {
				return
			}
			seen[field] = true
			sites = append(sites, paneWriteSite{Func: fn, Field: field, Pos: fset.Position(pos).String()})
		}
		aliases := paneAliases(fd)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE {
					break
				}
				for _, l := range n.Lhs {
					add(paneTarget(l, aliases, known), l.Pos())
				}
			case *ast.IncDecStmt:
				add(paneTarget(n.X, aliases, known), n.X.Pos())
			case *ast.CompositeLit:
				if id, ok := n.Type.(*ast.Ident); ok && id.Name == "runPane" {
					for _, el := range n.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							if k, ok := kv.Key.(*ast.Ident); ok && known[k.Name] {
								add(k.Name, k.Pos())
							}
						}
					}
				}
			}
			return true
		})
	}
	return sites
}

// paneAliases returns the names that hold the runPane in fd: a name bound from
// m.pane, and a receiver or parameter of type runPane or *runPane.
func paneAliases(fd *ast.FuncDecl) map[string]bool {
	aliases := map[string]bool{}
	isPane := func(t ast.Expr) bool {
		if s, ok := t.(*ast.StarExpr); ok {
			t = s.X
		}
		id, ok := t.(*ast.Ident)
		return ok && id.Name == "runPane"
	}
	lists := []*ast.FieldList{fd.Recv, fd.Type.Params}
	for _, l := range lists {
		if l == nil {
			continue
		}
		for _, fl := range l.List {
			if isPane(fl.Type) {
				for _, name := range fl.Names {
					aliases[name.Name] = true
				}
			}
		}
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, r := range as.Rhs {
			if !paneBase(r, nil) {
				continue
			}
			if id, ok := as.Lhs[i].(*ast.Ident); ok {
				aliases[id.Name] = true
			}
		}
		return true
	})
	return aliases
}

// checkPaneFieldWriters returns one message per writer that is not listed and
// one per listed writer that no longer writes the field.
func checkPaneFieldWriters(sites []paneWriteSite, allowed map[string][]string) []string {
	var msgs []string
	live := map[string]bool{}
	for _, s := range sites {
		live[s.Field+" "+s.Func] = true
		listed := false
		for _, fn := range allowed[s.Field] {
			if fn == s.Func {
				listed = true
			}
		}
		if !listed {
			msgs = append(msgs, "runPane field "+s.Field+" is written by "+s.Func+" ("+s.Pos+
				"), which paneFieldWriters does not list; check that no other mode reads the field as its starting value, then list it")
		}
	}
	for field, fns := range allowed {
		for _, fn := range fns {
			if !live[field+" "+fn] {
				msgs = append(msgs, "paneFieldWriters lists "+fn+" as a writer of runPane field "+field+
					", but it no longer writes it; remove the entry")
			}
		}
	}
	slices.Sort(msgs)
	return msgs
}

// uncoveredPaneFields returns one message per runPane field that paneFieldWriters
// does not list, and one per listed name that is not a runPane field.
func uncoveredPaneFields(fields []string, listed map[string][]string) []string {
	var msgs []string
	have := map[string]bool{}
	for _, name := range fields {
		have[name] = true
		if _, ok := listed[name]; !ok {
			msgs = append(msgs, "runPane field "+name+" is not in paneFieldWriters; add it, with an empty list if nothing writes it")
		}
	}
	for name := range listed {
		if !have[name] {
			msgs = append(msgs, "paneFieldWriters lists "+name+", which is not a runPane field")
		}
	}
	slices.Sort(msgs)
	return msgs
}

// realPaneFiles parses the non-test Go files of the package.
func realPaneFiles(t *testing.T) (*token.FileSet, []*ast.File) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return fset, files
}

func realPaneFields(t *testing.T, files []*ast.File) []string {
	t.Helper()
	for _, f := range files {
		if fields := paneStructFields(f); len(fields) > 0 {
			return fields
		}
	}
	t.Fatal("no runPane struct found in the non-test Go files")
	return nil
}

func TestPaneFieldWritersAreListed(t *testing.T) {
	fset, files := realPaneFiles(t)
	fields := realPaneFields(t, files)
	var sites []paneWriteSite
	for _, f := range files {
		sites = append(sites, paneFieldWriteSites(fset, f, fields)...)
	}
	if len(sites) == 0 {
		t.Fatal("found no runPane field writers; the parser is broken")
	}
	for _, msg := range checkPaneFieldWriters(sites, paneFieldWriters) {
		t.Error(msg)
	}
}

const paneSnippetHead = `package tui

type runPane struct {
	adj    bool
	offset int
}
`

func parseSnippet(t *testing.T, src string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "snippet.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return fset, f
}

func TestPaneFieldWriterCheckFlagsAnUnlistedWriter(t *testing.T) {
	fset, f := parseSnippet(t, paneSnippetHead+`
func (m *Model) openPane() { m.pane = &runPane{adj: true} }
func (m *Model) keyOne()   { m.pane.adj = !m.pane.adj }
func (m *Model) keyTwo()   { m.pane.adj = false }
func (m *Model) scroll()   { p := m.pane; p.offset++ }
func (m *Model) other()    { pane := m.itemPane; pane.offset = 0; pane.adj = true }
func (m *Model) read() bool { return m.pane.adj }
`)
	sites := paneFieldWriteSites(fset, f, paneStructFields(f))
	allowed := map[string][]string{
		"adj":    {"Model.openPane", "Model.keyOne"},
		"offset": {"Model.scroll"},
	}
	got := checkPaneFieldWriters(sites, allowed)
	if len(got) != 1 {
		t.Fatalf("want exactly one message, got %d: %q", len(got), got)
	}
	for _, want := range []string{"adj", "Model.keyTwo"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("message %q does not name %q", got[0], want)
		}
	}
}

func TestPaneFieldWriterCheckFlagsAStaleListEntry(t *testing.T) {
	fset, f := parseSnippet(t, paneSnippetHead+`
func (m *Model) keyOne() { m.pane.adj = true }
`)
	sites := paneFieldWriteSites(fset, f, paneStructFields(f))
	allowed := map[string][]string{"adj": {"Model.keyOne", "Model.gone"}}
	got := checkPaneFieldWriters(sites, allowed)
	if len(got) != 1 {
		t.Fatalf("want exactly one message, got %d: %q", len(got), got)
	}
	for _, want := range []string{"adj", "Model.gone"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("message %q does not name %q", got[0], want)
		}
	}
	if strings.Contains(got[0], "Model.keyOne") {
		t.Errorf("message %q names a live writer", got[0])
	}
}

func TestPaneFieldWritersListCoversEveryField(t *testing.T) {
	_, files := realPaneFiles(t)
	fields := realPaneFields(t, files)
	if len(fields) < 20 {
		t.Fatalf("read only %d runPane fields; the struct parser is broken", len(fields))
	}
	for _, msg := range uncoveredPaneFields(fields, paneFieldWriters) {
		t.Error(msg)
	}
	// A new field must be listed, even with an empty writer list.
	got := uncoveredPaneFields([]string{"adj", "fresh"}, map[string][]string{"adj": nil})
	if len(got) != 1 || !strings.Contains(got[0], "fresh") {
		t.Errorf("want one message naming fresh, got %q", got)
	}
	// A listed name that is not a field is stale.
	got = uncoveredPaneFields([]string{"adj"}, map[string][]string{"adj": nil, "ghost": nil})
	if len(got) != 1 || !strings.Contains(got[0], "ghost") {
		t.Errorf("want one message naming ghost, got %q", got)
	}
}
