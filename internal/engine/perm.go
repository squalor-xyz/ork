// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// Permission is how a role may act: in the vendor's read-only mode, or with
// an allowlist of tools.
type Permission struct {
	ReadOnly bool
	Allow    []string
}

// SpecCheckHelpAllowlist grants help for the owner's project CLI prefix.
// Residual risk: * admits any arguments before a final --help. A CLI whose
// help does not stop before running the subcommand would run it. The owner
// sets this only for a CLI whose help exits first (argparse and Go flag do).
func SpecCheckHelpAllowlist(cmd string) []string {
	if cmd == "" {
		return nil
	}
	return []string{"Bash(" + cmd + " --help)", "Bash(" + cmd + " * --help)"}
}

// SpecCheckWorktreeList grants a spec check git worktree list only. The
// trailing `*` admits the list flags, none of which writes. PinGitC drops
// the `git -C` entry for a worktree it cannot pin.
func SpecCheckWorktreeList(worktree string) []string {
	return PinGitC([]string{
		"Bash(git worktree list*)", "Bash(git -C * worktree list*)",
	}, worktree)
}

// LocalReadOnlyAllowlist is the fixed tool list shared by read-only cloud
// Claude (adj 489) and local launchers (adj 307). The original name is kept
// for callers. It avoids plan mode's model-backed classifier. Each call
// returns its own slice. The git -C and go -C entries name the role's worktree, so no
// write command that ends in a subcommand name matches (S586, adj 577,
// launch.read-only-git-c-form); a worktree that cannot be pinned drops them
// (PinGitC). It includes go doc and slicer relay-roles show (S527, adj 634).
// It includes gofmt -d, which prints a diff and writes nothing; it comes from
// S760 tool feedback, so a reviewer can see what gofmt -l lists.
//
// Residual risk: the trailing `*` of `gofmt -d*` and of `gofmt -l*` admits a
// later `-w`, which formats the file in place (`gofmt -d -w /w/a.go`). The
// pattern cannot refuse it. It also admits `-cpuprofile FILE`, which writes a
// CPU profile to any path. The other gofmt flags (-e, -s, -l, -d, -r rule) only
// change output unless -w is also given. The entry takes no -C pin, because
// gofmt has no -C flag. `gofmt -w` on its own stays denied. The flags the `*`
// admits that widen the grant are the gofmt entry of globFlagRisks in
// globflags.go, and the reviewer brief lists them (S773, adj 744).
//
// It admits exactly `ork ai feedback` (S2003, adj 1260), which prints
// embedded text and writes nothing.
//
// It includes `slicer status` (S2008, adj 1264); its trailing `*` admits
// `-r`, which reads every project below the start directory.
//
// `Bash(ork api *)` admits only `--json`, `--match`, `-h`, `--help` and the
// positional arguments. None of those write a file, name a root or run a
// program (S811, adj 816). `files` runs one `slicer show ID --json --lean
// --root` on the working directory and reads only regular files inside it.
// It adds no flag and no allowlist entry (adj 816). `changed` runs read-only
// git in the working directory (worktree list, merge-base, diff, ls-files and
// show), adds no flag, and leaves the allowlist entry as it is (adj 838).
// ork api tests --ci-path runs the same go test with PATH set to a temporary
// directory of links to a fixed tool list, which it removes; it adds no
// allowlist entry (S976). `--symlink-tmpdir` runs the same go test with `TMPDIR`
// set to a symlink that ork makes in a temporary directory and removes, and it
// adds no allowlist entry (S2073). `ork api worktree SUB ARGS` builds the
// worktree's cmd/ork in a temporary directory, runs `ork api SUB ARGS` with it
// and removes the directory; it adds no flag and no allowlist entry (S1303, adj
// 1351). `ork api run-split CMD` runs CMD in the worktree only when this list
// admits the same command, so it adds no entry of its own (S1380, adj 1379).
//
// Residual risk: the trailing `*` of `go list*` admits the build flags
// `-toolexec` and `-exec`, which run a program. The owner accepted that risk
// (adj 1394, S1408). The go entry of globFlagRisks in globflags.go names both
// flags. The `go env` entries are exact, so `go env -w` and `go env -u` stay
// denied, and so does every other `go env` form.
func LocalReadOnlyAllowlist(worktree string) []string {
	return PinGitC([]string{
		"Read", "Grep", "Glob",
		"Bash(slicer * --help)", "Bash(slicer ai relay)", "Bash(ls*)",
		"Bash(git ls-files*)", "Bash(git -C * ls-files*)",
		"Bash(git diff*)", "Bash(git log*)", "Bash(git status*)", "Bash(git show*)",
		"Bash(git -C * diff*)", "Bash(git -C * log*)", "Bash(git -C * status*)", "Bash(git -C * show*)",
		"Bash(git merge-base*)", "Bash(git -C * merge-base*)",
		"Bash(slicer show*)", "Bash(slicer goals*)", "Bash(slicer list*)", "Bash(slicer deps*)", "Bash(slicer find*)", "Bash(slicer check*)", "Bash(slicer status*)",
		"Bash(slicer relay-roles show*)",
		"Bash(adj show*)", "Bash(adj check*)", "Bash(adj lint*)",
		"Bash(go test*)", "Bash(go vet*)", "Bash(go -C * test*)", "Bash(go -C * vet*)",
		"Bash(go doc*)", "Bash(go -C * doc*)",
		"Bash(go list*)", "Bash(go -C * list*)",
		"Bash(go env)", "Bash(go env GOROOT)", "Bash(go env GOPATH)", "Bash(go env GOOS)", "Bash(go env GOARCH)",
		"Bash(gofmt -l*)", "Bash(gofmt -d*)",
		"Bash(ork api *)", "Bash(ork ai feedback)",
	}, worktree)
}

