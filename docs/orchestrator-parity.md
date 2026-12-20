# Orchestrator parity

Can ork do every job the orchestrating outer session does today, so the owner
never needs that session? This document lists each job, says whether ork does
it (exists, partial or missing), names the ork command, key or view, cites the
evidence, and proposes a slice for each gap.

Unmet gap titles, sizes and UI flags below remain *proposed* unless an
owner decision or adj record decides them. Met rows cite the implementation.

## How this was checked

- The jobs come from the S165 brief and from how the outer session runs a
  slice relay (`slicer ai relay` is the contract; it is not copied here).
- Each "exists" or "partial" cites code (`path:line`) or a document. Code
  citations and the completed gap statuses were re-checked for S183.
  Where only a design document supports a claim, the row says so.
- Status words: **exists** (ork does the job end to end), **partial** (ork
  does part of it; the row says what is missing), **missing** (ork has no
  command, key or code for it).
- A gap is a UI slice when it touches `internal/tui`, its golden views,
  `docs/dashboard.md`, `internal/cli` output or a `ui.*` adj key (`AGENTS.md`,
  Project Rules). Every CLI command counts, so almost every gap here is one.
- Not verified: how the engine behaves on a real vendor failure (no vendor
  was run), and the exact hint, golden and layout output of the TUI (the TUI
  was read, not run).

## Summary

| Status | Jobs |
|---|---|
| exists | 32 |
| partial | 3 |
| missing | 6 |

Total: 41 jobs in 7 groups (sections 1 to 7). The counts are of the rows in
the tables below.

## 1. Preflight

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 1.1 | Read a slice's spec and notes | exists | Roadmap `enter` opens the item pane (`internal/tui/roadmap.go`, `openItem`; `docs/dashboard.md:1400-1416`). Waves `enter` opens the same detail (`docs/dashboard.md:1219-1227`). The daemon method `item.show` (`internal/daemon/wire.go`, `MethodItemShow`). No CLI command prints a spec; `slicer show` does | none |
| 1.2 | Check that a spec is ready: files named, failing tests named, cited files exist | exists | The read-only spec-check role reads each selected spec and reports Ready or owner questions (`internal/roles/prompts/spec-check.md`). Wave launch runs it before confirmation. Single-slice CLI launch also runs it (S167; `internal/cli/run.go`, `runSlice`), as does the Roadmap launch (`internal/tui/launch.go`, `startLaunchSpecCheck`) | none |
| 1.3 | Trace failing tests to files and fix the Files list | missing | The spec-check role is read-only and edits nothing (`internal/roles/prompts/spec-check.md`, Rules). It can only ask the owner. No ork code edits a Files section | covered by 1.5 |
| 1.4 | Batch owner questions: 2 to 4 options and a recommendation | partial | Spec-check questions have this shape (title, numbered options, `Recommend`, decision key) (`docs/design.md:519-542`, `docs/design.md:205-229`). The owner answers in one sitting: Waves view `1`-`4`, `t`, `s` (`internal/tui/keys.go`, `contextHints`), or on stdin in `ork wave start` (`docs/design.md:1104-1117`). Partial because ork batches only the questions that roles raise. The owner can file other questions with `ork adj ask` (6.2) | adj questions are met in 6.2 |
| 1.5 | Fill a thin spec (slicer `edit` of sections) | missing | ork calls `slicer edit --append` only to add `Owner decisions` to the Implement section (`internal/slicercli/write.go`, `EditAppend`; `internal/engine/speccheck.go`, `RecordSpecAnswers`). `scope.v1-ork-edits` (adj 173) keeps spec drafting after v1.0; filing, notes and adj answers are in v1.0 | "Spec drafting round: a role proposes section text, the owner approves, ork runs slicer edit" (L, UI) |
| 1.6 | Record the owner's decisions as slice notes | exists | S171 adds `ork note PROJECT ITEM TEXT` (`internal/cli/note.go`, `note`); Roadmap `N` opens the note field (`docs/dashboard.md:1552-1567`). Spec-check answers still append to Implement (`internal/engine/speccheck.go`, `RecordSpecAnswers`), and run answers stay in the run record | none |
| 1.7 | Promote notes to slices (slicer `add`, `promote`, `set`) | exists | S170 adds `ork new PROJECT TITLE`, including `--from ITEM --from-note N` and size and score flags (`internal/cli/new.go`, `newSlice`). It calls slicer add and promote (`internal/engine/newslice.go`, `FileNewSlice`). Roadmap `n` files a slice from a request. Later findings still use `ork file RUN N` or `f` in the run pane (`internal/engine/later.go`, `FileLater`) | none |

