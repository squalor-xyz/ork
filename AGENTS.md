# AGENTS.md

## Scope

These instructions apply to all work in this repository unless a nested
`AGENTS.md` gives more specific guidance. Keep durable project conventions
here. Update this file when the same mistake or review note repeats.

ork is in development; code lands one tracked v1 slice at a time.
Approved dependencies are Bubble Tea, Lip Gloss and Bubbles only (`adj check "stack.go-deps"`);
verify each one's license from its repository before adding it, and ask
before any other dependency. Every new Go file starts with
`// SPDX-License-Identifier: GPL-3.0-or-later`.

## Source of truth

- [PROJECT.md](PROJECT.md): what ork is, goals, non-goals, owner decisions.
- [docs/glossary.md](docs/glossary.md): terms. Use them as defined there, and
  defer to the owning tool's definition.
- [docs/boundaries.md](docs/boundaries.md): what ork may and may not own.
- [docs/design.md](docs/design.md): the engine.
- [docs/tui.md](docs/tui.md) and [docs/state.md](docs/state.md):
  the TUI and the files ork owns.
- Decided adj records override these documents. When a record is decided,
  update the documents to match it.

## Working Rules

- Read the relevant files before editing.
- Keep changes scoped to the requested outcome. No unrequested features or
  refactors.
- Do not guess project details. State only what files, tool output or the
  owner's words support, and cite sibling-repo sources as `repo/path:line`.
- Ask before adding any dependency. Go standard library first.
- Ask before destructive actions, external side effects, or access outside
  this workspace. The sibling repos `../slicer`, `../adjudicate` and
  `../agents` may be read for citations, not written.
- Do not change directory. Use absolute paths and `git -C`.
- Add a test only when it guards a behavior that no test at another level
  already verifies (a unit test below it, or an integration or golden test
  above it). Keep every test that definitively prevents breakage or bad
  behavior; a test that is questionable or repeats another level's check is cut
  (adj 1116).

## Discovery

- Search file contents with your harness's search tool (the Grep tool
  in Claude) and list files with its file tool (Glob in Claude). Use
  `rg` and `rg --files` only where the shell allows them: ork's Claude
  role allowlists leave `rg` out (`launch.allowlist-rg`, adj 457;
  adj 520).
- Read small, targeted sections of the sibling repos, not whole files.

## Editing

- In `docs/guide.md` and `docs/design.md`, cite code as (`path.go`, `Symbol`), with no line number; a unique string or path alone is allowed when no symbol fits (adj 409).
- Short plain sentences, no emoji, ASCII by default.
- Mark anything ork itself would add as *proposed* or *candidate* until an adj
  record decides it.
- In `docs/`, add a sentence to an existing paragraph by changing one of
  its lines (extend it, or rewrap the paragraph), never by inserting a bare
  line into it: `TestDocsInsertionsKeepParagraphsApart` reads every pure
  prose line insertion as a new paragraph and fails when it touches an unchanged
  line. A new paragraph gets a blank line before and after it. A spec step
  that says "add a sentence after X" means this.
- In a slice's Files section, put each path in backticks, for example
  `internal/tui/model.go`, so slicer can read it. Inside the backticks, allow
  only a `:N` or `:N-M` line anchor; put any other anchor after the backtick.
- *Proposed:* a slice's changelog entry is written with
  `slicer changelog add ID --text '...'` (single quotes, so a backtick stays
  literal) into `landed-changed/ID.md`. Never
  edit `CHANGELOG.md`; `slicer changelog assemble` fills it at release. A spec
  step that says "CHANGELOG.md: one bullet" means this command (adj 402,
  adj 404, adj 445).

## Environment

- Shell: zsh on darwin. `timeout` is not installed on macOS; do not use it.
- Worktrees live under this directory, in `.worktrees/<name>` (one per
  slice, branch `<name>`). `.worktrees/` is git-excluded.
- Scratch and temporary files (scripts, configs, previews, build output that
  is not part of the repo) go in `.scratch/` in the main checkout. It is
  git-excluded (`.git/info/exclude`). Do not use `/tmp` or the harness's
  scratch directory, so every path stays inside the workspace.
- Go 1.27.x (`go.mod` sets the minimum, 1.27.2). Use `go -C DIR` instead of changing directory.

## Tracking (slicer)