// ReviewerGateReadOnlyAllowlist is LocalReadOnlyAllowlist plus read-only git
// check-ignore, plain and in the worktree-pinned git -C form (S1041, adj 919,
// launch.reviewer-git-check-ignore; adj 577 for the pin). Only a claude or
// claude-local reviewer or gate gets it; the other read-only roles keep
// LocalReadOnlyAllowlist. git check-ignore writes nothing: its flags
// (--stdin, -v, -n, -z, --no-index) only change what it reads and prints.
// S1098 (adj 917, roles.reviewer-gate-python-unittest) adds
// `python3 -m unittest*`: like `go test*` it runs the project's test code, and
// the trailing `*` admits any unittest flag, none of which writes outside the
// test run. python3 with any other first argument stays denied in this list;
// the runner adds the one further form `python3 -I TMPDIR/*` for a claude or
// claude-local reviewer, gate, spec check and spec draft (ReviewerTempPython, adj 1268, adj 1390, adj 1391).
// Each call returns its own slice.
func ReviewerGateReadOnlyAllowlist(worktree string) []string {
	return append(LocalReadOnlyAllowlist(worktree), append(PinGitC([]string{"Bash(git check-ignore*)", "Bash(git -C * check-ignore*)"}, worktree), "Bash(python3 -m unittest*)")...)
}

// ReviewerScripts admits each project script the owner named in the project
// settings (reviewer_scripts; S1123, adj 1266, launch.reviewer-project-scripts).
// Each script gets two entries, `Bash(python3 -I -B WORKTREE/SCRIPT)` and
// `Bash(python3 -I -B WORKTREE/SCRIPT *)`, so the script runs alone or with any
// arguments. -I isolates the interpreter from the environment and the working
// directory, and -B writes no bytecode. Only a claude or claude-local reviewer or
// gate gets these entries (the runner decides that). A worktree that is not
// absolute or needs quoting, and an empty list, give no entry. Each call
// returns its own slice.
//
// Residual risk: the script is worktree code the implementer can edit, and the
// entries take any arguments, so the reviewer can do whatever the script does,
// including writes. The owner accepted that when naming the script (adj 1266).
func ReviewerScripts(worktree string, scripts []string) []string {
	var out []string
	for _, command := range reviewerScriptCommands(worktree, scripts) {
		out = append(out, "Bash("+command+")", "Bash("+command+" *)")
	}
	return out
}

// reviewerScriptCommands returns the command of each script, python3 -I -B
// WORKTREE/SCRIPT (S1123). It returns none when the worktree cannot be pinned,
// so the brief names nothing the allowlist does not admit either.
func reviewerScriptCommands(worktree string, scripts []string) []string {
	if !filepath.IsAbs(worktree) || ShellWord(worktree) != worktree {
		return nil
	}
	var out []string
	for _, script := range scripts {
		out = append(out, "python3 -I -B "+worktree+"/"+script)
	}
	return out
}

