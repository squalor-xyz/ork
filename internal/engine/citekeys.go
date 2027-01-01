// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// ErrCodeName is what a SkipCodeNames, SkipConfigKeys or SkipUnknownAreas
// check returns for a cited name adj does not find that codeName finds in
// the project's code (S993, S1294), that slicer config knows as a config key
// (S1518, adj 1495), or whose first part no recorded adj key shares (S1852).
var ErrCodeName = errors.New("a code name, not an adj key")

// codeIdentifier is the shape of a Go or Python identifier.
var codeIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// codeName reports whether key is a code name under root: either the last
// dot-separated part is a symbol that ork api sym finds, such as touch in
// watch.touch (S993), or key is a JavaScript member access a .js file holds,
// such as state.from (S1294, adj 1333). An empty root returns false.
func codeName(root, key string) bool {
	if root == "" {
		return false
	}
	last := key[strings.LastIndex(key, ".")+1:]
	if codeIdentifier.MatchString(last) {
		if _, _, code := codemap.SymValue(root, last, nil); code == 0 {
			return true
		}
	}
	return codemap.JSMemberAccess(root, key)
}

// SkipCodeNames wraps an adj key check so that a cited name adj does not find
// and that is a code name under root (codeName) returns ErrCodeName. A found
// record or an error from check is passed through untouched, and the code is
// read only for a name adj did not find (S993, S1294).
func SkipCodeNames(root string, check func(string) (string, *adjcli.Record, error)) func(string) (string, *adjcli.Record, error) {
	return func(key string) (string, *adjcli.Record, error) {
		state, record, err := check(key)
		if err == nil && record == nil && codeName(root, key) {
			return "", nil, ErrCodeName
		}
		return state, record, err
	}
}

// SkipConfigKeys wraps an adj key check so that a cited name adj does not
// find and that slicer config knows as a config key, such as id.prefix,
// returns ErrCodeName. A found record or an error from check is passed
// through untouched, and slicer config is read only for a name adj did not
// find; a failed slicer config call leaves the key listed (S1518, adj 1495).
func SkipConfigKeys(ctx context.Context, sc slicercli.Client, root string, check func(string) (string, *adjcli.Record, error)) func(string) (string, *adjcli.Record, error) {
	return func(key string) (string, *adjcli.Record, error) {
		state, record, err := check(key)
		if err == nil && record == nil {
			if _, cerr := sc.ConfigValue(ctx, root, key); cerr == nil {
				return "", nil, ErrCodeName
			}
		}
		return state, record, err
	}
}

// SkipUnknownAreas wraps an adj key check so that a cited name adj does not
// find returns ErrCodeName when no recorded adj key shares its first
// dot-separated part, such as json.dumps. A found record or an error from
// check is passed through untouched, and adj list is read once per wrapper,
// on the first name adj did not find, whatever the records' statuses; a
// failed adj list call or no keyed record leaves the check's answer listed
// (S1852, adj 1590).
func SkipUnknownAreas(ctx context.Context, ac adjcli.Client, root string, check func(string) (string, *adjcli.Record, error)) func(string) (string, *adjcli.Record, error) {
	var areas map[string]bool
	loaded := false
	return func(key string) (string, *adjcli.Record, error) {
		state, record, err := check(key)
		if err == nil && record == nil {
			if !loaded {
				loaded = true
				if records, lerr := ac.List(ctx, root, ""); lerr == nil {
					areas = make(map[string]bool)
					for _, rec := range records {
						if rec.Key != "" {
							areas[strings.SplitN(rec.Key, ".", 2)[0]] = true
						}
					}
				}
			}
			if len(areas) > 0 && !areas[strings.SplitN(key, ".", 2)[0]] {
				return "", nil, ErrCodeName
			}
		}
		return state, record, err
	}
}

