// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import "strings"

// decisionIDs returns the record numbers cited after "adj" or "decision" in
// text, in text order, duplicates kept. A number followed by a hyphen and a
// digit is a date such as 2026-11-17, not a record (S838, adj 861).
func decisionIDs(text string) []string {
	var out []string
	for _, m := range decisionNumber.FindAllStringSubmatchIndex(text, -1) {
		end := m[1]
		if end+1 < len(text) && text[end] == '-' && text[end+1] >= '0' && text[end+1] <= '9' {
			continue
		}
		out = append(out, text[m[2]:m[3]])
	}
	return out
}

// keyFileExtensions are the last parts that make a dotted name a file name,
// not an adj key. json is not one: cli.json is a real key (adj 861).
var keyFileExtensions = map[string]bool{
	"go": true, "md": true, "txt": true, "sh": true, "py": true, "html": true,
	"yml": true, "yaml": true, "toml": true, "mod": true, "sum": true, "jsonl": true,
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
	"adj.answer":       true,
	"adj.ask":          true,
	"daemon.info":      true,
	"daemon.stop":      true,
	"feedback.file":    true,
	"item.move":        true,
	"item.new":         true,
	"item.note":        true,
	"item.park":        true,
	"item.show":        true,
	"item.unpark":      true,
	"matrix.apply":     true,
	"matrix.copy":      true,
	"matrix.edit":      true,
	"project.setup":    true,
	"project.wake":     true,
	"projects.add":     true,
	"projects.list":    true,
	"projects.rm":      true,
	"projects.set":     true,
	"projects.show":    true,
	"refresh":          true,
	"relay.answer":     true,
	"roles.matrix":     true,
	"run.answer":       true,
	"run.approve":      true,
	"run.check":        true,
	"run.cleanup":      true,
	"run.dismiss":      true,
	"run.end-ledger":   true,
	"run.file":         true,
	"run.fix":          true,
	"run.landcheck":    true,
	"run.plan":         true,
	"run.render":       true,
	"run.report":       true,
	"run.retry":        true,
	"run.show":         true,
	"run.start":        true,
	"run.stop":         true,
	"settings.get":     true,
	"settings.set":     true,
	"snapshot":         true,
	"snapshot.changed": true,
	"spec.answer":      true,
	"spec.check":       true,
	"spec.draft":       true,
	"spec.draft-apply": true,
	"spec.permission":  true,
	"stats.friction":   true,
	"stats.score":      true,
	"stats.usage":      true,
	"status":           true,
	"subscribe":        true,
	"tool.approve":     true,
	"tracking.commit":  true,
	"vendors.list":     true,
	"vendors.set":      true,
	"wave.approve":     true,
	"wave.define":      true,
	"wave.list":        true,
	"wave.overlap":     true,
	"wave.rm":          true,
	"wave.start":       true,
	"wave.stop":        true,
	"wave.suggest":     true,
}

// IsWireMethod reports whether name is a daemon wire method name. A cited
// wire name that adj does not find is not listed as a missing key (adj 861).
func IsWireMethod(name string) bool { return wireMethods[name] }

// WireMethodCount is the number of wire method names, for the daemon test
// that keeps the list in step with its constants.
func WireMethodCount() int { return len(wireMethods) }