// ReviewerTempSlicerWrites permits the fixed slicer writes only when --root
// ends the command and names the reviewer's process temp dir (S527, adj 634
// and 639). The runner uses S510's reviewer-only temp-dir write condition.
// Unsafe paths grant nothing. Each call returns its own slice.
func ReviewerTempSlicerWrites(tmpDir string) []string {
	if !filepath.IsAbs(tmpDir) || filepath.Clean(tmpDir) != tmpDir || ShellWord(tmpDir) != tmpDir {
		return nil
	}
	var out []string
	for _, sub := range []string{"init", "add", "set", "note", "done", "relay-roles"} {
		out = append(out, "Bash(slicer "+sub+"* --root "+tmpDir+")")
	}
	return out
}

// ReviewerTempPython lets a reviewer, gate, spec check or spec draft run its own
// Python script from its process temp dir in isolated mode, `python3 -I
// TMPDIR/SCRIPT.py ARGS` (adj 1268, S1130, launch.reviewer-temp-python; adj 1390
// and adj 1391 for the spec roles). It is one entry, `Bash(python3 -I
// TMPDIR/*)`, so the script's arguments may name reference and cited paths. The
// runner grants it to a claude or claude-local reviewer, gate, spec check or spec
// draft only, and the approval hook lets such an argument pass (ApprovalPolicy).
//
// Residual risk, which the owner accepted (adj 1268): the script is arbitrary
// code and is not confined to reads or to the temp dir. The `*` admits any
// script arguments. Python reads no option after the script path (its usage is
// `python3 [option] ... [-c cmd | -m mod | file | -] [arg] ...`, and the args go
// to sys.argv), so the `*` admits no interpreter flag. A `..` anywhere in a
// cloud command is refused by the deny rule (Spec.Args, S1791 form), and the
// claude-local hook refuses a `..` in the script path. Unsafe paths grant
// nothing. Each call returns its own slice.
func ReviewerTempPython(tmpDir string) []string {
	if !filepath.IsAbs(tmpDir) || filepath.Clean(tmpDir) != tmpDir || ShellWord(tmpDir) != tmpDir {
		return nil
	}
	return []string{"Bash(python3 -I " + tmpDir + "/*)"}
}

// ReviewerTempGoRun lets a claude or claude-local architect, reviewer or gate run
// probe.go from its process temp dir with go run, `go run TMPDIR/probe.go` (S1263,
// adj 1329, launch.reviewer-temp-go). It is one exact entry, built with ExactBash,
// so the argv holds the fixed file name probe.go and nothing after it: no program
// argument, no second source file and no other file name matches it.
//
// Residual risk, which the owner accepted (adj 1329): the probe is arbitrary code
// and is not confined to reads or to the temp dir. The exact argv limits which
// command runs, not what the program does. Unsafe paths grant nothing. Each call
// returns its own slice.
func ReviewerTempGoRun(tmpDir string) []string {
	if !filepath.IsAbs(tmpDir) || filepath.Clean(tmpDir) != tmpDir || ShellWord(tmpDir) != tmpDir {
		return nil
	}
	entry, ok := ExactBash("go", "run", tmpDir+"/probe.go")
	if !ok {
		return nil
	}
	return []string{entry}
}

// ReviewerTempCLIRun lets a reviewer or gate run the worktree's CLI with
// `go run ./cmd/NAME ARGS --root TMPDIR` to smoke-test its behaviour (S1325,
// adj 1357, autopilot.s1325-draft). It is one entry, `Bash(HOME=T
// XDG_CONFIG_HOME=T XDG_STATE_HOME=T go -C W run ./cmd/* --root T)`, with T the
// role's temp dir and W the worktree. The env prefix keeps the CLI's own config
// and state under T, and the entry ends in `--root T`, so a command with any
// other tail does not match, and a go build or go test form does not match. The
// runner grants it to a claude or claude-local reviewer and gate only (adj 1357).
//
// Residual risk, which the owner accepted (adj 1357): the program is arbitrary
// code and the pin does not confine it to the temp dir, the same risk as
// ReviewerTempPython (adj 1268) and ImplementerGoRun (adj 1010). Unsafe paths
// grant nothing. Each call returns its own slice.
func ReviewerTempCLIRun(worktree, tmpDir string) []string {
	for _, p := range []string{worktree, tmpDir} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || ShellWord(p) != p {
			return nil
		}
	}
	return []string{"Bash(HOME=" + tmpDir + " XDG_CONFIG_HOME=" + tmpDir + " XDG_STATE_HOME=" + tmpDir + " go -C " + worktree + " run ./cmd/* --root " + tmpDir + ")"}
}

