// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// globFlagRisk is one dangerous flag of a binary, in its short and long forms,
// and what it does to a Bash glob grant that admits it.
type globFlagRisk struct {
	Flags  []string
	Effect string
}

// globFlagRisks lists, for each binary, the flags the `*` of a Bash glob grant
// admits and that widen the grant (S699, adj 744, roles.glob-grant-flag-list).
// The reviewer's brief lists the entry of each binary a branch grants with a
// glob, and the comment on the grant must name every flag listed here.
// ork has no widening flag, so it has no map entry.
var globFlagRisks = map[string][]globFlagRisk{
	"cp": {
		{Flags: []string{"-t", "--target-directory"}, Effect: "copies into the named directory, so it writes outside the grant's destination"},
		{Flags: []string{"-l", "--link"}, Effect: "hard-links instead of copying, so a later Edit or Write of the copy changes the worktree file"},
		{Flags: []string{"-s", "--symbolic-link"}, Effect: "makes a symbolic link instead of a copy, so a later Edit or Write of the copy changes the worktree file"},
	},
	"gofmt": {
		{Flags: []string{"-w"}, Effect: "formats the file in place"},
		{Flags: []string{"-cpuprofile"}, Effect: "writes a CPU profile to any path"},
	},
	"go": {
		{Flags: []string{"-toolexec"}, Effect: "runs the named program on each tool invocation"},
		{Flags: []string{"-exec"}, Effect: "runs the named program to execute the built binary"},
	},
	"diff": {
		{Flags: []string{"--from-file", "--to-file"}, Effect: "compares against a named file, so it reads outside the grant's paths"},
		{Flags: []string{"-X", "--exclude-from"}, Effect: "reads exclude patterns from a named file, so it reads outside the grant's paths"},
	},
}