## 2. Setup

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 2.1 | Show the role matrix | exists | `ork roles matrix PROJECT` shows slicer's matrix and which rows ork uses (`internal/cli/roles.go`, `rolesMatrix`). Roadmap `m` opens the matrix pane (S168; `internal/tui/roadmap.go`, `openMatrix`) | none |
| 2.2 | Edit the matrix (`relay-roles add/set/remove/move/rule-edit`) | exists | Met by S173 and S226 (*proposed*). The daemon method `matrix.edit` previews or runs one `slicer relay-roles` edit in the registered project (`internal/daemon/wire.go`, `MethodMatrixEdit`), and the Roadmap matrix pane's `e`, `n`, `d`, `m` and `r` keys open a form and ask `[y/N]` (`internal/tui/keys.go`, `MatrixEdit`; `docs/dashboard.md`). The change is left uncommitted, and the matrix stays slicer's (`docs/glossary.md`, `docs/boundaries.md`). There is no CLI command | none |
| 2.3 | Pick the lineup for one slice | exists | S166 adds lineup and budget overrides to the launch paths. `ork run` registers the role and budget flags (`internal/cli/run.go`, `runSlice`; `internal/cli/lineup.go`, `register`); `ork wave start` accepts them for every item (`internal/cli/wave.go`, `waveStart`). Waves `e` and the Roadmap launch confirmation's `e edit lineup` use the run-only editor (`internal/tui/keys.go`, `EditLineup`; `internal/tui/lineup.go`). Neither edits the matrix | none |
| 2.4 | One Codex slot at a time, Claude as stand-in when Codex is out of credits | exists | S169 shares one Codex slot across the daemon (`internal/daemon/vendors.go`, `defaultVendorCaps`; `internal/daemon/runs.go`, `runDeps`). Rounds wait for a slot and skip vendors remembered as out when a later usable row exists (`internal/engine/round.go`, `runRound`). Rate-limit and out-of-credits exits mark a vendor out for its out minutes (60, codex 120; S1533); owner marks last until `ork vendor back` or their `--until` time, also across a daemon restart (S299) (`internal/engine/vendors.go`, `VendorOutFor`; `internal/engine/round.go`, `runRound`). The matrix must supply the Claude stand-in. Claude still has no measured rate-limit class (`internal/agent/claude/types.go`, `ClassRateLimited`) | none |
| 2.5 | Confirm the setup with the owner before the worktree exists | exists | The plan shows worktree, branch, check command, budgets, lineup and permissions, and asks `Start this slice? [y/N]` (`docs/design.md:1173-1188`, `internal/cli/run.go`). The wave plan does the same per item (`internal/cli/wave.go`) | none |
| 2.6 | Choose how the relay ends: handoff, commit or landed | exists | S177 adds per-run `--stop-after land\|commit` (`internal/cli/cli.go`, `usageText`; `internal/cli/lineup.go`, `register`). Commit stops with the worktree and branch kept; land continues through landing (`internal/engine/states.go`, `commit`; `docs/design.md:375-380`). The finish step follows slicer's `implement_finish` setting (`internal/engine/states.go`, `finish`); there is no separate handoff stop point | none |
| 2.7 | Split a slice into parts or slivers | missing | The `split` input only changes the matrix recommendation (`internal/slicercli/write.go`, `RecommendRoles`). `rg sliver` finds only a field in `internal/slicercli/types.go`; no engine code runs parts or a sliver chain. Matrix rule u7 names `ork run PARENT --slivers`; `ork run` has no such flag (`internal/cli/cli.go`, `usageText`) | "Run a slice as parts or a sliver chain" (L, UI) |