// ReviewerTempCopies lets a reviewer, gate (S966, adj 982) or architect
// (S1456, adj 1025) copy a file from its worktree into its process temp dir
// with `cp WORKTREE/PATH TMPDIR`, the first step of a revert probe: copy,
// change the copy with Edit, overlay it with `go test -overlay` (S668,
// adj 726, roles.reviewer-temp-copy, pinned glob). It is one entry,
// `Bash(cp WORKTREE/* TMPDIR)`: the command starts with the worktree and ends
// with the temp dir, so a copy to any other target, a copy out of the temp dir
// and a command that ends in anything else do not match. The runner grants it
// under the temp-dir condition of S510 and S966. Unsafe paths grant nothing.
// Each call returns its own slice.
//
// Residual risk, which applies to all three roles: the glob cannot refuse a
// `-t DIR` flag after the first source (`cp /w/a -t /w/d TMPDIR` would copy
// into /w/d; the long form is --target-directory), a second source (`cp /w/a
// /etc/passwd TMPDIR` copies a file from outside the worktree into the temp
// dir), or a `..` in the source (a cloud Claude role refuses a `..` through
// `--disallowedTools`, S1791; a claude-local hook does not yet).
// The first can write under the tree. It cannot refuse -l (--link) or -s
// (--symbolic-link) after the first source either: `cp /w/a -l TMPDIR` or `cp
// /w/a -s TMPDIR` puts a hard link or a symbolic link to the worktree file
// under the temp dir, so an Edit or Write of the "copy" changes the worktree
// file. The flags the glob's `*` admits are the cp entry of globFlagRisks in
// globflags.go, and the reviewer's brief lists them (S699, adj 744). The owner
// accepted this when choosing the pinned glob (adj 726).
func ReviewerTempCopies(worktree, tmpDir string) []string {
	for _, p := range []string{worktree, tmpDir} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || ShellWord(p) != p {
			return nil
		}
	}
	return []string{"Bash(cp " + worktree + "/* " + tmpDir + ")"}
}

// ReviewerRefsCompare lets a reviewer run cmp or diff from a run reference copy
// to a worktree file, to check an embedded copy byte for byte (S1243, owner
// decision of 2026-12-11). It is two entries, `Bash(cmp REFS/* WORKTREE/*)` and
// `Bash(diff REFS/* WORKTREE/*)`, with REFS the run's refs dir and WORKTREE the
// worktree: the first operand starts in the refs dir and the second in the
// worktree. cmp and diff write nothing. Unsafe paths grant nothing. Each call
// returns its own slice.
//
// Residual risk: the `*` of each entry admits a second operand outside both
// dirs, and a `..` in either operand, so `cmp REFS/../../x WORKTREE/y` reads a
// file outside both dirs. The glob does not refuse a `..`, as ReviewerTempCopies
// notes for its source. The `*` also admits the diff flags listed in
// globFlagRisks in globflags.go, which read a file outside the grant. Those are
// `--from-file` and `--to-file`, which compare against a named file in place of
// an operand, and `-X` and `--exclude-from`, which read a named file of exclude
// patterns. A cloud Claude role refuses a `..` and these diff flags through
// `--disallowedTools` (S1791); a claude-local hook does not yet.
func ReviewerRefsCompare(refsDir, worktree string) []string {
	for _, p := range []string{refsDir, worktree} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || ShellWord(p) != p {
			return nil
		}
	}
	return []string{
		"Bash(cmp " + refsDir + "/* " + worktree + "/*)",
		"Bash(diff " + refsDir + "/* " + worktree + "/*)",
	}
}

// RefsDirListings lets a Claude role list its run refs dir and each real
// directory under it, at any depth, with a plain ls (S1262, adj 1328, S1346,
// adj 1364). It is one exact entry per dir, built with ExactBash, so flags and
// deeper paths do not match. It returns nil unless refsDir is absolute and
// clean. Files and symlinks get no entry, and a directory ExactBash refuses (one
// whose name holds a comma) is skipped with what is under it. When the dir
// cannot be read, only the refs dir entry is returned. Each call returns its own
// slice.
func RefsDirListings(refsDir string) []string {
	if !filepath.IsAbs(refsDir) || filepath.Clean(refsDir) != refsDir {
		return nil
	}
	var out []string
	if entry, ok := ExactBash("ls", refsDir); ok {
		out = append(out, entry)
	}
	// WalkDir visits a dir before its children, in lexical order, and does not
	// follow a symlink. A read error below the refs dir is ignored, so an
	// unreadable subdir keeps the entry it got on its first visit.
	_ = filepath.WalkDir(refsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == refsDir || !d.IsDir() {
			return nil
		}
		entry, ok := ExactBash("ls", p)
		if !ok {
			return fs.SkipDir
		}
		out = append(out, entry)
		return nil
	})
	return out
}