// decisionIDs returns the record numbers cited after "adj" or "decision" in
// text, in text order, duplicates kept. A number followed by a hyphen and a
// digit is a date such as 2026-11-17, not a record (S838, adj 861). Each kept
// number is followed through a list of further numbers joined by commas,
// "and" or "or", such as "adj 926, 946, 947" (decisionListNext; S1550,
// *proposed*).
func decisionIDs(text string) []string {
	var out []string
	for _, m := range decisionNumber.FindAllStringSubmatchIndex(text, -1) {
		end := m[1]
		if end+1 < len(text) && text[end] == '-' && text[end+1] >= '0' && text[end+1] <= '9' {
			continue
		}
		out = append(out, text[m[2]:m[3]])
		for {
			num, next, ok := decisionListNext(text, end)
			if !ok {
				break
			}
			out = append(out, num)
			end = next
		}
	}
	return out
}

// decisionListNext reads one list continuation of record numbers at text[end:]:
// optional spaces, then a comma (optionally followed by spaces and "and " or
// "or ") or a spaced "and" or "or", then spaces, an optional "#" and a run of
// digits. It returns the number and the index after it. The digits are not a
// record when a hyphen and a digit follow (a date), a letter follows, a dot
// and a digit follow, or spaces and a word other than "and" or "or" follow
// (S1550, *proposed*).
func decisionListNext(text string, end int) (num string, next int, ok bool) {
	skipSpaces := func(i int) int {
		for i < len(text) && text[i] == ' ' {
			i++
		}
		return i
	}
	// conjunction returns the index after an "and " or "or " at i, or i.
	conjunction := func(i int) int {
		for _, w := range []string{"and", "or"} {
			if i+len(w) < len(text) && strings.EqualFold(text[i:i+len(w)], w) && text[i+len(w)] == ' ' {
				return i + len(w)
			}
		}
		return i
	}
	isDigit := func(i int) bool { return i < len(text) && text[i] >= '0' && text[i] <= '9' }
	isLetter := func(i int) bool {
		return i < len(text) && (text[i] >= 'a' && text[i] <= 'z' || text[i] >= 'A' && text[i] <= 'Z')
	}
	i := skipSpaces(end)
	if i < len(text) && text[i] == ',' {
		i = conjunction(skipSpaces(i + 1))
	} else if j := conjunction(i); j != i {
		i = j
	} else {
		return "", 0, false
	}
	i = skipSpaces(i)
	if i < len(text) && text[i] == '#' {
		i++
	}
	start := i
	for isDigit(i) {
		i++
	}
	if i == start {
		return "", 0, false
	}
	switch {
	case i+1 < len(text) && text[i] == '-' && isDigit(i+1):
		return "", 0, false
	case isLetter(i):
		return "", 0, false
	case i+1 < len(text) && text[i] == '.' && isDigit(i+1):
		return "", 0, false
	}
	if w := skipSpaces(i); w > i && isLetter(w) {
		e := w
		for isLetter(e) {
			e++
		}
		if word := strings.ToLower(text[w:e]); word != "and" && word != "or" {
			return "", 0, false
		}
	}
	return text[start:i], i, true
}

// outsideCodeSpans returns text with every byte inside a code span replaced by
// a space. It keeps each newline and every byte outside spans (S1061, adj 989).
// A code span is a run of N backticks up to the next run of exactly N backticks
// on the same line, both runs included. A backtick run with no closing run of
// the same length on its line is plain text. A line that starts (after spaces)
// with three or more backticks opens a fenced block that runs through the next
// such line; an unclosed fence runs to the end of text. These details are
// proposed; adj 989 does not fix them.
func outsideCodeSpans(text string) string {
	out := []byte(text)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	fenceLine := func(line string) bool {
		return strings.HasPrefix(strings.TrimLeft(line, " "), "```")
	}
	inFence := false
	for start := 0; start < len(text); {
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		line := text[start:end]
		switch {
		case inFence:
			blank(start, end)
			if fenceLine(line) {
				inFence = false
			}
		case fenceLine(line):
			blank(start, end)
			inFence = true
		default:
			blankInlineSpans(line, func(from, to int) { blank(start+from, start+to) })
		}
		start = end + 1
	}
	return string(out)
}

