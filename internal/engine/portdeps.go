// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// portDepsTitle titles the brief section that names the Python modules a port
// slice's sources import and the run did not stage (S1221).
const portDepsTitle = "Port modules not staged"

var (
	portDepsFrom   = regexp.MustCompile(`^from\s+(\.*)([A-Za-z_][\w.]*)?\s+import\s+(.+)$`)
	portDepsImport = regexp.MustCompile(`^import\s+(.+)$`)
	portDepsIdent  = regexp.MustCompile(`^[A-Za-z_]\w*$`)
)

// portDepsSource is a Python file whose imports are read: a cited original or a
// hand-staged copy. Folder is the name of its folder, "" for a copy directly in
// the refs dir. Dir is a cited original's folder; a copy has none, so its imports
// are not checked against files on disk.
type portDepsSource struct {
	label, path, folder, dir string
	cited                    bool
}

// portDepsLine is one module of the section: the sources that import it and the
// sources it imports.
type portDepsLine struct{ importedBy, imports []string }

// portDepsSection names the Python modules that the slice's Python sources link to
// and that the run neither cited nor staged (S1221, adj 1310, adj 1314). A source
// is a cited original (a .py file in granted outside projectRoot) or a hand-staged
// copy (a .py file in refFiles, except a top-level bundle copy). A cited original
// also gets its direct importers from its folder. A dependency is left out when a
// cited file or a staged file, bundle copies included, has its base name. It
// returns nil when nothing is missing and every read succeeds. The section is a
// warning only: it grants no read and stages nothing.
func portDepsSection(projectRoot, refsDir string, refFiles, granted, bundle []string) *BriefSection {
	present := map[string]bool{}
	for _, p := range slices.Concat(granted, refFiles) {
		present[filepath.Base(p)] = true
	}
	bundled := map[string]bool{}
	for _, p := range bundle {
		bundled[filepath.Base(p)] = true
	}

	var incomplete []string
	lines := map[string]*portDepsLine{}
	line := func(label string) *portDepsLine {
		if lines[label] == nil {
			lines[label] = &portDepsLine{}
		}
		return lines[label]
	}

	var sources []portDepsSource
	for _, g := range granted {
		if !strings.HasSuffix(g, ".py") || portDepsUnder(projectRoot, g) {
			continue
		}
		dir := filepath.Dir(g)
		folder := filepath.Base(dir)
		label := portDepsLabel(folder, filepath.Base(g))
		info, err := os.Stat(g)
		if err != nil {
			incomplete = append(incomplete, portDepsCheck(label))
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		sources = append(sources, portDepsSource{label: label, path: g, folder: folder, dir: dir, cited: true})
	}
	for _, f := range refFiles {
		if filepath.Ext(f) != ".py" {
			continue
		}
		folder := ""
		if dir := filepath.Dir(f); dir != "." {
			folder = filepath.Base(dir)
		} else if bundled[filepath.Base(f)] {
			continue
		}
		sources = append(sources, portDepsSource{label: portDepsLabel(folder, filepath.Base(f)), path: filepath.Join(refsDir, f), folder: folder})
	}

	for _, s := range sources {
		text, err := os.ReadFile(s.path)
		if err != nil {
			incomplete = append(incomplete, portDepsCheck(s.label))
			continue
		}
		for _, name := range portDepsImports(string(text), s.folder) {
			if s.cited && !portDepsIsFile(filepath.Join(s.dir, name+".py")) {
				continue
			}
			if present[name+".py"] {
				continue
			}
			dep := line(portDepsLabel(s.folder, name+".py"))
			dep.importedBy = addOnce(dep.importedBy, s.label)
		}
		if !s.cited {
			continue
		}
		entries, err := os.ReadDir(s.dir)
		if err != nil {
			incomplete = append(incomplete, portDepsCheck(s.folder+"/"))
			continue
		}
		module := strings.TrimSuffix(filepath.Base(s.path), ".py")
		for _, e := range entries {
			name := e.Name()
			if name == filepath.Base(s.path) || filepath.Ext(name) != ".py" || !e.Type().IsRegular() || present[name] {
				continue
			}
			text, err := os.ReadFile(filepath.Join(s.dir, name))
			if err != nil {
				incomplete = append(incomplete, portDepsCheck(portDepsLabel(s.folder, name)))
				continue
			}
			if slices.Contains(portDepsImports(string(text), s.folder), module) {
				imp := line(portDepsLabel(s.folder, name))
				imp.imports = addOnce(imp.imports, s.label)
			}
		}
	}

	if len(lines) == 0 && len(incomplete) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("These modules are linked to the slice's Python sources and were neither cited nor staged. The list grants no read. If you need one of them, say so in your report.\n\n")
	for i, label := range slices.Sorted(maps.Keys(lines)) {
		if i == maxRefFiles {
			fmt.Fprintf(&b, "- ... and %d more\n", len(lines)-maxRefFiles)
			break
		}
		l := lines[label]
		var parts []string
		if len(l.importedBy) > 0 {
			parts = append(parts, "imported by "+strings.Join(slices.Sorted(slices.Values(l.importedBy)), ", "))
		}
		if len(l.imports) > 0 {
			parts = append(parts, "imports "+strings.Join(slices.Sorted(slices.Values(l.imports)), ", "))
		}
		fmt.Fprintf(&b, "- %s: %s\n", label, strings.Join(parts, "; "))
	}
	for _, msg := range incomplete {
		b.WriteString(msg + "\n")
	}
	return &BriefSection{Title: portDepsTitle, Body: strings.TrimRight(b.String(), "\n")}
}

// portDepsLabel names a file by its folder, or by its file name alone when it has
// no folder (a copy directly in the refs dir).
func portDepsLabel(folder, file string) string {
	if folder == "" {
		return file
	}
	return folder + "/" + file
}

// portDepsCheck is the line for a source, folder or sibling that could not be read.
func portDepsCheck(what string) string {
	return "Check incomplete: " + what + " could not be read."
}

// portDepsUnder reports whether path is inside root.
func portDepsUnder(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// portDepsIsFile reports whether path is a regular file, following a link.
func portDepsIsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// addOnce appends v to list unless the list holds it.
func addOnce(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// portDepsImports returns the sibling modules that src imports from its folder,
// in order and once each. folder is "" for a copy directly in the refs dir.
func portDepsImports(src, folder string) []string {
	var out []string
	for _, stmt := range portDepsStatements(portDepsCode(src)) {
		for _, name := range portDepsSiblings(stmt, folder) {
			out = addOnce(out, name)
		}
	}
	return out
}

// portDepsCode returns src with string literals and comments blanked out, so an
// import written in a docstring or a comment is not read. A literal is read by
// portedPyLiteral.
func portDepsCode(src string) string {
	var b strings.Builder
	for p := 0; p < len(src); {
		if lit, ok := portedPyLiteral(src, p); ok {
			b.WriteByte(' ')
			p = lit.end
			continue
		}
		if src[p] == '#' {
			for p < len(src) && src[p] != '\n' {
				p++
			}
			continue
		}
		b.WriteByte(src[p])
		p++
	}
	return b.String()
}

// portDepsStatements splits code into logical lines. A line break or ; ends a
// statement outside brackets; a line break inside brackets, or after a backslash,
// joins the lines.
func portDepsStatements(code string) []string {
	var out []string
	var cur strings.Builder
	depth := 0
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == '\\' && i+1 < len(code) && code[i+1] == '\n':
			cur.WriteByte(' ')
			i++
		case c == '(':
			depth++
			cur.WriteByte(c)
		case c == ')':
			depth = max(depth-1, 0)
			cur.WriteByte(c)
		case (c == '\n' || c == ';') && depth == 0:
			flush()
		case c == '\n':
			cur.WriteByte(' ')
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return out
}

// portDepsSiblings returns the sibling modules one import statement names. A
// module is a sibling when it is written with one leading dot, or starts with the
// folder's name. A subpackage, a parent-relative import and a dunder name are not
// siblings.
func portDepsSiblings(stmt, folder string) []string {
	if m := portDepsFrom.FindStringSubmatch(stmt); m != nil {
		dots, module, names := m[1], m[2], m[3]
		switch {
		case dots == ".":
			if module == "" {
				return portDepsNames(names)
			}
			return portDepsModule(module)
		case dots != "" || folder == "":
			return nil
		case module == folder:
			return portDepsNames(names)
		case strings.HasPrefix(module, folder+"."):
			return portDepsModule(strings.TrimPrefix(module, folder+"."))
		}
		return nil
	}
	if m := portDepsImport.FindStringSubmatch(stmt); m != nil && folder != "" {
		var out []string
		for _, name := range portDepsList(m[1]) {
			if mod, ok := strings.CutPrefix(name, folder+"."); ok {
				out = append(out, portDepsModule(mod)...)
			}
		}
		return out
	}
	return nil
}

// portDepsModule returns name as a list of one module when it is a sibling module
// name, and none otherwise.
func portDepsModule(name string) []string {
	if portDepsKeep(name) {
		return []string{name}
	}
	return nil
}

// portDepsNames returns the names of a from-import that are sibling modules.
func portDepsNames(list string) []string {
	var out []string
	for _, name := range portDepsList(list) {
		out = append(out, portDepsModule(name)...)
	}
	return out
}

// portDepsKeep reports whether name is a plain identifier that is not a dunder.
func portDepsKeep(name string) bool {
	return portDepsIdent.MatchString(name) && !(strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__"))
}

// portDepsList splits an import's name list on commas and returns each name
// without its alias, parentheses or spaces.
func portDepsList(list string) []string {
	list = strings.NewReplacer("(", " ", ")", " ").Replace(list)
	var out []string
	for _, part := range strings.Split(list, ",") {
		if f := strings.Fields(part); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}