// ImplementerGoRun lets an implementer or a part of a go-preset project run its
// worktree's CLI with `go run ./cmd/NAME ARGS` (S1417, adj 987, adj 1010,
// launch.implementer-go-run, written for the owner's choice temp-home). It is
// one entry. The command starts with HOME, XDG_CONFIG_HOME and XDG_STATE_HOME
// set to the role's process temp dir, then `go -C WORKTREE run ./cmd/`, so a
// run without the prefix, a run in another tree and a go build form do not
// match.
//
// go run builds in Go's own temp dir and writes nothing itself. The env prefix
// keeps the CLI's own state (a config or state file it keeps under HOME or the
// XDG dirs) in the role temp dir, not in the owner's. The `*` admits only the
// tail of the package path and the program's arguments, because go flags must
// come before the package. This entry admits no go build form. The only go
// build entries are the two exact ones in the go preset (S1242, adj 1312), and
// go vet already compiles every package (adj 1010).
//
// Residual risk: a program argument with a relative path writes inside the
// worktree, as an implementer's Edit may. Unsafe paths grant nothing. Each call
// returns its own slice.
func ImplementerGoRun(worktree, tmpDir string) []string {
	for _, p := range []string{worktree, tmpDir} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || ShellWord(p) != p {
			return nil
		}
	}
	return []string{"Bash(HOME=" + tmpDir + " XDG_CONFIG_HOME=" + tmpDir + " XDG_STATE_HOME=" + tmpDir + " go -C " + worktree + " run ./cmd/*)"}
}

// withGoRun adds the ImplementerGoRun entry to the permission of an implementer
// or a part whose allowlist holds the go preset's pinned test entry, the mark of
// the go preset (S1417). Any other role, a read-only permission and a list
// without that entry (a python preset or a custom list) come back as they were.
// It never changes the list it is given.
func withGoRun(perm Permission, role, worktree, tmpDir string) Permission {
	if perm.ReadOnly || (role != RoleImplementer && role != RolePart) {
		return perm
	}
	if !slices.Contains(perm.Allow, "Bash(go -C "+worktree+" test*)") {
		return perm
	}
	perm.Allow = append(slices.Clone(perm.Allow), ImplementerGoRun(worktree, tmpDir)...)
	return perm
}

// gitCTemplate and goCTemplate start entries whose `*` stands for the worktree
// (S586, S595). The mid-pattern `*` also spans the subcommand: for example,
// Bash(git -C * show*) matches `git -C /w commit -m show`, and
// Bash(go -C * test*) matches `go -C /w get example.com/m test`.
const gitCTemplate = "Bash(git -C * "
const goCTemplate = "Bash(go -C * "

// PinGitC returns a new list in which the `*` of each git -C or go -C template
// is the worktree path, so `Bash(git -C * status*)` becomes
// `Bash(git -C /w status*)` and no write command that ends in a subcommand name
// can match (S586, adj 577, launch.read-only-git-c-form). Every other entry is
// copied as it is. The worktree must be absolute and need no quoting, so it
// holds no space, `*`, quote, parenthesis or `,` (a comma would split the
// --allowedTools list); otherwise it cannot be pinned and every git -C or go -C
// entry is dropped (adj 580).
func PinGitC(list []string, worktree string) []string {
	usable := filepath.IsAbs(worktree) && ShellWord(worktree) == worktree
	out := make([]string, 0, len(list))
	for _, entry := range list {
		prefix := "Bash(git -C "
		rest, template := strings.CutPrefix(entry, gitCTemplate)
		if !template {
			prefix = "Bash(go -C "
			rest, template = strings.CutPrefix(entry, goCTemplate)
		}
		switch {
		case !template:
			out = append(out, entry)
		case usable:
			out = append(out, prefix+worktree+" "+rest)
		}
	}
	return out
}

// CloudUIAllowlist is the tool list of a cloud Claude UI pass (S369, S416,
// adj 372 and 374): the read-only list plus Skill. The runner sends it and the
// brief's Allowed forms item names it, so there is one source. The Edit and
// Write rules under the role's temp dir are added where the arguments are
// built. Each call returns its own slice. Its git -C and go -C entries name the worktree
// as LocalReadOnlyAllowlist's do (adj 577, launch.read-only-git-c-form).
func CloudUIAllowlist(worktree string) []string {
	return append(LocalReadOnlyAllowlist(worktree), "Skill")
}

