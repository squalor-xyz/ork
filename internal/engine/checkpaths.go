// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// missingCheckPath is a path that a slice Check row names and the worktree lacks
// (S1428, adj 1421).
type missingCheckPath struct {
	path    string // the path as the row writes it, without a /... suffix
	command string // the command of the first row that names it
}

// goPathSubcommands are the go subcommands whose ./ and ../ words are paths (S1428).
var goPathSubcommands = []string{"test", "vet", "build", "run"}

// checkPathValueFlags are the go flags whose value is the next word, not a path
// (S1428). A gofmt row's value flag is -r, as checkPathValueFlag gives.
var checkPathValueFlags = map[string]bool{
	"-run": true, "-bench": true, "-skip": true, "-o": true, "-coverprofile": true,
	"-cpuprofile": true, "-memprofile": true, "-blockprofile": true, "-mutexprofile": true,
	"-trace": true, "-outputdir": true, "-renders": true, "-overlay": true, "-modfile": true,
	"-tags": true, "-ldflags": true, "-gcflags": true, "-exec": true, "-coverpkg": true,
	"-vettool": true, "-count": true, "-timeout": true, "-pkgdir": true, "-p": true,
}

// missingCheckPaths returns the ./ and ../ package and file arguments of the go
// test, go vet, go build, go run and gofmt -l rows of raw that expect exit 0 and
// that the worktree lacks, each once, in row order (S1428, adj 1421). A row reads
// its relative paths from dir, or from the -C folder of a go row. It returns nil
// when worktree has no go.mod file.
func missingCheckPaths(raw, worktree, dir string) []missingCheckPath {
	if !isGoWorktree(worktree) {
		return nil
	}
	var out []missingCheckPath
	seen := make(map[string]bool)
	for _, row := range pathRows(raw, worktree, dir) {
		if row.nonzero || row.exit != 0 {
			continue
		}
		folder, words, ok := checkPathWords(row.argv)
		if !ok {
			continue
		}
		base := dir
		if folder != "" {
			base = folderPath(dir, folder)
		}
		for _, word := range words {
			target, folderTest := strings.CutSuffix(word, "/...")
			if !folderTest && strings.Contains(word, "...") {
				continue
			}
			full := folderPath(base, target)
			if seen[full] || !pathUnder(worktree, full) {
				continue
			}
			if _, err := os.Stat(full); !errors.Is(err, fs.ErrNotExist) {
				continue
			}
			seen[full] = true
			out = append(out, missingCheckPath{path: target, command: row.command})
		}
	}
	return out
}

// pathRows are the rows the missing-path check reads (S1428). They are the rows of
// sliceChecks, except that an && chain with a row ork refuses gives one row for
// each part, so the parts that name paths are still read. A line that expects a
// nonzero exit or another exit number gives no rows. None of these rows is run.
func pathRows(raw, worktree, dir string) []sliceCheck {
	var rows []sliceCheck
	for i, command := range sliceCheckCommands(raw) {
		command.command = substituteWorktreeDir(command.command, worktree)
		if command.nonzero || command.exit != 0 {
			continue
		}
		entry := checkRows(command, worktree, dir, i+1)
		parts := splitAndChain(command.command)
		if len(parts) > 1 && slices.ContainsFunc(entry, func(row sliceCheck) bool { return row.notRun != "" }) {
			entry = nil
			for _, part := range parts {
				entry = append(entry, plainCheckRow(sliceCheckCommand{command: part, empty: command.empty}, worktree, dir))
			}
		}
		// A row that ork refuses for shell syntax has no argv. The words before its
		// first redirection, group or separator are still read (S1428).
		for j := range entry {
			if entry[j].notRun != "" && len(entry[j].argv) == 0 {
				cut := plainCheckRow(sliceCheckCommand{command: cutAtShellSyntax(entry[j].command), empty: entry[j].empty}, worktree, dir)
				cut.sliceCheckCommand = entry[j].sliceCheckCommand
				entry[j] = cut
			}
		}
		rows = append(rows, entry...)
	}
	return rows
}

// cutAtShellSyntax is command up to its first unquoted `<`, `>`, `;`, `(`, `)` or
// backtick: a redirection target or a group is not an argument of the command
// (S1428).
func cutAtShellSyntax(command string) string {
	var quote byte
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'':
			i++
		case c == quote:
			quote = 0
		case quote != 0:
		case c == '\'' || c == '"':
			quote = c
		case strings.IndexByte("<>;()`", c) >= 0:
			return command[:i]
		}
	}
	return command
}

// checkPathWords gives the -C folder of a go row ("" when it has none) and the
// words after the subcommand that name paths: the ./ and ../ words up to -args.
// For go run only the package word, or the run of .go files, is read. ok is false
// for a row that is not a gofmt row or a go test, vet, build or run row.
func checkPathWords(argv []string) (folder string, words []string, ok bool) {
	if len(argv) == 0 {
		return "", nil, false
	}
	var sub string
	var rest []string
	switch argv[0] {
	case "gofmt":
		sub, rest = "gofmt", argv[1:]
	case "go":
		rest = argv[1:]
		if f, n, ok := goFolderFlag(rest); ok {
			folder, rest = f, rest[n:]
		}
		if len(rest) == 0 || !slices.Contains(goPathSubcommands, rest[0]) {
			return "", nil, false
		}
		sub, rest = rest[0], rest[1:]
		// go takes -C only as the first flag after the subcommand too (S1428).
		if f, n, ok := goFolderFlag(rest); ok {
			folder, rest = f, rest[n:]
		}
	default:
		return "", nil, false
	}
	for i := 0; i < len(rest); i++ {
		word := rest[i]
		switch {
		case word == "-args":
			return folder, words, true
		case strings.HasPrefix(word, "-"):
			if checkPathValueFlag(sub, word) {
				i++
			}
		case sub == "run":
			end := i + 1
			if strings.HasSuffix(word, ".go") {
				for end < len(rest) && strings.HasSuffix(rest[end], ".go") {
					end++
				}
			}
			for _, w := range rest[i:end] {
				if isRelativePath(w) {
					words = append(words, w)
				}
			}
			return folder, words, true
		case isRelativePath(word):
			words = append(words, word)
		}
	}
	return folder, words, true
}

// goFolderFlag reads a -C FOLDER or -C=FOLDER word that opens go arguments: the
// folder and the number of words it takes. ok is false when words do not open
// with one (S1428).
func goFolderFlag(words []string) (folder string, n int, ok bool) {
	if len(words) >= 2 && words[0] == "-C" {
		return words[1], 2, true
	}
	if len(words) >= 1 {
		if value, found := strings.CutPrefix(words[0], "-C="); found {
			return value, 1, true
		}
	}
	return "", 0, false
}

// checkPathValueFlag reports whether word, a flag of a row with subcommand sub,
// takes the next word as its value (S1428): -r for gofmt, the go list otherwise.
func checkPathValueFlag(sub, word string) bool {
	if sub == "gofmt" {
		return word == "-r"
	}
	return checkPathValueFlags[word]
}

// isRelativePath reports whether word starts with ./ or ../ (adj 1421).
func isRelativePath(word string) bool {
	return strings.HasPrefix(word, "./") || strings.HasPrefix(word, "../")
}