## 3. Runs

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 3.1 | Create the worktree and branch, begin the ledger run | exists | `git worktree add ... -b` (`internal/engine/states.go`, `ensureWorktree`), `slicer relay-run begin` (`internal/engine/states.go`, `beginRelay`; `internal/slicercli/write.go`, `RelayBegin`) | none |
| 3.2 | Spawn implementer, reviewer, UI pass, architect (size L), gate; run checks | exists | State machine in `docs/design.md:249-424`; the roles run as vendor processes (`claude`, `codex`) (`docs/design.md:665-692`). The UI pass runs beside the reviewer on a UI slice (`docs/design.md:295-319`) | none |
| 3.3 | Fix rounds and the finish step | exists | Fix round on findings, FAIL and owner `F` note (`docs/design.md:324-368`; `internal/cli/cli.go`, `usageText`). Finish step after approval (`internal/engine/states.go`, `finish`) | none |
| 3.4 | Record ledger steps and heartbeats for each role round | exists | `slicer relay-run step` per round, a heartbeat every 10 minutes (`internal/engine/round.go`, `heartbeatInterval`; `internal/engine/round.go`, `runRound`; `internal/engine/round.go`, `heartbeat`; `internal/slicercli/write.go`, `RelayStep`). No ledger step after the commit (`docs/design.md:754-763`) | none |
| 3.5 | Run 2 or 3 slices in parallel | exists | Global cap defaults to 2 (`internal/daemon/runs.go`, `defaultGlobalCap`), project `cap` (`ork projects set --cap`), queueing oldest first (`internal/daemon/runs.go`, `hasRoomLocked`; `internal/daemon/runs.go`, `startQueuedLocked`). S174 adds `ork settings set --global-cap N` (`internal/cli/settings.go`, `settings`) | none |
| 3.6 | Stop a run that is going nowhere; cancel a wave | exists | `x`, `ork stop RUN|WAVE` (`internal/cli/cli.go`, `usageText`). The engine also has `Reject` for an awaiting-approval run (`internal/engine/engine.go`, `Reject`); no wire method or command reaches it (`internal/daemon/runs.go`, `MethodRunApprove`), and `stop` covers the need | none |
| 3.7 | Order a wave by dependencies | exists | Suggestions come from slicer's `plan-parallel` (`internal/daemon/reads.go`, `waveSuggest`). Before admitting any member, `startWave` reads each selected item's dependencies and refuses the whole selection if an item is blocked, even by another selected item (`internal/daemon/runs.go`, `blockedItems`; `internal/daemon/runs.go`, `startWave`). It keeps the supplied item order; it does not wait for an in-wave blocker to land. This meets the blocked-item refusal gap | none |

## 4. Owner questions during runs

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 4.1 | Ask the owner and route the answer to the right role | exists | A role's `## Owner needed` pauses the run; the answer resumes the same role (`docs/design.md:543-549`). TUI: Questions view, `1`-`4`, `t`, `enter`. CLI: `ork answer RUN TEXT` (`internal/cli/run.go`, `ownerCommand`) | none |
| 4.2 | Blocker questions | exists | `[owner blocker]` findings pause the round with a question (`docs/design.md:335-346`). Non-blocking owner findings are answered with `o` (`internal/tui/keys.go`, `Owner`). *Proposed (S223):* each is also asked in the ledger without `--blocker` and its answer is written there and read back before the card and the finish step (`internal/engine/ledger.go`, `askFinding` and `syncLedgerAnswers`) | none |
| 4.3 | Questions from the outer session about design, order or scope | exists | S172 adds `ork adj ask` for a new question and `ork adj answer` for an open record (`internal/cli/adj.go`, `adjAnswer`; `internal/cli/adj.go`, `adjAsk`). S185 adds answers in the Questions and Decisions panes: `1`-`4` or `t`, then y/N confirmation (`internal/tui/decisionanswer.go`, `decisionKey`; `internal/tui/decisionanswer.go`, `requestDecision`). The owner supplies the question | none |