// presetReadOnly is the one registry preset (docs/state.md).
const presetReadOnly = "read-only"

// PresetNames are the implementer allowlist presets (S265, *proposed*).
func PresetNames() []string { return []string{"go", "python"} }

// ImplementerPreset is the full implementer allowlist of a language (S265,
// *proposed*): the base list, the language's entries, then the check
// command's entry when the project has a check command. The go preset is the
// built-in default (launch.default-allowlist). The go preset includes go doc and
// the go -C doc template, which rolePermission pins to the worktree (S761, adj
// 634). Both presets include the git -C grep template, which rolePermission
// pins to the worktree like the other git -C entries (S779, adj 793).
//
// The go preset's two go build entries are `Bash(go build ./...)` and
// `Bash(go -C * build ./...)`, which rolePermission pins to the worktree (S1242,
// adj 1312). Neither ends in `*` after `./...`, so
// each admits that one command. Residual risk: in a module whose only package
// is main, go build writes the binary into the module directory, where it shows
// as an untracked file. The `*` of the template stands for the worktree only.
//
// The grep entry's trailing `*` admits any flag after `grep`. That residual
// risk is accepted (adj 793, launch.implementer-git-grep): -O and
// --open-files-in-pager run a pager program, --textconv runs the textconv
// programs set in git config, --no-index searches paths outside the worktree,
// and -f reads patterns from a file. Compare adj 457, which
// dropped rg because rg --pre runs a program, and the gofmt -d note in
// LocalReadOnlyAllowlist.
//
// The git show entries, `Bash(git show*)` and `Bash(git -C * show*)` (S1230,
// adj 1348, launch.implementer-git-show), are read-only: they print a committed
// file's content. Both presets and the default include them. The `-C` entry is
// pinned to the worktree like the other git -C entries. The trailing `*` admits
// `--output=FILE`, which writes a file. That residual risk is accepted, as for
// the git grep entry (adj 793).
//
// `Bash(ork api *)` admits only `--json`, `--match`, `-h`, `--help` and the
// positional arguments. None of those write a file, name a root or run a
// program (S811, adj 816). `files` runs one `slicer show ID --json --lean
// --root` on the working directory and reads only regular files inside it.
// It adds no flag and no allowlist entry (adj 816). `changed` runs read-only
// git in the working directory (worktree list, merge-base, diff, ls-files and
// show), adds no flag, and leaves the allowlist entry as it is (adj 838).
// Each call returns its own slice.
// ork api tests --ci-path runs the same go test with PATH set to a temporary
// directory of links to a fixed tool list, which it removes; it adds no
// allowlist entry (S976). `--symlink-tmpdir` runs the same go test with `TMPDIR`
// set to a symlink that ork makes in a temporary directory and removes, and it
// adds no allowlist entry (S2073). `ork api worktree SUB ARGS` builds the
// worktree's cmd/ork in a temporary directory, runs `ork api SUB ARGS` with it
// and removes the directory; it adds no flag and no allowlist entry (S1303, adj
// 1351).
func ImplementerPreset(name, checkCommand string) ([]string, error) {
	head := []string{
		"Read", "Grep", "Glob", "Edit", "Write",
		"Bash(slicer *)", "Bash(git status*)", "Bash(git diff*)", "Bash(git log*)", "Bash(git show*)",
		"Bash(git ls-files*)", "Bash(git mv*)", "Bash(git rm *)", "Bash(rm *)",
	}
	tail := []string{
		"Bash(git -C * status*)", "Bash(git -C * diff*)", "Bash(git -C * log*)", "Bash(git -C * show*)",
		"Bash(git -C * ls-files*)", "Bash(git -C * mv*)", "Bash(git -C * rm *)",
		"Bash(git -C * grep*)",
		"Bash(adj check*)", "Bash(adj lint*)", "Bash(adj show*)", "Bash(adj inbox*)",
		"Bash(ork show*)",
		"Bash(ork api *)",
	}
	var list []string
	switch name {
	case "go":
		list = append(head, "Bash(go -C * test*)", "Bash(go -C * vet*)", "Bash(go test*)", "Bash(go vet*)", "Bash(go doc*)", "Bash(go -C * doc*)", "Bash(go build ./...)", "Bash(go -C * build ./...)", "Bash(gofmt *)")
		list = append(list, tail...)
	case "python":
		list = append(head, tail...)
		list = append(list, "Bash(python3 -m unittest*)")
	default:
		return nil, fmt.Errorf("unknown preset %q (presets: %s)", name, strings.Join(PresetNames(), ", "))
	}
	// S1564, *proposed*; adj 1096: a check command with quoted text or a
	// substitution gets no entry, because the permission check refuses it.
	if checkCommand != "" && !quotedCommand(checkCommand) {
		list = append(list, "Bash("+checkCommand+"*)")
	}
	return list, nil
}