// blankInlineSpans calls blank with the range of each code span on one line.
func blankInlineSpans(line string, blank func(from, to int)) {
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		n := 0
		for i+n < len(line) && line[i+n] == '`' {
			n++
		}
		closed := false
		for j := i + n; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			m := 0
			for j+m < len(line) && line[j+m] == '`' {
				m++
			}
			if m == n {
				blank(i, j+m)
				i = j + m
				closed = true
				break
			}
			j += m
		}
		if !closed {
			i += n
		}
	}
}

// keyFileExtensions are the last parts that make a dotted name a file name,
// not an adj key. json is not one: cli.json is a real key (adj 861). js and css
// join the list by adj 1011 (S1297).
var keyFileExtensions = map[string]bool{
	"go": true, "md": true, "txt": true, "sh": true, "py": true, "html": true,
	"yml": true, "yaml": true, "toml": true, "mod": true, "sum": true, "jsonl": true,
	"js": true, "css": true,
}

// adjKeyCandidate reports whether a cited dotted name may be an adj key. A
// name whose first part is one letter (a Go call such as e.stop) or whose last
// part is a file extension (z.go, spec-draft.md) is not (S838, adj 861).
func adjKeyCandidate(key string) bool {
	parts := strings.Split(key, ".")
	return len(parts[0]) != 1 && !keyFileExtensions[parts[len(parts)-1]]
}

// wireMethods holds every daemon wire method name, copied from the Method*
// constants in internal/daemon. TestWireMethodsMatchDaemonConstants keeps it
// in step with them.
var wireMethods = map[string]bool{
	"adj.answer":           true,
	"adj.ask":              true,
	"auto.pass":            true,
	"auto.set":             true,
	"auto.status":          true,
	"daemon.drain":         true,
	"daemon.info":          true,
	"daemon.stop":          true,
	"feedback.accept":      true,
	"feedback.consolidate": true,
	"feedback.drop":        true,
	"feedback.file":        true,
	"feedback.inbox":       true,
	"feedback.merge":       true,
	"handoff.note":         true,
	"handoff.save":         true,
	"item.move":            true,
	"item.new":             true,
	"item.note":            true,
	"item.park":            true,
	"item.show":            true,
	"item.unpark":          true,
	"matrix.apply":         true,
	"matrix.copy":          true,
	"matrix.edit":          true,
	"matrix.resync":        true,
	"matrix.set-pin":       true,
	"project.refile":       true,
	"project.setup":        true,
	"project.wake":         true,
	"projects.add":         true,
	"projects.list":        true,
	"projects.rm":          true,
	"projects.set":         true,
	"projects.show":        true,
	"refresh":              true,
	"relay.answer":         true,
	"roles.matrix":         true,
	"run.answer":           true,
	"run.approve":          true,
	"run.check":            true,
	"run.cleanup":          true,
	"run.dismiss":          true,
	"run.end-ledger":       true,
	"run.file":             true,
	"run.fix":              true,
	"run.landcheck":        true,
	"run.plan":             true,
	"run.render":           true,
	"run.report":           true,
	"run.retry":            true,
	"run.show":             true,
	"run.start":            true,
	"run.stop":             true,
	"settings.get":         true,
	"settings.set":         true,
	"snapshot":             true,
	"snapshot.changed":     true,
	"spec.answer":          true,
	"spec.check":           true,
	"spec.draft":           true,
	"spec.draft-apply":     true,
	"spec.permission":      true,
	"stats.friction":       true,
	"stats.score":          true,
	"stats.trial":          true,
	"stats.usage":          true,
	"status":               true,
	"subscribe":            true,
	"tool.approve":         true,
	"tracking.commit":      true,
	"vendors.list":         true,
	"vendors.set":          true,
	"wave.approve":         true,
	"wave.define":          true,
	"wave.list":            true,
	"wave.overlap":         true,
	"wave.rm":              true,
	"wave.start":           true,
	"wave.stop":            true,
	"wave.suggest":         true,
}

// IsWireMethod reports whether name is a daemon wire method name. A cited
// wire name that adj does not find is not listed as a missing key (adj 861).
func IsWireMethod(name string) bool { return wireMethods[name] }

// WireMethodCount is the number of wire method names, for the daemon test
// that keeps the list in step with its constants.
func WireMethodCount() int { return len(wireMethods) }