## 5. Landing

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 5.1 | Merge main into the worktree, render, re-check | exists | `git merge BASE` in the worktree, `slicer render`, commit, re-run checks (`internal/engine/land.go`, `mergeBaseIn`; `docs/design.md:391-402`) | none |
| 5.2 | Fast-forward merge, `slicer land`, push, remove worktree and branch | exists | `internal/engine/land.go`, `land`. Push needs `ork projects set NAME --push on` | none |
| 5.3 | End the ledger run | exists | `RelayEnd` (`internal/engine/engine.go`, `endRelay`) | none |
| 5.4 | Resolve merge conflicts | exists | Met by S180 and S238 (*proposed*): an entry-aware resolver in Go for the root `CHANGELOG.md`, even when other files conflict, branch additions first with complete entries preserved exactly once (`internal/engine/changelog.go`). ork stages and commits the merge itself (`internal/engine/landmerge.go`). Other conflicts and resolver failures pause the run with a one-line reason for the owner, as the relay contract says (`slicer ai relay`, Land); `ork retry` stages the files the owner resolved and commits the merge. No role resolves or commits. A red re-check keeps the one implementer fix round; a second red stops the run with the worktree kept | none |
| 5.5 | Land a slice that ork did not run | partial | Ready rows show landing commands and `c` removes a merged worktree (`docs/dashboard.md:586-644`; `internal/tui/keys.go`, `Cleanup`). ork does not land a branch it did not run | none proposed; the outer session lands only branches it ran |

## 6. Bookkeeping and decisions

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 6.1 | File later notes as new slices | exists | `f` in the run pane, `ork file RUN N` (`internal/cli/run.go`, `ownerCommand`; `internal/engine/later.go`, `FileLater`) | none |
| 6.2 | `adj ask`, `adj check`, `adj decide` for an option the owner picked | exists | S172 adds `ork adj ask` and `ork adj answer` (`internal/cli/adj.go`, `adjAsk`; `internal/cli/adj.go`, `adjAnswer`). Asking with a key first checks it; answering re-reads the open record, validates the option, and records the owner and dated ork context (`internal/engine/adjrecord.go`, `AnswerRecord`; `internal/engine/adjrecord.go`, `AskRecord`). CLI answers show the options and require y/N; no `--yes` (`internal/cli/adj.go`, `adjAnswer`). S185 adds the same confirmed answer from Questions and Decisions (`internal/tui/decisionanswer.go`, `decisionKey`; `internal/tui/decisionanswer.go`, `requestDecision`). Both need `ADJ_DECIDED_BY`. Run answers with a decision key are filed in adj when the owner turns filing on (`ctrl+a`; `internal/engine/answer_adj.go`, `FileAnswer`; `internal/tui/keys.go`, `FileAdj`). ork never rejects or supersedes a record | none |
| 6.3 | Browse decisions and the inbox | exists | Decisions view, Questions view (`docs/dashboard.md:1112-1148`, `:1579-1630`) | none |
| 6.4 | Keep run state across a context reset | exists | Every run is a record on disk; the daemon reconciles unfinished runs on start (`docs/state.md:141-417`, `docs/design.md:158-164`). The outer session's other memory (owner preferences, trial notes) has no ork home | none proposed |
| 6.5 | Keep trial notes and retrospectives | missing | ork has no place for owner notes about the process. They live in docs and slicer notes today | none proposed; use 1.6 |

## 7. Monitoring and config