// quotedCommand reports whether a command holds a single quote, a double
// quote, a backtick or `$(`. The permission check cannot check such text
// before it runs, so an allow entry for it never matches (S1564, *proposed*;
// adj 1096).
func quotedCommand(cmd string) bool {
	return strings.ContainsAny(cmd, "'\"`") || strings.Contains(cmd, "$(")
}

// ExactBash is the exact-argument allowlist entry for argv (S1781): it matches
// that full argv, flags included, and nothing else, so a read-only form of a
// write-capable command can be allowed without its write flags (Jon
// 2026-12-12). It returns "" and false when argv is empty or an arg would make
// the entry a pattern (`*`), split the --allowedTools list (`,`, `(`, `)`) or
// add a command (a newline or a carriage return).
func ExactBash(argv ...string) (string, bool) {
	if len(argv) == 0 {
		return "", false
	}
	words := make([]string, 0, len(argv))
	for _, arg := range argv {
		if arg == "" || strings.ContainsAny(arg, "*,()\n\r") {
			return "", false
		}
		words = append(words, ShellWord(arg))
	}
	return "Bash(" + strings.Join(words, " ") + ")", true
}

// DefaultImplementerAllowlist is the built-in allowlist of an implementer
// whose project has no permissions.implementer entry (launch.default-allowlist):
// the go preset. The check command's entry is left out when the project has no
// check command.
func DefaultImplementerAllowlist(checkCommand string) []string {
	list, _ := ImplementerPreset("go", checkCommand)
	return list
}

// partSlicerReads are the slicer commands that only read. A part keeps these
// in place of the implementer's `Bash(slicer *)`: it runs no slicer command
// that writes (slicer ai.py, Roles; S61, *proposed*).
var partSlicerReads = []string{"Bash(slicer show*)", "Bash(slicer goals*)", "Bash(slicer list*)", "Bash(slicer deps*)", "Bash(slicer find*)"}

// partAllowlist is the implementer's allowlist with the slicer entry that
// writes replaced by the entries that only read. Any other slicer entry stays
// only when it is one of those reads.
func partAllowlist(implementer []string) []string {
	var out []string
	for _, entry := range implementer {
		switch {
		case entry == "Bash(slicer *)":
			out = append(out, partSlicerReads...)
		case strings.HasPrefix(entry, "Bash(slicer ") && !slices.Contains(partSlicerReads, entry):
			// a slicer entry that may write
		default:
			out = append(out, entry)
		}
	}
	return out
}

// rolePermission is ResolvePermission for a role of this run (S346,
// *proposed*; adj 479): the implementer, and a lead or part that derives from
// it, also get the patterns the owner granted the run with ork retry --allow.
// A part keeps no slicer write entry, a grant included. A read-only role, and
// an implementer the project made read-only, keep their permission. The
// project in the registry is never changed. The implementer's and a part's
// git -C and go -C entries are pinned to the run's worktree here, at launch, with or
// without grants (S586, adj 579); a grant is added as written.
func (e *Engine) rolePermission(rec runrec.Record, role string) (Permission, error) {
	perm, err := ResolvePermission(e.proj, role)
	if err != nil || perm.ReadOnly || (role != RoleImplementer && role != RolePart) {
		return perm, err
	}
	perm.Allow = PinGitC(perm.Allow, rec.Worktree)
	if len(rec.Grants) == 0 {
		return perm, nil
	}
	grants := rec.Grants
	if role == RolePart {
		grants = partAllowlist(grants)
	}
	perm.Allow = mergeGrants(perm.Allow, grants)
	return perm, nil
}

func readOnlyRole(role string) bool {
	return role == RoleReviewer || role == RoleGate || role == RoleArchitect || role == RoleUI || role == RoleSpecCheck || role == RoleSpecDraft || role == RoleHelp
}