// globHelpArgs derives a short-help command from the first Bash(...) span.
func globHelpArgs(text string) []string {
	_, inside, ok := strings.Cut(text, "Bash(")
	if !ok {
		return nil
	}
	inside, _, ok = strings.Cut(inside, ")")
	if !ok {
		return nil
	}
	var args []string
	for _, word := range strings.Fields(inside) {
		if strings.HasPrefix(word, "-") {
			continue
		}
		word, _, _ = strings.Cut(word, "*")
		if word == "" {
			continue
		}
		if strings.ContainsAny(word, `/\`) {
			return nil
		}
		args = append(args, word)
	}
	if len(args) == 0 {
		return nil
	}
	return append(args, "-h")
}

func trimHelpText(text string) string {
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	lines := strings.Split(text, "\n")
	if len(lines) > 150 {
		return strings.Join(lines[:150], "\n") + "\nHelp text cut after 150 lines."
	}
	return text
}

func (e *Engine) globHelpText(ctx context.Context, args []string) string {
	missing := "Help from `" + strings.Join(args, " ") + "` could not be read."
	bin := args[0]
	if bin == "git" {
		bin = e.d.gitBin()
	} else if _, err := exec.LookPath(bin); err != nil {
		return missing
	}
	env := os.Environ()
	env = append(env, "GIT_PAGER=cat", "PAGER=cat")
	res, err := clirun.Run(ctx, clirun.Call{Bin: bin, Args: args[1:], Env: env, Timeout: 30 * time.Second})
	var exit *clirun.ExitError
	if ctx.Err() != nil || (err != nil && !errors.As(err, &exit)) {
		return missing
	}
	text := string(res.Stdout)
	if len(res.Stderr) > 0 {
		if text != "" {
			text += "\n"
		}
		text += string(res.Stderr)
	}
	text = trimHelpText(text)
	if text == "" {
		return missing
	}
	return text
}

// globFlagsFor returns the dangerous flags of bin. A binary with no table entry
// gives none. Each call returns its own slice.
func globFlagsFor(bin string) []globFlagRisk {
	table := globFlagRisks[bin]
	out := make([]globFlagRisk, len(table))
	for i, risk := range table {
		out[i] = globFlagRisk{Flags: slices.Clone(risk.Flags), Effect: risk.Effect}
	}
	return out
}

// globLiteral is a string literal that starts with Bash( and a binary name, then
// a space or a star, in a Go source line.
type globLiteral struct {
	Bin  string
	Star bool   // a `*` follows on the line, so the grant admits options
	Text string // the line from the literal to the next one, trimmed
}

var bashLiteralStart = regexp.MustCompile(`"Bash\(([A-Za-z0-9._+-]+)[ *]`)

// bashGlobLiterals finds each Bash literal prefix in a Go source line (S699).
// Star reports a `*` between the literal and the next Bash literal or the end
// of the line, so a grant built from several string literals (the cp grant in
// perm.go is one) counts. The reader goes by text and does not parse Go, so a
// comment that quotes a Bash literal, with the opening double quote, is read as
// a grant too. That gives a false entry in an advisory section, and a comment
// that wants none writes the literal without the quote.
func bashGlobLiterals(line string) []globLiteral {
	starts := bashLiteralStart.FindAllStringSubmatchIndex(line, -1)
	var out []globLiteral
	for i, m := range starts {
		end := len(line)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		text := line[m[0]:end]
		out = append(out, globLiteral{Bin: line[m[2]:m[3]], Star: strings.Contains(text, "*"), Text: strings.TrimSpace(text)})
	}
	return out
}

// globGrantTexts returns the glob literals of Go source src, as a set of their
// text.
func globGrantTexts(src string) map[string]globLiteral {
	out := map[string]globLiteral{}
	for _, line := range strings.Split(src, "\n") {
		for _, lit := range bashGlobLiterals(line) {
			if lit.Star {
				out[lit.Text] = lit
			}
		}
	}
	return out
}

// bashGlobGrantsSection lists, for the implementer and reviewer, the dangerous flags of each
// binary that this branch grants with a new Bash glob in a non-test Go file, so
// that the check of the grant's residual-risk comment goes by a fixed list and
// not by recall (S699, adj 744). Like the other branch checks it is advisory: a
// failed read gives a `Check incomplete` line and never pauses the run. It
// returns nil when the branch adds no glob grant.
func (e *Engine) bashGlobGrantsSection(ctx context.Context, rec runrec.Record, change branchChangeResult) *BriefSection {
	const title = "Bash glob grants"
	const byHand = "Open each non-test Go file the branch changed, look for new `\"Bash(` literals with a `*`, and list the flags each `*` admits; this does not block the run."
	if change.Err != nil || change.MergeBase == "" {
		return &BriefSection{Title: title, Body: "Check incomplete: the branch diff against the base could not be read. " + byHand}
	}
	grants := map[string][]string{}   // binary -> files that add a glob grant
	literals := map[string][]string{} // binary -> new grant literals
	var unread []string
	for _, p := range change.Paths {
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			continue
		}
		if !filepath.IsLocal(p) || path.IsAbs(p) {
			unread = append(unread, p)
			continue
		}
		src, err := os.ReadFile(filepath.Join(rec.Worktree, filepath.FromSlash(p)))
		if errors.Is(err, fs.ErrNotExist) {
			continue // the branch deleted it
		}
		if err != nil {
			unread = append(unread, p)
			continue
		}
		have := globGrantTexts(string(src))
		if len(have) == 0 {
			continue
		}
		base, err := e.gitRead(ctx, rec.Worktree, "show", change.MergeBase+":"+p)
		switch {
		case err == nil:
		case notInBase(err):
			base = ""
		default:
			unread = append(unread, p)
			continue
		}
		before := globGrantTexts(base)
		for text, lit := range have {
			if _, old := before[text]; !old {
				literals[lit.Bin] = append(literals[lit.Bin], text)
				if !slices.Contains(grants[lit.Bin], p) {
					grants[lit.Bin] = append(grants[lit.Bin], p)
				}
			}
		}
	}
	if len(grants) == 0 && len(unread) == 0 {
		return nil
	}

	var body strings.Builder
	if len(grants) > 0 {
		body.WriteString("This branch adds a Bash glob grant. The `*` of a Bash glob admits any text between its fixed parts, so it admits options as well as arguments. For each binary below, check that the grant's residual-risk comment names every flag listed. Where ork has no flag table, list the flags the `*` admits yourself and compare them with that comment. The check goes by text, so it is advisory and never blocks the run.\n\n")
		bins := make([]string, 0, len(grants))
		for bin := range grants {
			bins = append(bins, bin)
		}
		slices.Sort(bins)
		for _, bin := range bins {
			fmt.Fprintf(&body, "- `%s` (new in %s):", bin, ucsQuote(grants[bin]))
			risks := globFlagsFor(bin)
			if len(risks) == 0 {
				fmt.Fprintf(&body, " no flag table for %s. List the flags its `*` admits and check that the residual-risk comment names each.\n", bin)
				commands := map[string][]string{}
				for _, literal := range literals[bin] {
					if args := globHelpArgs(literal); args != nil {
						commands[strings.Join(args, " ")] = args
					}
				}
				names := make([]string, 0, len(commands))
				for name := range commands {
					names = append(names, name)
				}
				slices.Sort(names)
				for _, name := range names {
					help := e.globHelpText(ctx, commands[name])
					fmt.Fprintf(&body, "  Help from `%s`:\n", name)
					for _, line := range strings.Split(help, "\n") {
						fmt.Fprintf(&body, "    %s\n", line)
					}
				}
				continue
			}
			body.WriteString(" flags the `*` admits:\n")
			for _, risk := range risks {
				quoted := make([]string, len(risk.Flags))
				for i, flag := range risk.Flags {
					quoted[i] = "`" + flag + "`"
				}
				fmt.Fprintf(&body, "  - %s: %s\n", strings.Join(quoted, " or "), risk.Effect)
			}
		}
	}
	if len(unread) > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		fmt.Fprintf(&body, "Check incomplete: ork could not read %s or its base version. %s\n", ucsQuote(unread), byHand)
	}
	return &BriefSection{Title: title, Body: strings.TrimRight(body.String(), "\n")}
}
