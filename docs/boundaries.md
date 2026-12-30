# Boundaries

What each tool owns, and what ork may touch. Owner decisions are cited by
adj key. Paths are in the sibling repos under `squalor-xyz/`. Terms are
defined in [glossary.md](glossary.md).

## Ownership

The S839 relay report lays out slicer's per-run numbers and list completion
counts as display rows (adj 825, 827, 832). It reads the slicer CLI, never
the ledger files. Model rows lay out slicer's `by_model` aggregate (S916).
These report files are display artifacts, not new authoritative statistics.

Relay-run statistics belong to slicer; ork only displays them through `slicer relay-run stats --json` (S123). One carve-out, *proposed* (S727, adj 772-775): the friction counts of `ork stats --friction` (merge-conflict pauses, stray-tracking landing stops, unclassified exits, rebuild waits, flaky retries, with the minutes each cost) come from ork's own run records, which are the only place those events live; slicer's statistics stay slicer's.

The relay report's vendor availability, fallback and local trial rows also
come from ork's run records, the only place vendor exits and fallbacks live
(S915, adj 896), and so do the web dashboard's vendor availability and usage
rows (S1102). Slicer's statistics stay slicer's.

*Proposed (S1100; adj 924, 925, 926):* the all-projects dashboard reads only
ork's daemon status, the registry and ork's run records (adj 925); it calls
neither slicer nor adj.