| # | Job | Status | ork surface and evidence | Gap slice (size, UI) |
|---|---|---|---|---|
| 7.1 | Status across projects | exists | Overview, Running entry, `ork status` (`internal/cli/daemoncmds.go`, `status`). Bell and sidebar badge on new needs (`internal/tui/model.go`, `apply`) | none |
| 7.2 | Edit registry fields | exists | S174 adds `environment_lines`, per-role `permissions` and `vendor_env` to `ork projects set` (`internal/cli/daemoncmds.go`, `projectsSet`). `ork settings show` and `ork settings set` expose `global_cap` and `daemon_idle_minutes` (`internal/cli/settings.go`, `settings`) | none |
| 7.3 | Edit `.claude/settings.json` allow rules | missing | Nothing in `internal/`, `cmd/` or `docs/` mentions `settings.json`. ork builds each role's allowlist from the registry `permissions` field or a built-in default (`internal/engine/perm.go`, `DefaultImplementerAllowlist`; `internal/engine/perm.go`, `ResolvePermission`) and passes it as `--allowedTools` (`internal/agent/claude/args.go`, `Args`). Codex ignores the allowlist (`internal/agent/codex/codex.go`, `Codex ignores engine.Request.Allowlist`). The registry field has a command (7.2). Whether a project needs `.claude/settings.json` rules once ork runs the roles is not verified | none proposed until the owner says it is needed |
| 7.4 | Stale runs and ledger cleanup | exists | ork stops, dismisses and retries its own runs. S175 adds `x end run` in a stale ledger run's pane with y/N confirmation (`internal/tui/keys.go`, `paneHints`; `internal/tui/ledgerend.go`, `requestLedgerEnd`; adj 174). The daemon re-reads the ledger, refuses a non-stale run or one owned by an unfinished engine run, and ends it stopped with running steps failed (`internal/daemon/runs.go`, `endLedger`). S182 adds the watchdog: after 30 minutes of silence it cancels the role context, records exit `hung`, fails the ledger step and pauses as `lost`; the owner retries (`internal/engine/watchdog.go`, `DefaultHungAfter`; `internal/engine/watchdog.go`, `endHungRound`) | none |
| 7.5 | Upgrade slicer and adj, rebuild ork, then check `ork doctor` | exists | Met by S178: `ork doctor --upgrade` prints commands for slicer, adj and ork, even when none is behind (`internal/cli/doctor.go`, `doctor`). The owner runs them. ork performs no pull or build. This meets the owner's revised scope below | none |
| 7.6 | Show live output and tokens of a run | exists | Run pane tail, tokens, cost (`docs/dashboard.md:1730-1767`) | none |
| 7.7 | Read a raw role log or report | exists | S176 adds `run.report`, which reads a report named in the stored run record (`internal/daemon/runs.go`, `runReport`). Run pane `p` opens the report and cycles through available reports (`internal/tui/keys.go`, `Report`; `internal/tui/keys.go`, `paneHints`; `internal/tui/report.go`, `Report`; `internal/tui/report.go`, `reportKey`). This covers role reports; it does not expose arbitrary raw log files | none |

## 8. Things only the owner does

These are owner acts, not orchestrator jobs, and stay with the owner:
deciding in adj (`AGENTS.md`, Decisions), approving a wave and each landing,
and choosing what to build.

## Relay v11 process rules

*Proposed* (S204). Each row is a rule of `slicer ai relay` or `slicer ai relay-orchestrator`
(relay v11, which v12 keeps), by name; the text is slicer's and is not copied here. Owner
decisions of 2026-11-07: the gate close (Q1 option b) and the two merge and
fix-round rows (Q2 option a); and of 2026-11-10 (`relay.after-land-check`):
`[AFTER LAND]` lines are listed, not run (Q3 option a). Rows 3.3 and 5.1 above stay as they are.

| # | Rule | ork | Evidence |
|---|------|-----|----------|
| v11.1 | A small fix round is checked and gated in one pass by the read-only role that raised its findings | met | A fix round goes to the checks and then the gate, which resumes the reviewer's session; no second review round runs (`beforeGate` and the gate round's `resumeFrom`, `internal/engine/states.go`; `TestReviewFindingsStartAFixRoundAndTheResumedReviewerGatesIt`, `internal/engine/engine_test.go`) |
| v11.2 | A clean merge of main is regated by the one-pass small-fix check on the merge diff | deviation | ork merges main in, renders, re-runs the project check command and `slicer check`, then fast-forwards, with no role round (`mergeBaseIn`, `internal/engine/land.go`). The ledger run has ended at the finish step, and relay-run refuses steps after that (S153), so a regate round could not be recorded |
| v11.3 | A Check line marked `[AFTER LAND]` is deferred to Land | listed on the card | The approval card lists the line as `deferred to land: ...`, already in state `later`. The owner runs it after landing; ork never runs a slice's Check line (`humanCheckTexts`, `internal/engine/approval.go`). The implementer and gate prompts say not to run it. The owner decided that ork lists the line and does not run it (owner decision 2026-11-10, `relay.after-land-check`); running a single-command line at landing is not built |
| v11.4 | A non-blocker owner question is recorded in the ledger | not in S204 | Its own slice, S223 |
| v11.5 | `relay-run list` `counts.roles` counts lane steps only | not read | ork decodes `Counts.Roles` (`internal/slicercli/types.go`) and never reads it |
| v11.6 | A gate round closes with its verdict | met when the engine accepts the round | `--phase done --verdict pass\|fail` only for a round the engine accepts (`closeStep`, `internal/engine/round.go`). A round paused for a shape problem, an owner question or a blocker finding closes without a verdict, and the rerun is a new ledger step that carries it |