// specTrackerReads are the slicer and adj commands a spec check and a spec
// draft may run (launch.spec-role-tracker-reads, adj 1427). No listed form
// writes. The adj help forms are exact entries, one per command that `adj -h`
// lists, so no adj write matches (`adj decide 1 x --by Jon --why --help` stays
// denied). An exact entry admits only that form.
//
// Residual risk: a trailing `*` admits every flag of its command. The flags
// those commands print (--root, --json, --lean, --limit, --item, --action,
// --by, --since, --until, -r, --recursive, --width, --max-attempts, --tree,
// --size, --flag, --no-flag, --status, --tag, --ref, --key, --key-prefix,
// --format, --max-bytes) only read. --root names another project, and -r
// reads every project below the start directory.
//
// Left out: slicer next (its --render writes), slicer refs (its --fix writes)
// and slicer config (it can set a key).
var specTrackerReads = []string{
	"Bash(slicer --help)", "Bash(slicer --version)", "Bash(slicer import --skeleton)", "Bash(adj --help)", "Bash(adj ai)", "Bash(adj inbox)",
	"Bash(slicer status*)", "Bash(slicer stats*)", "Bash(slicer log*)", "Bash(slicer sections*)", "Bash(slicer next-id*)", "Bash(slicer plan-parallel*)",
	"Bash(adj list*)", "Bash(adj context*)",
	"Bash(adj init --help)", "Bash(adj ask --help)", "Bash(adj decide --help)", "Bash(adj reject --help)", "Bash(adj withdraw --help)",
	"Bash(adj supersede --help)", "Bash(adj narrow --help)", "Bash(adj amend --help)", "Bash(adj show --help)", "Bash(adj list --help)",
	"Bash(adj inbox --help)", "Bash(adj check --help)", "Bash(adj context --help)", "Bash(adj lint --help)", "Bash(adj renumber --help)",
	"Bash(adj import-adr --help)", "Bash(adj repos --help)", "Bash(adj contract --help)", "Bash(adj version --help)", "Bash(adj ai --help)",
}

// SpecTrackerReads returns a copy of specTrackerReads (S2176).
func SpecTrackerReads() []string {
	return slices.Clone(specTrackerReads)
}

// ResolvePermission returns the permission of a role in a project. The
// implementer gets the registry's permissions.implementer, else the built-in
// default (an empty list counts as no entry). The reviewer, the gate, the
// architect, the UI pass, the spec check and the spec draft are read-only; a registry entry that gives one of them an
// allowlist is an error. The spec check and the spec draft also get the
// tracker reads in Allow (S2176, specTrackerReads).
func ResolvePermission(p registry.Project, role string) (Permission, error) {
	if role == RolePart {
		// A part has the implementer's permission, less the slicer writes.
		perm, err := ResolvePermission(p, RoleImplementer)
		if err != nil {
			return Permission{}, err
		}
		perm.Allow = partAllowlist(perm.Allow)
		return perm, nil
	}
	entry, has := p.Permissions[role]
	switch {
	case readOnlyRole(role):
		if has && len(entry.Allow) > 0 {
			return Permission{}, fmt.Errorf("role %s is read-only, so it takes no allowlist", role)
		}
		if has && entry.Preset != "" && entry.Preset != presetReadOnly {
			return Permission{}, fmt.Errorf("role %s: unknown permission preset %q", role, entry.Preset)
		}
		perm := Permission{ReadOnly: true}
		if role == RoleSpecCheck || role == RoleSpecDraft {
			perm.Allow = slices.Clone(specTrackerReads)
		}
		return perm, nil
	case role == RoleImplementer:
		if has && entry.Preset != "" {
			if entry.Preset != presetReadOnly {
				return Permission{}, fmt.Errorf("role %s: unknown permission preset %q", role, entry.Preset)
			}
			return Permission{ReadOnly: true}, nil
		}
		if has && len(entry.Allow) > 0 {
			allow := append([]string(nil), entry.Allow...)
			if quotedCommand(p.CheckCommand) {
				// S1564, *proposed*; adj 1096: a list saved with the quoted
				// check command's entry loses it.
				drop := "Bash(" + p.CheckCommand + "*)"
				allow = slices.DeleteFunc(allow, func(s string) bool { return s == drop })
			}
			return Permission{Allow: allow}, nil
		}
		return Permission{Allow: DefaultImplementerAllowlist(p.CheckCommand)}, nil
	}
	return Permission{}, fmt.Errorf("unknown role %q (roles: %s)", role, strings.Join(PermissionRoles(), ", "))
}

// PermissionRoles returns the roles a registry permissions entry may name, in
// sorted order: the implementer and the read-only roles (S192).
func PermissionRoles() []string {
	roles := []string{RoleImplementer, RoleReviewer, RoleGate, RoleArchitect, RoleUI, RoleSpecCheck, RoleSpecDraft}
	slices.Sort(roles)
	return roles
}