| Concern | Owner | Source |
|---|---|---|
| Queue, items, slice specs, readiness, claims | slicer | `slicer/docs/how-it-works.md` |
| Relay contract rules: roles, gate, briefs, stop, report shape | slicer | `slicer ai relay`, `slicer ai relay-orchestrator` (`slicer/src/slicer/ai.py`) |
| Contract version | slicer | `RELAY_CONTRACT` in `ai.py` |
| Role matrix and lineup recommendation | slicer | `slicer relay-roles` (`lineup.source`). *Proposed* (S173): ork runs the edit verbs `add`, `set`, `remove`, `move` and `rule-edit` on the owner's confirmation. *Proposed* (S250): ork passes JSON change sets to `slicer relay-roles apply`; slicer validates and saves them, and dry runs write nothing. *Proposed* (S261): ork copies one registered project's matrix to others only through that `replace` form of `slicer relay-roles apply`, after a dry run, and each target keeps its own spec check and UI pass rows (the rows its rules name, its `spec_check_rows` and `ui_pass_rows` settings list and its Local trial rows) and the rules that name them; ork stores no master matrix. Slicer still owns the file and the edit is left uncommitted |
| Relay-run ledger | slicer (ork writes it through the CLI) | `slicer relay-run` (`ledger.write`) |
| Wave suggestion | slicer computes parallel sets. ork defers a second engine, daemon or cmd slice into a set of its own by its self-hosting rule (`engine.self-host`, S218). With `--next`, ork narrows that result to one planned wave of a release target, keeps its first parallel set and bounds it by the cap (adj 691-693); it changes nothing else in slicer's plan and stores no release metadata | `slicer plan-parallel`, `list` (`wave.selection`) |
| Landing | after the owner approves, ork sequences the landing: merge the base branch in, re-check, ff-merge, `slicer land`, optional push, confirmed cleanup (S119); until then it lists ready runs and detects merged branches | `slicer land` stays the tracking step, run by ork through the CLI (`landing.in-ork` #162, which supersedes `landing.v1`; `landing.merge-detect`, `git.cleanup-key`) |
| Spec check verdicts (S116) | ork keeps them only as an ephemeral, in-memory job cache in the daemon, each tied to a fingerprint of the slice's spec; a restart asks again. They are not a durable record: slicer owns the spec, and the owner's answers are written into it with `slicer edit --append` (and into adj for keyed questions). The one thing ork stores is the answers' `Owner decisions` paragraph in the run record of the slice it then starts, because the run's worktree lacks the main checkout's uncommitted edit | `roles.spec-check` (#164); [design.md](design.md), Spec check |
| Spec drafts (*proposed*, S179) | slicer owns the spec; ork keeps a proposal only in the daemon's memory, tied to the fingerprint of the spec it was made against, and replaces a section with `slicer edit ID --section NAME --text ... --render` only after the owner approves that section; the edit is left uncommitted | `scope.spec-drafting` (decided 2026-11-16, which lifts the wait of `scope.v1` for spec text); [design.md](design.md), Spec check |
| Slices filed from a review's `later` findings | slicer owns the record; on the owner's confirmation in the pane, ork runs `slicer add TITLE --discovered-from ITEM` and `slicer promote` (a Why section from the finding) in a temporary worktree of the upstream main and commits and pushes one commit, as the writes it logs; ork commits and pushes the slices it files the same way from `ork new` and from carve slivers | `review.finding-kinds` (#163); adj 1320; `slicer add --help` |
| Slices published from a role's tool feedback (S2098; S387 before it) | slicer owns the record; the owner accepts a staged entry in ork's feedback inbox, and ork runs `slicer add TITLE --key KEY` and `slicer promote` (a Why section naming the role, run, project, item and evidence) for it in a temporary worktree of the upstream main, committing and pushing one commit; the entry goes to the registered project the tool names, in ork for a role harness tool (Bash, Read, Edit, Write, Grep, Glob, adj, the sandbox or the allowlist; adj 1016), else in the run's own project; a failure keeps its reason on the entry | adj 1315 to 1323 (supersede adj 410 `feedback.auto-file`, 411 `feedback.safe-kinds`, 412 `feedback.target`, 413 `feedback.when`, 414 `feedback.dedupe`); 1016 `feedback.unregistered-tool`; `slicer add --help` |
| Goals, non-goals, catalog | slicer | `slicer goals`, `slicer catalog` |
| Owner decisions | adjudicate | `adj` |
| Global agent guidance | agents repo | `agents/GLOBAL_AGENTS.md` |
| Unattended sandbox | none: the agents repo deleted agentbox on 2026-11-30; ork v1 runs agents on the host (`launch.sandbox`) | |
| TUI across projects | ork | [tui.md](tui.md) |
| Registry, run records, fixtures, UI preferences | ork | [state.md](state.md) |
| Saved waves (*proposed*, S215): a name and item ids for each project, in `waves.json`; never an item's status, title or spec, which are slicer's and read on every use | ork | [state.md](state.md) |
| Relay state machine: Setup, Order, checks, rounds, gate, commit | ork | [design.md](design.md) (`launch.mode`) |
| Vendor launch, fallback, read-only fingerprint | ork, replacing the agents repo's `relay-call.sh` and `orchestrate.sh` (deleted there on 2026-11-30) | [design.md](design.md) (`boundary.agents-scripts`) |
| Role prompts | ork, canonical. No other repo keeps role files: the agents repo deleted its generated `relay-*` agents on 2026-11-30 | [design.md](design.md) (`roles.prompts`) |
| Interactive relays (an outer session that spawns the roles) | slicer: each role runs as a native subagent or a headless session with the contract's brief, and a spawned orchestrator is a general-purpose agent briefed with `slicer ai relay-orchestrator`, never an installed agent type | `slicer ai relay` Setup (`role_models`, `orchestrator`) |

## The contract

ork implements slicer's relay contract in Go: the outer session's Setup and
Order, and the orchestrator's rules. Its role prompts are ork's own text,
seeded from contract v11 (`roles.prompt-seed`) and now written against v13.
Two things keep them in line
(`boundary.contract`):

1. ork accepts exactly v12 and v13 (`boundary.contract-set`, adj 470, which
   supersedes adj 326; v11 is dropped on 2026-11-18). `ork doctor` and the engine check the contract with `--root`,
   respecting the project's pin, before a run starts. A project's pin lives in
   its own slicer config (`relay_contract`), never in ork's `projects.json`.
   ork sets and checks it through slicer: `ork projects pin NAME --relay N`
   runs `slicer config relay_contract N`, and `ork projects unpin NAME` clears
   it (`boundary.contract-pin`, adj 97). *Proposed:* ork also sets and checks
   the project's adj pin through adj (`adj contract --help`). `ork projects pin
   NAME --adj M` writes it, and `ork projects unpin NAME` clears the slicer pin
   and the adj pin together when the project has adj on (`--adj` clears only
   the adj pin). Doctor and the engine check the pin, and the version adj
   speaks, before a run starts. The pin lives in the project's adj config,
   never in `projects.json`.
2. ork reads `slicer ai relay --json` and validates its finding kinds,
   conformance keys, ledger roles, gate criteria and verdicts, and outcomes.
   The run keeps its contract version, ledger role names and gate criteria.
   The conformance keys include `role_fallback` and `blocker_wait`, and
   `roles[]` includes the `gate` entry (both since v11); ork decodes the
   `stop[]` keys without requiring them. v12 adds the `tool_feedback` key,
   which ork requires from v12 on. v13 adds the non-empty `finish_runner`
   conformance entry, which ork requires from v13 on. On v13, ork runs the
   closing note and the finish step itself (`slicer note`, then `slicer done`
   or `slicer handoff`) for a plain run, with no implementer round (S384, adj
   407 `engine.finish-runner`, adj 471). A split run, a sliver and a run on v12
   keep the implementer's finish round (adj 500, `engine.finish-scope`).
   Tool feedback is advisory and ork
   owns nothing of it beyond reading the lines from role reports and keeping
   up to 3 in the run record (`relay.tool-feedback`, adj 325); it is no
   finding and no gate input. Before S2098, ork filed the entries of
   the safe kinds, `friction` and `deterministic-check`, as unscored slices
   through slicer, without a confirmation (S387; adj 410 `feedback.auto-file`,
   411 `feedback.safe-kinds`, 412 `feedback.target`, 413 `feedback.when`, 414
   `feedback.dedupe`; adj 1315 to 1323 supersede them). S2098 replaces that with
   staging, below. The slice record stays slicer's; a `feature` entry was only
   kept. ork retires likely duplicate tool-feedback slices into a keeper,
   and notes on the keeper what it absorbed, only when the owner confirms a
   group with `ork feedback consolidate P --apply KEEPER` (S1823; adj 1226
   `feedback.consolidate-confirm`). *Proposed* (S722; adj 767, 768): ork also
   prints the shared entry definition, with `ork ai feedback`. That text defines
   the entry for ork, slicer and adj and does not change the contract. slicer's
   and adj's
   adoption of it are their own slices (slicer s493, adjudicate S57), not
   ork's. *Proposed* (S723; adj 771): ork also files an owner's or an
   orchestrator's entry from `ork feedback` through the same pipeline as a
   role's, so the filing rules above apply to it as well. *Proposed* (S726;
   adj 778, 779, 780): ork also reads slicer's feedback log through
   `slicer feedback --json` and asks the owner, in an adj question, to file
   or drop each entry that adj does not hold yet. ork does not write the log
   and does not read its file. slicer's adoption of the shared entry (slicer
   s493) stays its own slice.

   *S2098, decided by adj 1315 to 1325:* ork stages every entry, from a
   role's report, from `ork feedback` and from slicer's feedback log, in one
   feedback inbox in ork's state directory, and writes no repository for it.
   Only the owner publishes: `ork feedback accept KEY` adds the item to the
   entry's registered project as one commit and one push, after a y answer.
   Staging replaces the unconfirmed filing and the adj question that the rules
   above describe. The owner answered on 2026-12-20 that adj 1315 to 1323
   supersede adj 410 to 414 and 778 to 780.

Where ork's model differs from the contract, because there is no
orchestrator agent and ork plays both the outer session and the
orchestrator, ork documents the difference in design.md. ork does not
change the contract by itself.

## Interfaces ork uses

*Proposed (S249):* on the owner's request ork runs `slicer init`,
`slicer relay-roles init --render` or `adj init`; it never passes `--force`.

- **slicer CLI**, with `--json` (and `--lean`). Branch on the exit code (0
  ok, 1 failed check, 2 usage or empty queue, 3 internal or state error,
  including `locked`) and on `error.code`, never on message text (`EXITS`
  in `ai.py`). For refreshes, `slicer status -r` and
  `slicer log --since T --json` exist.
- **adj CLI**, with `--json`, one call per registered project. Nothing ork
  v1 needs is unreleased in adj 0.1.0.
- **Vendor CLIs:** `claude`, `codex`, `grok`, headless, with their own
  logins. The local identities `claude-local`, `codex-local` and `grok-local`
  run executable launchers of the same names on PATH through those adapters.
  The owner maintains the launchers outside ork. They own local endpoint,
  credentials and CLI configuration; ork never reads their contents or
  touches credentials. Matrix Agent values select the launcher. No local
  endpoint, key or model configuration belongs in `projects.json`.
- **git**, through `git -C <path>`, never by changing directory.

## Hard rules

- Read and change slicer state only through the `slicer` CLI. Never open,
  search, parse or edit `.slicer/` (`TRACKING_RULE` in `ai.py`;
  `adjudicate/AGENTS.md:455-456`).
- Read and change decisions only through `adj`. Never edit `decisions/` by
  hand.
- `adj decide` runs only on an explicit owner action, as the owner, for
  example when the owner answers a question inside a slice
  (`owner.questions`) or confirms an open record with `ork adj answer`.
  The latter always prompts and has no `--yes`. No role triggers it. The one
  automatic exception is the project setting `auto_answer_routine` (S2142, adj
  1410): ork then decides a question that a role marks `Routine: yes` and whose
  key is outside the major areas, and a spec draft whose questions are all
  routine, as `ork-autopilot` under the owner's standing delegation. ork never
  rejects, supersedes or withdraws a record.
  *Proposed* exception (S388, adj 416 `feedback.who-answers`): a
  `tool-feedback.*` question may also be decided by the relay-session
  orchestrator as the owner's delegate, with `--by` the owner and a `--why`
  that cites the session. It is the delegate's own `adj decide`; apart from the
  `auto_answer_routine` exception above, no role and no automatic ork step runs
  `adj decide`, and ork only reads the decision and files the slice.
- Slice result commits go on slice branches, only after the owner approves
  the slice (`git.commit`).
  In handoff mode, landing also commits the `.slicer` change on the base
  branch as `ID done` (`internal/engine/land.go:89-102`).
  *Proposed (S254):* before the merge-in, landing also commits the project's
  uncommitted tracking files on the base branch as `Tracking edits on main
  before landing ID`, only the files the slice branch also changes and only
  when no other overlapping file is dirty. These are edits ork did not make
  for this slice (owner filings, ork's own spec answers). The commit is by
  name, never touches `.slicer/config.json` or `.slicer/relay-roles.json`, and
  ork still never opens or edits `.slicer/` itself. Owner decision
  2026-11-07, recorded as adj 193 (`landing.tracking-commit`, option
  `commit-tracking`, decided 2026-11-08).
  *Proposed (S405; adj 453, adj 461, adj 462):* `ork tracking commit P` is a further ork
  commit on the base branch, and it runs only on an explicit owner or
  orchestrator command. It commits the project's uncommitted tracking files:
  `.slicer/` without `config.json` and `relay-roles.json`, and the files in
  the adj store folder that `.adjudicate.json` names. It commits by literal
  path (the same `commitTracking` step), takes no message (the subject is
  built from the slice IDs and adj numbers in the paths, consecutive runs as
  ranges), and refuses, committing
  nothing, when another path is staged, when the main checkout is not on the
  base branch (`--base`, default `main`; nothing is stored) or when there is
  nothing to commit. It never writes the files; filing and deciding stay with
  `slicer` and `adj`. The autopilot's spec-ahead step (S2057, adj 1296) also
  commits, when `wake_commit` is on: each slice it drafts is committed on main
  right after the draft is applied, and with it off it commits nothing.
  `ork wave spec-ahead` and an owner's draft approval do not commit.
  Confirmed cleanup may run `git worktree remove` then
  `git branch -d` for a merged run (`git.cleanup-key`).

  *Decided (S1821; adj 1158, 1220, 1236, 1237):* `ork refile P` may move the main
  checkout to origin after an ID clash, with the old main kept on a backup
  branch. It re-files only the local-only slices and open adj asks, under fresh
  IDs, through `slicer` and `adj`; ork commits only the tracking files they
  leave. It never runs `adj decide`: it refuses, changing nothing, on a
  local-only adj record that is not open, on a local commit that changes a file
  that is not tracking, and on a local edit to an existing slice or record other
  than an added note. A relay wake re-files only when the project's
  `wake_refile` switch is on, which is off by default.

  Landing fast-forwards the base branch after merging it into the slice
  branch and re-checking if it moved. ork runs `slicer land`, pushes when
  the project allows it, and cleans up
  (`landing.in-ork`). ork does not tag. The *proposed* GitHub Actions release
  workflow reacts to the owner's pushed `v*` tag; it tests, builds archives
  and publishes release assets. A manual dispatch keeps artifacts without
  creating or editing a release.
- Act only on runs that ork launched. Relays started elsewhere are
  view-only (`dash.external-runs`), with one exception: ork may end a
  stale ledger run after a y/N confirm (`dash.external-runs-end`, adj 174).