## Relay v12 process rules

Each row is a rule of `slicer ai relay` or `slicer ai relay-orchestrator`
(relay v12, `changes[]`), by name; the text is slicer's and is not copied here.
Owner decision of 2026-11-12 (`relay.tool-feedback`, adj 325): build it in full.

| # | Rule | ork | Evidence |
|---|------|-----|----------|
| v12.1 | Every role may end its report with up to 3 tool feedback lines | met | Each role prompt allows them (`internal/roles/prompts/*.md`). `CheckReport` reads the lines and drops a malformed or surplus one without a shape error; `routeReport` keeps up to 3 in `tool_feedback` of the run record, each with its role (`splitToolFeedback`, `internal/engine/report.go`; `AddToolFeedback`, `internal/runrec/record.go`) |
| v12.2 | Tool feedback is advisory: not a finding, never gated, never acted on in the slice | met | The lines are removed from a report before triage and before a fix round's brief; no verdict, finding or ledger call reads them (`TestToolFeedbackNeverChangesAGatesVerdictOrFindings`, `TestAGatesToolFeedbackDoesNotChangeTheRun`). A spec check has no run, so its lines are not recorded (*proposed*, S389: they are filed, see v12.3). Before S2098, ork filed an entry of kind `friction` or `deterministic-check` as a slice outside the run, after the report was routed; a failure was `file_error` on the entry and never changed the run (S387, adj 410-414, superseded by adj 1315 to 1323). S2098 stages the entry instead (`StageToolFeedback`, `internal/engine/toolfeedback.go`; `TestToolFeedbackIsStagedNotFiled`). *Proposed* (S388, adj 415, 416): a `feature` entry is not filed by the run; staging no longer asks adj (S2098), and an entry whose key adj already holds from before S2098 is named and not staged; when the record is decided `file`, by the owner or by the relay-session orchestrator as the owner's delegate, the daemon publishes one slice (`TestToolFeedbackHeldByAdjIsNotStaged`, `TestDecidedToolFeedbackPublishes`; S2098 stages the entries in the feedback inbox, and the decided record is published through the same path, `engine.PublishFeedback`) |
| v12.3 | The run report carries `tool feedback: N. ROLE \| ...` lines and `--json` a `tool_feedback` key | met | The run record holds the entries. *Proposed* (S389, adj 417 `feedback.scope-extras`, `both`): `ork show RUN` prints a `tool feedback:` section and `run.show` carries `tool_feedback` with each entry's filed item, adj question or error (`ShowToolFeedback`, `internal/daemon/runs.go`; `TestShowListsToolFeedbackWithFiledAndAsked`, `TestShowJSONCarriesToolFeedback`). The TUI does not show them. A spec check stages its entries and keeps none (S2098, *proposed*; `TestSpecCheckStagesItsToolFeedback`) |

## Relay v13 process rules

The v13 change is named by `slicer ai relay --json` (`changes[]`).
ork accepts v12 and v13 (adj 470); finish behavior stays unchanged (adj 471).

| ID | Rule | Status |
| --- | --- | --- |
| v13.1 | A program orchestrator may run the closing note and the finish step | not used: ork resumes the implementer (S384 plans the change, adj 407) |

## Prioritized gaps

The original order is kept so the owner decisions below retain their gap
numbers. Met rows record the later slices; other titles remain *proposed*.