Work is tracked in slicer. Run `slicer ai instructions` for the agent guide.
Do not open, search, parse, or edit tracking files; use the slicer commands.

## Decisions (adj)

This repo logs decisions with `adj`. Agents ask, check and read. Only the
owner decides. When the owner states a decision (in an interactive
question or a chat reply), the agent records it as the owner's delegate:
`adj ask` if needed, `adj decide`, and `adj supersede` or `adj reject` when
the owner's decision calls for it (`process.owner-answers`, #316). Use
`--by` with the owner's name and a `--why` that cites the session, the date
and the owner's words. Anything the owner did not decide stays an open ask.

- Before asking, check: `adj check "storage.engine"`. Line 1 of the output is
  `decided`, `open`, `closed` or `not found`, and the exit code is 0 for all
  four. If `decided`, follow it. If `open`, do not ask again. If `closed`,
  read its Rationale (`adj show ID`) and do not re-ask a rejected question. If
  `not found`, ask.
- Ask with `adj ask`, a dotted `area.topic` key, options and a
  recommendation. Link slices with `--ref`.
- Run `adj ai` for the full snippet.

## Project Commands

- Install dependencies: `go mod download` (Bubble Tea, Lip Gloss and Bubbles
  only, since S11).
- Rewrite TUI golden views after an intended layout change:
  `go test ./internal/tui -update`, then review the diff in `testdata/golden/`.
- Rewrite CLI text goldens after an intended output change:
  `go test ./internal/cli -update`, then review the diff in `testdata/golden/`.
- Rewrite the roles prompt goldens after an intended prompt change:
  `go test ./internal/roles -update`, then review the diff in
  `internal/roles/testdata/golden/`.
- Render TUI views (the UI pass; adj 644, S538). Run one plain command:
  `go test ./internal/tui -run TestRenderTUIViews -renders DIR`, with the role's
  renders directory as DIR. It writes `NAME-80x24.txt`, `NAME-120x40.txt` and
  `NAME-ascii.txt` for the five default fixtures (`overview`, `roadmap`,
  `launch-confirm`, `approval-card`, `approval-render`).
  `-render-fixture NAME[,NAME...]` picks fixtures, `-render-size WxH[,WxH...]`
  adds `NAME-WxH.txt`, and `-render-print` (with `-v`) prints each text to
  stdout. The flags above are the TUI render test's. The slice that changes a
  TUI view adds its fixture to `internal/tui/render_views_test.go`. CLI views
  render with `go test ./internal/cli -run TestRenderCLIViews -renders DIR`
  (adj 505), which takes only `-renders` and `-render-fixture`, with no
  `-render-size` or `-render-print`.
- Run tests: `go test ./...`, plus `go vet ./...` and `gofmt -l .`.
- Check tracking: `slicer check`.
- Check decisions: `adj lint`.
- Open questions: `adj inbox`.

## Project Rules

- For `slicer` and `adj`, put `--root DIR` after the subcommand
  (`slicer show S05 --root DIR`), because the allowlist matches on the leading
  words. Keep `go -C DIR` and `git -C DIR` as they are.
- ork implements slicer's relay contract and accepts only the versions it
  lists (v12 and v13 on 2026-11-18; `boundary.contract-set`, adj 470). Do not paste the contract's text into docs; refer to it by
  command (`slicer ai relay`). Role prompts are ork's own text
  (`roles.prompts`).
- Never read vendor credentials or login files; use each vendor CLI's own
  login.
- Before specifying an ork capability, check that slicer does not already
  provide it or have it on its roadmap
  (`slicer --root ../slicer find TEXT`).
- In a slice relay or wave, a slice that touches the UI (`internal/tui`
  and its golden views, `docs/tui.md`, `docs/dashboard.md` (the web
  dashboard, S1101), `internal/cli` output, or a `ui.*` adj key), except a slice whose diff changes only brief or
  prompt text in `internal/engine` (adj 921), also gets a UI pass, as
  rule u10 says (`slicer relay-roles show`): its own row (r14) on every
  size, a general-purpose subagent that loads the skills enabled as
  plugins in `.claude/settings.json`.

## Release

*Proposed:* the release workflow is in [docs/release.md](docs/release.md).
Read it before any release work. ork does not create or push tags.

## Handoff

Summarize what changed, list the checks run, and call out remaining risk.