| # | Gap slice (proposed) | Size | UI | Why this order |
|---|---|---|---|---|
| 1 | Lineup and budget overrides on every launch path (2.3) | M | yes | Met by S166: lineup and budget overrides on CLI and TUI launch paths |
| 2 | Spec check on single-slice launch (1.2) | S | yes | Met by S167 and the Roadmap launch: the spec check runs before confirmation |
| 3 | Role matrix view (2.1) | S | yes | Met by S168: `ork roles matrix` and Roadmap `m` |
| 4 | Per-vendor slot cap and vendor-out memory (2.4) | M | yes | Met by S169: vendor slots and vendor-out memory; Claude needs a matrix fallback row |
| 5 | File a slice from a note or a request (1.7) | M | yes | Met by S170: `ork new` files from a request or a slice note |
| 6 | Add a note to a slice (1.6) | S | yes | Met by S171: `ork note` and Roadmap `N` |
| 7 | Answer and ask adj records in ork (6.2, 4.3) | M | yes | Met by S172 and S185: CLI ask/answer and confirmed TUI answers |
| 8 | Role matrix editor (2.2) | L | yes | Met in v1.1 by S173 (wire) and S226 (TUI); adj 173 had deferred it to v1.1 |
| 9 | Registry settings for the remaining fields and the global cap (7.2) | M | yes | Met by S174: `ork projects set` and `ork settings` |
| 10 | End a stale ledger run from the run pane (7.4) | S | yes | Met by S175: `x end run` confirms ending a stale ledger run (adj 174) |
| 11 | Open a role report in the run pane (7.7) | S | yes | Met by S176: `run.report` and run pane `p` |
| 12 | Per-run stop point: after commit, or land (2.6) | S | yes | Met by S177: per-run `--stop-after land\|commit` |
| 13 | Upgrade command hints (7.5) | M | yes | Met by S178: `ork doctor --upgrade` prints commands; the owner runs them |
| 14 | Spec drafting round (1.5, 1.3) | L | yes | Deferred to v1.1 by adj 173 (`scope.v1-ork-edits`); the owner moved S179 to v1.2 on 2026-10-31 |
| 15 | Changelog conflict resolver (5.4) | M | no | Met by S180: *proposed* root `CHANGELOG.md`-only entry-aware resolver in Go at landing |
| 16 | Run a slice as parts or a sliver chain (2.7) | L | yes | Largest; the matrix already has slivers (r8) |
| 17 | Refuse or warn on a blocked item at wave start (3.7) | S | yes | Met: wave start refuses blocked selections before admitting any member (3.7) |
| 18 | Watchdog for a hung role (7.4) | M | yes | Met by S182: silent roles pause as lost after the watchdog kills their process group |

Gaps 7 and 13 are met under the owner decisions below. Gap 8 is met in v1.1.
Gap 14 was deferred to v1.1 by adj 173 and the owner moved it to v1.2
(S179, 2026-10-31); it needs no new scope decision.

## What the owner still needs an orchestrator session for today

- Changing the role matrix from the shell. The Roadmap matrix pane edits it
  (S226); there is no CLI command.
- Writing or fixing a thin spec. ork files slices and notes, but spec
  drafting is in v1.2 (S179; adj 173 kept it after v1.0).
- Running design interviews that no role raised.
- Running slivers and split slices.
- Pulling and rebuilding slicer, adj and ork with the commands that
  `ork doctor --upgrade` prints.

The tables name the remaining gaps in the relay, landing and cleanup.

## Owner decisions (2026-10-29)

Given by the owner after this analysis. Gap numbers are the rows of the
prioritized table.

- Every gap is a v1.0 slice, except gap 8 (role matrix editor) and gap 14
  (spec drafting round), which are v1.1.
- Gap 7 (answer and ask adj records in ork): yes. ork runs `adj decide --by
  <owner> --why <cites the ork session and the date>` only for an option the
  owner picks in a prompt that names it. ork never runs `adj reject` or
  `adj supersede`.
- Gap 13 (upgrade): `ork doctor` reports the slicer and adj versions and
  prints the exact commands. The owner runs them. ork does no network access
  and no build.

Adj 173 (`scope.v1-ork-edits`) now records the v1.0 edit scope, including
asking and answering adj records. For points without an adj record, cite
the owner's words of 2026-10-29 above.

## S183 documentation corrections

S183 corrects the stale Waves status in README, development status in
PROJECT, landing rules in boundaries, check timeout in state, the missing
`land` state in design, and the mouse promise in dashboard. The contract
wording in boundaries already said v9 and v10 and needed no change (S198 moved
it to v10 and v11; S354 moved it to v11 and v12).

The dated notes and review update matrix viewing (S168), vendor slots and memory
(S169), registry settings (S174), upgrade hints (S178),
stale ledger cleanup (S175), reports (S176), and the watchdog (S182).
Adj asking and answering also exist (S172, S185). The v1.0 sweep also
updates single-slice spec checks, notes, slice filing, launch overrides,
stop points, and blocked-item refusal against the code.
The code citations above are the evidence for these updates.
