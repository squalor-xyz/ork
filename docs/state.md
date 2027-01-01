# State

The files ork owns. Everything else is read live from slicer, adj and git
(`state.files`). File names and fields are *proposed*. State records are JSON
(`state.format`); the optional relay report page is HTML. ork keeps the latest 100 finished runs
(`state.runs-retention`), and every finished run updated in the last 8 days (adj 1050).

The first retention pass after a run lands removes its `tmp/` along with its
role temp root (adj 1056). `ork prune --older-than DURATION [--dry-run]`
removes both temporary roots of committed or stopped runs last updated before
the cutoff, while keeping run records, reports and logs. The duration is a
whole number of days such as `14d` or a Go duration such as `36h`. The command
prints the bytes per run and a total; dry-run lists them without removing files.

## What ork owns

| Data | File |
|---|---|
| Project registry and per-project settings, created on the first add | `~/.config/ork/projects.json` |
| Saved waves (S215, *proposed*): a name and item ids for each project, mode 0600 | `~/.config/ork/waves.json` |
| UI preferences, free-form until v1 | `~/.config/ork/ui.json` |
| Daemon socket and pidfile (the pidfile is locked while a daemon lives) | `~/.local/state/ork/ork.sock`, `ork.pid` |
| *Proposed (S1641):* the PATH of the last `ork daemon restart`, mode 0600, which every daemon start uses (an auto-start, a stop and no restart leave it as it was); a restart keeps the existing saved folders the shell lacks unless `--drop-path` is given (S2213, adj 1463) | `~/.local/state/ork/daemon-path` |
| One record per slice run | `~/.local/state/ork/runs/<run>/run.json` |
| Role reports; `roles[].report` keeps the name, read on demand by `run.report` (S176, *proposed*) and printed by `ork show RUN NAME` (S297, *proposed*); an implementer may print a report its slice names with this command, without reading the state directory directly (adj 488) | `~/.local/state/ork/runs/<run>/<role>-<round>.md` or `<role>-<round>-attempt-<attempt>.md` |
| *Proposed (S1218):* the exit log of an implementer or part round that did not exit ok, mode 0600: the redacted last 4,096 bytes of the vendor's stderr, then its stream tail (the agent messages, for codex and codex-local, S1732); `roles[].exit_log` keeps the name, read on demand by `run.report` and printed by `ork show RUN NAME`. *Proposed (S2137):* a codex-local round flagged as a no-output stall also keeps here the redacted last 256 KiB of its raw `--json` event stream, after a `--- raw events (S2137) ---` header. An exit log is read up to 512 KiB (adj 1426). | `~/.local/state/ork/runs/<run>/<role>-<round>-exit.txt` or `<role>-<round>-attempt-<attempt>-exit.txt` |
| Check output per round (S04); `checks[].log` keeps the name, read on demand by `run.report` and printed by `ork show RUN NAME` (S297, *proposed*) | `~/.local/state/ork/runs/<run>/checks-<round>.log`, and `land-checks-<round>.log` for the landing re-check |
| A role's run assets (S04), including the local system prompt and Codex Go cache | `~/.local/state/ork/runs/<run>/tmp/<role>-<round>/` |
| A slice-run role's process `TMPDIR` (S437, adj 491), with read-only (0444) copies of the slice's cited files, and of the files under a cited directory, under `cited/` (S1593, adj 1079; S1423), mode 0700, removed, with the run's `refs` copies, by the first retention pass after the run is landed (S1568, adj 1056) | `~/.local/state/ork/t/<run-key>/<round-key>/` |
| A claude-local role's progress note (S361, adj 347) | `~/.local/state/ork/runs/<run>/tmp/progress-<role>.md` |
| A claude-local role's read log (S371, S864, *proposed*): one line per allowed Read (`path:start-end`) or Grep (`pattern in path`), appended by the approval point; a retry keeps earlier logs | `~/.local/state/ork/runs/<run>/tmp/readlog-<role>-<round>.txt` for attempt 1; `readlog-<role>-<round>-attempt-<n>.txt` after |
| The UI pass's renders (S121, *proposed*): `VIEW-80x24.txt`, `VIEW-120x40.txt`, `VIEW-ascii.txt` | `~/.local/state/ork/runs/<run>/tmp/ui-<round>/renders/` |
| A spec check's identity, report and temp directory, plus owner answers tied to the spec fingerprint until run start or a spec change (S143); role verdicts live in daemon memory | `~/.local/state/ork/spec-checks/<project-key>/<item-key>/` |
| Fixture candidates: raw output of every non-ok vendor round or round with denials, mode 0600 | `~/.local/state/ork/fixtures/<vendor>/` |
| The owner's vendor marks (S299, *proposed*), mode 0600 | `~/.local/state/ork/vendors-out.json` |
| *Proposed (S1618):* the ids of the runs the autopilot retried once (adj 1086), a JSON list, mode 0600, replaced through a temporary file and rename; an id whose run is gone is dropped at the next write | `~/.local/state/ork/auto-retried.json` |
| The autopilot pass times only (adj 1461): a JSON object with `ended`, when the last completed pass ended, and `projects`, each project's last pass time, mode 0600, replaced through a temporary file and rename; no result of a pass is stored | `~/.local/state/ork/auto-passed.json` |
| The decided draft question each item was last redrafted from by the autopilot (S1954, adj 1229), a JSON list of `project`, `item` and `adj`, mode 0600, replaced through a temporary file and rename; written when a redraft starts and dropped when the redraft stopped by the cap or a move of main; a decision applied from the saved draft with no redraft is recorded here too (S2227) | `~/.local/state/ork/auto-redrafted.json` |
| *Proposed (S1985):* the notices the autopilot has sent for owner questions and the local date of the last morning summary, a JSON object with `sent` and `summary`, mode 0600, written through a temporary file and rename when one of them changes | `~/.local/state/ork/auto-questions.json` |
| *Proposed (S2098):* the feedback inbox, a JSON object with each tool feedback entry's key, tool, kind, proposal, project, title, sources and publish state (staged, dropped or published, with the item id or the last publish error), mode 0600, replaced through a temporary file and rename; written when an entry is staged, merged, dropped or accepted | `~/.local/state/ork/feedback-inbox.json` |
| *Proposed (S2098):* the temporary worktree of a feedback publish, which is removed when the publish ends; the directory holds the Why outline of each item the publish adds, which is removed when the publish ends | `~/.local/state/ork/publish/<hash>/` |
| *Proposed (S2227, adj 1490):* the draft of an item that waits for an owner answer, its spec fingerprint, Owner needed text, sections, applied marks, size, effort and the answers recorded so far, as JSON, written through a temporary file and rename while the draft has an open question, and removed when it has none or when a new draft replaces it or fails | `~/.local/state/ork/spec-checks/<project-key>/<item-key>/draft/draft.json` |
| *Proposed (S1986):* the spec fingerprint of the draft whose owner question the autopilot could not file, per item (a project with no adj, or with `file_answers` off), a JSON list of `project`, `item` and `spec`, mode 0600, replaced through a temporary file and rename; written when such a question is asked and dropped when a draft of the item has no question, after an answer or an autopilot pass | `~/.local/state/ork/auto-asked.json` |
| The session handoff snapshot as JSON and markdown, and the stored tick prompt (S1585, adj 1061, adj 1073, *proposed*), mode 0600; written by `ork handoff save` and by the daemon on each run state change, and kept until the next save | `~/.local/state/ork/handoff/handoff.json`, `handoff.md`, `prompt.md` |
| The session notes (S1620, adj 1080, *proposed*), mode 0600: the open notes of every project and the next note id; written by `ork handoff note add` and `done`, and a done note is removed | `~/.local/state/ork/handoff/notes.json` |
| The copy of the handoff markdown (S1585, adj 1061, *proposed*), mode 0600, replaced by each save | `.scratch/handoff-latest.md` in the checkout ork runs from when that directory exists, or `handoff-latest.md` in the `--scratch` directory |

| Relay report display files | File |
|---|---|
| Relay report data and optional self-contained HTML page (S839; adj 827-831), mode 0600, each replaced through a temporary file and rename | `~/.local/state/ork/reports/<project-key>/relay-report.json`, `relay-report.html` |
| The pages `ork dashboard publish` builds and the list of them (S1589; adj 1063, adj 1072), `publish.json` at mode 0600, replaced through a temporary file and rename, or `--out DIR` | `~/.local/state/ork/reports/publish/`: `all/`, `projects/<name>/`, `publish.json` |

ork honors `XDG_CONFIG_HOME` and `XDG_STATE_HOME`. Nothing is written
inside a project except what git and slicer write for a slice: the
worktree, the branch, the commit, and the ledger and notes through slicer
commands. *Proposed (S254):* the one other git write is the landing's commit
of the project's uncommitted tracking files on the base branch (see
`docs/boundaries.md`).

The report key is SHA-256 of the registered project name, using the same
identity hashing as spec-check files. `ork dashboard --project NAME --html`
writes the report there, and with `--out DIR` an explicit copy outside the
default state directory; it replaced `ork stats --report` (S1103, adj 927).
Report files hold display rows from slicer CLI output, not a second relay
ledger.

`ork dashboard --project NAME` (S859; `ork stats --serve` until S1103) writes
no file: it keeps the page in memory.

*Proposed (S1101; adj 932):* `ork dashboard --html` writes the all-projects
page as `~/.local/state/ork/reports/all/dashboard.json` and
`dashboard.html` (under `XDG_STATE_HOME` when set), mode 0600, each replaced
through a temporary file and rename. A project report key is 64 hexadecimal
characters, so `all` never names a project's directory. `--out DIR` writes
a copy there instead. The served `ork dashboard` writes no file.

The process temp path uses the first 16 hexadecimal characters of SHA-256
of the run id and of `<role-or-part-label>-<round>` for its two keys. With
the default state root on this host, it leaves room for test directories
and a Unix socket. A longer configured state root still consumes socket
path space. The run asset, UI render, progress-note and read-log paths do
not move. Checks outside a slice run retain their existing temp directory.

## projects.json

A missing registry is empty and valid. ork never seeds projects or writes
this file on startup (`registry.no-seed`, adj 157). The first successful
`ork projects add` or TUI add creates the config directory and this file.
`projects add --scan` and the TUI checklist (S302, *proposed*) add one entry
per ticked project through the same call, named after its folder. A path or
name that is already registered is never sent.


```json
{
  "version": 3,
  "global_cap": 2,
  "local_slot_cap": 2,
  "daemon_idle_minutes": 10,
  "owner": "Jon Robbins",
  "file_answers": false,
  "projects": [
    {
      "name": "DataBall",
      "bell": false,
      "path": "/Users/jon/code/squalor-xyz/DataBall",
      "adj": false,
      "cap": 2,
      "worktree_pattern": ".worktrees/{id}",
      "branch_pattern": "{id}",
      "check_command": "dotnet test",
      "round_check_command": "dotnet test --filter Category=Fast",
      "check_minutes": 10,
      "environment_lines": ["zsh on darwin; no timeout command", "..."],
      "budgets": {"minutes": 120, "tokens": 2000000},
      "permissions": {
        "implementer": ["Edit", "Write", "Bash(dotnet test*)", "Bash(slicer *)"],
        "reviewer": "read-only"
      },
      "vendor_env": {"codex": {"VENDOR_CODEX_NETWORK": "1"}},
      "push": true,
      "ui_doc": "docs/ui.md",
      "ui_pass_skills": ["tui-design", "frontend-design"],
      "spec_check_rows": ["r16", "r24"]
    }
  ]
}
```

Notes on the fields:
- `worktree_pattern` and `branch_pattern` accept `{id}` for the unchanged
  item id and `{id_lower}` (*proposed*, S124) for its lowercase form. For
  item `S78`, `.worktrees/{id_lower}` gives `.worktrees/s78` and
  `{id_lower}` gives branch `s78`. Other text keeps its case. The defaults
  remain `.worktrees/{id}` and `{id}`. A relative worktree path is resolved
  from the project directory; an absolute path is used as given, after
  cleaning. Before rolling back to an ork binary without S124, put the
  registry patterns back to `{id}`: an older ork leaves `{id_lower}` as
  literal text, and every item would plan the same worktree.
- `daemon_idle_minutes` is how long an idle daemon waits before it exits
  (`daemon.idle`). 0 or absent means 10. It is new in version 2.
- `owner` and `file_answers` (*proposed*, S314; owner decisions
  owner.name-source, owner.filing-default, owner.setting-store; adj 228, 229)
  are new in version 3. `owner` is the owner's name for adj: the daemon files
  the answers to spec questions under it when `ADJ_DECIDED_BY` is not set in
  the caller's environment (the variable wins). *Proposed (S355):* the answers
  to run questions are filed under it too. It is one line; absent means
  unset. `file_answers` is a boolean: absent means on, and ork writes it only
  as `false`, which turns that filing off, for run answers as well. `ork settings set --owner NAME` and
  `--file-answers on|off` write them. An ork without S314 refuses a version 3
  file with a version error.
- `check_command` is a fallback. ork prefers slicer's config key
  (`slicer config check_command --json --root PATH`, adj 32,
  `project.check-command`): a run, a resumed run, `run.plan` and `ork doctor`
  use slicer's value when it is set, and the registry's only when slicer's is
  empty (S246). The registry file is never written from slicer's value, and
  `ork projects set --check` still writes the registry. The `check_minutes` value sets
  the check command timeout (`internal/engine/states.go:198-202`).
  *Proposed* (S265, adj 191): with no effective check command (slicer's key
  and the registry's both empty, S246), `run.start` and `wave.start` refuse
  the start unless the call carries `allow_no_check` (`ork run` and `ork wave
  start --allow-no-check`), and `ork doctor` reports the missing command. A
  project whose only command is slicer's is not refused. Only an empty
  effective command leaves landing on `slicer check` alone.
- `contract_probe` (S353; adj 484, `land.contract-bump-guard`) is an optional
  read-only command run in the worktree after the landing re-check and before
  the fast-forward. Its first output line must be `Contract: relay vN` for a
  version ork accepts. Failure, timeout or an invalid line pauses in land;
  retry runs the probe again without spending a fix round. It uses the check
  runner and `check_minutes` (10 minutes when unset). Set or clear it with
  `ork projects set NAME --contract-probe CMD`; an empty value clears it. `slicer_check_command` (S1197, adj 979) is an optional command run in the worktree after the installed `slicer check` in every check; its output is logged beside that check for the reviewer and never decides it. Set it with `ork projects set NAME --slicer-check CMD`; an empty value clears it.
  An absent `contract_probe` skips the probe; an absent `slicer_check_command` runs nothing.
- `build_command` (*proposed*, S315; adj 231) is an optional shell command
  for an explicit self-host rebuild. `ork projects set NAME --build CMD`
  stores it; `--build ''` clears it. A started run does not read it, so it
  may be changed while runs are unfinished. It is omitted when empty.
  Older binaries reject this key because registry reads use strict keys.
  For ork, set `sh ./build-only-in-home-dir.sh`. The script builds into
  `~/.local/bin/ork`, outside the workspace, and does not restart the daemon.
- `auto_rebuild` (*proposed*, S431; adj 464) lets the daemon of a self-host
  project rebuild and restart itself after a landing that leaves it behind
  main (`docs/design.md`, self-host rebuild). `ork projects set NAME
  --auto-rebuild on|off` sets it. It is off, and omitted, unless on. `on` needs
  a non-empty `build_command` and a self-host project. A started run does not
  read it, so it may be changed while runs are unfinished. Older binaries reject
  this key because registry reads use strict keys.
- `round_check_command` (*proposed*, S285; owner decisions 2026-11-09, adj 252
  to 254) is an optional faster command for the
  checks after implementer rounds. `check_command` stays the full command: it
  runs in the landing re-check, and, when this key is set and differs from it,
  after a green round check, before review or the gate. Unset (or equal) means
  `check_command` runs everywhere, and nothing changes. `ork projects set NAME
  --round-check CMD` sets it and is refused with `bad_params` only while the
  project would have no `check_command` after the call, so it needs no
  `--check` in the same call once `check_command` is saved (and clearing
  `check_command` is refused while this key is set); an empty value clears
  it. A started run reads it, so the call is refused while the project has
  unfinished runs. An older ork refuses a registry with this key because
  `Load` uses strict keys.
- `no_verify_check` (*proposed*, S295; owner decision 2026-11-10) is `true`
  when the check commands were stored with `ork projects set NAME --check CMD
  --no-verify`. ork then skips the static check of the commands (the first
  word resolves, the named files exist) at run setup, in the implement step
  and in the plan. Absent means `false`. Setting `check_command` or
  `round_check_command` without `--no-verify` clears it; `projects set` calls
  that set neither leave it. A started run reads it, so it changes only with
  the check commands. An older ork refuses a registry with this key because
  `Load` uses strict keys.
- `notify_command` (*proposed*, S311) stores the per-project notification
  command. `ork projects set NAME --notify CMD` sets it; an empty value
  removes the key. A notify-only change is allowed with unfinished runs
  (adj 279). `ork projects list` and `ork doctor` display it; doctor warns
  when it cannot resolve to an executable. The whole string is one executable
  name or path, spaces included, with no arguments or implicit shell (adj
  358). Relative paths resolve in the project directory; plain names use
  the daemon's PATH. The events are `question`, `awaiting-approval`, `paused`,
  `stopped` and `landed`. For the autopilot (*proposed*, S1985) they add
  `auto-question`, `auto-summary` and `auto-failure`. A `question` of an
  autopilot project waits until a pass finds work stalled. Like `ork wait`,
  `failed` waits for a ledger read (owner decision 2026-11-15,
  notify.failed-event).
- `permissions` is the per-role allowlist (`launch.permissions`). Its exact
  syntax per vendor waits on the vendor spike (design.md). *Proposed* (S265):
  `ork projects set NAME --preset go|python` writes the language's full
  implementer list as plain patterns, with `Bash(<check command>*)` for the
  check command saved in the same call, so the registry format does not change
  and an older ork reads it. A later change of the check command does not
  update the list; `ork doctor` warns when the list lacks a pattern for the
  command.
  Preset changes do not rewrite stored lists. To pick up the git ls-files,
  git mv, git rm and non-recursive rm entries (adj 478), run
  `ork projects set NAME --preset go|python` again, or add individual
  patterns with `--allow implementer=PATTERN` (adj 190).
  For claude-local, and for a cloud Claude write role (S345, owner answer
  `launch.cloud-remove-paths`), ork checks this resolved list at every tool call through
  the daemon's `tool.approve` request. A cloud role's check denies outside
  paths, a recursive rm, a removal it cannot check, and, for both kinds of role, a Grep with no path or with the worktree root as its path unless its glob is `!**/{.slicer,decisions}/**` (adj 1470) and an `rg` call that no allowlist entry grants, whose denial directs the role to the Grep tool (S1847, adj 457), never asks the owner,
  and defers every other call to the CLI's own allowlist: the hook prints no
  decision and no denial is counted (`launch.cloud-hook-scope`,
  `launch.cloud-hook-passthrough`).
  The request carries the attempt session
  id, hook tool input and a deadline; it cannot supply the policy. The
  session and pending permission questions live only in daemon memory and
  are removed when the role attempt ends. They add no `run.json` fields.
  Snapshots show an active permission question as `pending: "permission"`,
  with `question` and `wait`, while retaining the run's current state.
  The question appears under Needs you and in the run pane. An answer of
  `allow` or `deny` replies to this call without pausing or resuming a role.
  A hook denial joins the role's existing `denied_commands` and `denials`
  when the round ends, with the same bounded detail and secret exposure
  limits as vendor denials. Vendor copies are not counted a second time.
  Before a run exists, a local spec check binds the attempt to its project
  and checked item ids. `spec.permission` polls that scope, returning
  `{id,question}` or an empty object. Supplying the same scope plus `id` and
  `text` (`allow` or `deny`) answers that live call. The method does not take
  `specMu` or record a spec decision. The Roadmap and Waves spec-check sitting
  uses it while the check is pending; stale call ids are refused. These
  questions are also memory-only. Assigned temp directories and exact report
  paths are policy exceptions, not additional allowlist entries.
- `push` (*proposed*, S119, adj 162) says ork runs `git push` in the main
  checkout after it lands a slice there. Absent or `false` means ork never
  pushes (the example turns it on). ork writes it only when the owner runs
  `ork projects set NAME --push on|off` (below); the owner can also edit the
  file (docs/manual-steps.md). An older ork refuses a registry with `push`
  because `Load` uses strict keys.

- `wake_commit` (S803, adj 806, decided) says `ork wait --wake` commits
  tracking files before the wait and again after it, and on an autopilot pass
  (S1594, proposed) the daemon commits them too. Absent means off, the same
  as `push`. A started run does not read it. An older ork refuses the key
  because `Load` uses strict keys.

- `file_later` (S809, adj 808, decided) says `ork wait --wake` files every
  open later finding as a slice, through `run.file`, before the wait and
  again after it, and on an autopilot pass (S1594, proposed) the daemon files
  them too. Absent means off, the same as `push` and `wake_commit`.
  A started run does not read it, so it may change while runs are unfinished.
  With it off, the owner files them with `ork file RUN N` or the run pane.
  An older ork refuses the key because `Load` uses strict keys.

- `wake_refile` (S1821, adj 1220, decided) says a relay wake re-files a main
  that clashes with origin, as `ork refile P` does, after the tracking commit
  and before the push. Absent means off, the same as `file_later`. With it off
  the wake only reports the clash, in its `refile` step (state `clash`, with a
  warning that names `ork refile`). No run reads it, so it may change while
  runs are unfinished.

- `auto_land` (*proposed*, S331; owner decision 2026-11-11, adj 281) says ork
  approves a run whose gate passes with no open owner finding, no change answer
  without a fix round (S1881) and a green
  check, and lands it with no `ork approve` call. Absent means on, for every
  project; `false` is the owner's opt-out, written only by `ork projects set
  NAME --auto-land on|off` (`on` stores `true`) or by editing the file. A
  started run reads it at its gate, so the call is refused while the project
  has unfinished runs. At landing ork adds the run's checks marked `later` to
  `human-checks-todo.md` at the project's path (in the project's repository,
  not in ork's state) and commits it with the landing's tracking commit
  (design.md, Engine). An older ork refuses a registry with `auto_land`
  because `Load` uses strict keys.

- `auto_answer` (S1899; adj 1270) says ork answers a routine owner question that
  recommends a keep option, as design.md's Structured questions describes. Absent
  means off. `ork projects set NAME --auto-answer on|off` writes it (`on` stores
  `true`). A started run reads it when a role's report asks the owner a question, so the call is refused
  while the project has unfinished runs. An older ork refuses a registry with
  `auto_answer` because `Load` uses strict keys.

- `auto_answer_routine` (S2142; adj 1410) says ork answers a question a role marks
  routine under the owner's standing delegation, as design.md's Structured questions
  describes. Absent means off. `ork projects set NAME --auto-answer-routine on|off`
  writes it (`on` stores `true`). A started run reads it when a role's report asks the
  owner a question, so the call is refused while the project has unfinished runs. An
  older ork refuses a registry with `auto_answer_routine` because `Load` uses strict keys.

- `auto` (*proposed*, S1594; adj 1069, adj 1070) says the project is on the
  autopilot allowlist: the daemon runs its wake steps every 10 minutes and
  does not idle-exit. Absent means off. The owner sets it with `ork auto
  on|off PROJECT` or by editing the file. A started run does not read it, so
  it may change while runs are unfinished. An older ork refuses a registry
  with `auto` because `Load` uses strict keys.

- `spec_ahead_buffer` (S1898; adj 1175) is the number of ready slices the
  autopilot keeps specced ahead (the spec-ahead step, design.md, Autopilot
  pass). Absent or 0 means 8. The owner sets it with `ork projects set NAME
  --spec-ahead-buffer N` (0 clears it) or by editing the file. No run reads
  it, so it may change while runs are unfinished. An older ork refuses a
  registry with `spec_ahead_buffer` because `Load` uses strict keys.

- `local_trial` (S2211; adj 1458, adj 1459) is a counted local size trial:
  `size` (S, M or L), `runs` and `set_at`. The next `runs` well-specified
  slices of `size` with effort 1 or 2 and a Files path go to the local
  implementer whole, without carving, and each such run record carries a
  `local_trial` mark with the size; runs left are counted from those records.
  The owner sets it with `ork projects set NAME --local-trial SIZE:N` (an
  empty value clears it). A plan reads it, but only at plan time, so it may
  change while runs are unfinished. An older ork refuses a registry with
  `local_trial` because `Load` uses strict keys.

- `matrix_unpinned`, `matrix_mark` and `matrix_drifted` (S2210; adj 1455, adj
  1457) keep a project's role matrix in step with ork's. Absent `matrix_unpinned`
  means pinned. `ork roles matrix unpin` sets it and `pin` clears it. The sync
  stores `matrix_mark`, the digest of the project's rows that came from ork, and
  sets `matrix_drifted` when those rows were edited here. A pin change clears
  both. An older ork refuses a registry with these keys because `Load` uses
  strict keys.

- `ui_doc` (*proposed*, S136, owner decision 2026-10-27) is the path of the
  project's UI design doc, relative to the project (the example uses
  `docs/ui.md`). The UI pass's brief names it, so the pass judges the screens
  against that project's own design and not ork's. Absent means the brief
  tells the UI pass to find the project's own UI docs. The owner sets it with
  `ork projects set NAME --ui-doc PATH` or by editing the file. An older ork
  refuses a registry with `ui_doc` because `Load` uses strict keys.

- `help_command` (S1090; adj 918 and 923, decided) is the project's own CLI
  command prefix, run from the project root, for example
  `PYTHONPATH=src python3 -m slicer`. A `claude` or `claude-local` spec check
  may run `CMD --help` and `CMD SUBCOMMAND --help`, with `--help` last,
  to confirm cited flags. Empty or absent grants nothing extra. Set it with
  `ork projects set NAME --help-command CMD`; an empty value clears it.
  Unfinished runs prevent changes. The prefix cannot contain shell operators,
  quotes, NUL, CR, LF, tabs, parentheses, backslashes, commas, asterisks,
  edge whitespace or `--help`. The wildcard grant admits any arguments before
  the final `--help`, so set it only for a CLI whose help exits before running
  a subcommand. An older ork refuses a registry with `help_command` because
  `Load` uses strict keys.

- `report_artifact` (adj 1072, decided) is the slug of the artifact that
  holds the project's published relay report; `ork dashboard publish` lists it
  ([dashboard.md](dashboard.md)). Set it with
  `ork projects set NAME --report-artifact SLUG`; an empty value clears it.
  *Proposed (S1589):* it has the form of `dashboard_artifact`, and no run
  reads it, so a call that sets it is allowed while runs are unfinished. An
  older ork refuses a registry with `report_artifact` because `Load` uses
  strict keys.

- `ui_pass_skills` (*proposed*, S209, adj 171) is an optional JSON array
  of skill names. Only a UI pass whose vendor is `claude` or `claude-local`
  gets a brief line
  advising it to load these skills. A `codex` UI pass never gets the line;
  an absent or empty list adds no line. The base UI prompt stays neutral.
  ork never checks that the skills exist and never reads vendor files.
  Set the whole list with `ork projects set NAME --ui-pass-skills a,b`;
  `--ui-pass-skills ""` clears it. The CLI trims whitespace around each
  comma-separated name; `a, b` stores `["a","b"]`. The shared validator
  refuses blank names, commas, leading or trailing whitespace, NUL, CR and
  LF in wire calls and on registry load and save. Errors quote the bad name;
  blank-name errors give the item's position, counted from 1.
  An older ork refuses this key because `Load` uses strict keys.

- `reviewer_scripts` (*proposed*, S1123, adj 1266) is an optional JSON array of project script paths that a claude or claude-local reviewer or gate may run as `python3 -I -B WORKTREE/SCRIPT`, alone or with any arguments. On claude-local the approval hook still denies an argument that is absolute or has `..` and names a path outside the worktree and its permitted directories (`internal/agent/claude/pretool.go`). No other role gets them, and no other Python command. Each item is a clean relative path to a file inside the project, with no white space, control character, quote, backslash, comma, parenthesis, bracket, brace, `*`, `?`, `~`, `#`, `!`, `$`, backtick or shell operator, and no item appears twice. ork does not check that the file exists. Set the whole list with `ork projects set NAME --reviewer-scripts a.py,b/c.py`; `--reviewer-scripts ""` clears it. The CLI trims whitespace around each item. Load and save refuse a bad list, and the daemon refuses it as `bad_params` that names the field. A started run reads this key, so a call that sets it is refused while the project has unfinished runs. An older ork refuses this key because `Load` uses strict keys.

- `spec_check_rows` (*proposed*, S258, owner decision 2026-11-07) is an
  optional ordered JSON array of matrix row ids (`r16`, `r24`). The spec
  check runs on the first listed row that has an adapter; the next listed row
  is its fallback. Every listed row, and every row a `Spec check row (rNN)`
  rule names, stays out of a run's reviewer and gate chains, and
  `roles.matrix` labels each one `Spec check row`. Absent or empty means ork
  uses every row that a `Spec check row (rNN)` rule names, in rule order: the
  first runs and each next one is its fallback (owner decision 2026-11-07).
  With neither, or when none of the rows is a reviewer row with an adapter,
  the spec check is refused with the `no_spec_check_row` code and a message
  that gives the fix command with a real candidate row, the reviewer rows with
  an adapter, and the chain warning. Spec drafting and carving have no such
  setting: a `Spec draft row (rNN)` rule names their row (*proposed*, S2229,
  adj 1484), and with no rule they use the rows above; a named draft row that
  cannot run is refused with `no_spec_check_row` or `refused` and a message
  that says "spec draft row"; the `no_spec_check_row` message names the rule
  to change, with no fallback to a spec check row. The draft and carve rows
  also stay out of a run's reviewer and gate chains. The `spec_check_rows`
  list replaces the previous list; set
  it with `ork projects set NAME --spec-check-rows r16,r24`;
  `--spec-check-rows ""` clears it. Each item must be `r` and digits, and a
  row is not listed twice (wire calls and registry load and save refuse
  otherwise). ork does not check that a row exists; the matrix is slicer's and
  ork never edits it. An older ork refuses this key because `Load` uses
  strict keys.
- `bell` (*proposed*, S100) is an optional JSON boolean per project.
  Absent or `true` means on; `false` silences every bell for that project.
  Counts and sidebar badges still update. The TUI reads it at start; restart
  ork after changing it. An older ork refuses this key because `Load`
  uses strict keys. `ork projects set NAME --bell on|off` (*proposed*, S224)
  writes it: `on` stores `true` and `off` stores `false`. It is allowed while
  the project has unfinished runs (owner decision 2026-11-11), because a
  started run does not read it. `muted` (S1204, *proposed*) is a boolean, absent
  when off; `ork projects set NAME --mute on|off` writes it, also while runs are
  unfinished. A muted project's asks stay open and are left out of
  `ork status`, the web dashboard (adj 1161) and the TUI's Needs you list (adj 1162).
- `ork projects set` (*proposed*, S161, owner decision 2026-10-27) is the only
  way ork writes the optional per-project fields. It changes `push`, `bell` (S224), `ui_doc`,
  `ui_pass_skills`, `reviewer_scripts` (S1123), `spec_check_rows` (S258), `worktree_pattern`, `branch_pattern`, `check_command`, `contract_probe` (S353), `slicer_check_command` (S1197), `build_command` (S315), `round_check_command` (S285), `no_verify_check` (S295, with `--no-verify`), `check_minutes`,
  `cap`, `budgets.minutes`, `budgets.tokens` and, since S174 (*proposed*,
  owner decision 2026-10-29), `environment_lines`, `permissions` and
  `vendor_env`, and leaves every other key as it was (`name`, `path` and
  `adj` are set by `projects add`; *proposed (S249)*, `projects setup`
  also sets `adj`: `adj-init` enables it only after `adj init` succeeds,
  and `adj-off` disables it without changing adj's files. Both save under
  the registry and runs locks and refuse unfinished runs.
  `global_cap`, `local_slot_cap` (S2138; adj 1342), `daemon_idle_minutes`,
  `owner`, `file_answers`, `dashboard_artifact` (S1589) and `vendor_out_minutes` (S1533, adj 1043) are file-level and belong to `ork settings set`,
  below). The daemon validates
  each value, refuses while the project has unfinished runs, and saves under
  its registry lock. *Proposed* (S265, owner answers 2026-11-03 and 2026-11-07):
  while runs are unfinished the daemon allows a call that sets only `cap`, `bell`,
  `budgets.minutes`, `budgets.tokens`, `worktree_pattern`, `branch_pattern`, `build_command`, `wake_commit`, `file_later`, `wake_refile`, `ref_bundle` (S1420) and `report_artifact` (S1589),
  fields that no started run reads for its own work (the cap is read at each admission, the
  budgets are copied into the run record at start, and the patterns are used
  only when a run is planned). S224 adds `bell` to that list: the TUI reads it
  at its start. It refuses any call that sets another field and
  names the refused fields as command line flags; a refused call saves nothing.
  A call that sets `cap` also starts the queued runs that now fit.
  A `ui_doc` must be a relative path inside the project (checked by name;
  symlinks are not resolved; it is stored cleaned; the file need not exist yet).
  A `ui_pass_skills` list replaces the whole list; an empty list clears it. A `reviewer_scripts` list does the same.
  A `spec_check_rows` list does the same.
  A pattern must hold `{id}` or `{id_lower}`. Numbers must not be negative. An empty string or 0 clears
  a field (zero means unset). The command is design.md's `projects set`.
- S174 (*proposed*) changes the three list and map fields without retyping
  what stays. `environment_lines` is replaced as a whole by the lines given;
  an empty list clears it. A line must hold text and be one line without a NUL
  byte. `permissions` changes one role at a time: the role's entry is set to
  the preset `read-only` or to the list of patterns given, or removed so the
  default applies; a null entry also removes a role key that ork does not know
  when the file holds it (a hand-edited typo), but setting an unknown role is
  refused. A pattern must not be blank or hold a NUL byte or a
  newline; the pattern syntax per vendor stays unchecked. The daemon resolves
  each changed role with the engine's rules, so an allowlist for a read-only
  role (reviewer, gate, architect, UI pass, spec check), a preset other than
  `read-only` and an unknown role are refused. *Proposed* (S265, adj 190,
  `cli.allow-adds`; reverses the S174 replace decision for `--allow` only):
  `--allow ROLE=PATTERN` adds to the role's list, starting from the effective
  list (the built-in default, with its check command entry, when the role has
  no entry), and skips a pattern already in it; `--replace-allow` makes the
  patterns of the call the role's whole list, as `--allow` did before. On the
  wire, `allow_add` adds, `permissions` replaces, and a call that names a role
  in both is `bad_params`; `implementer_preset` (`go` or `python`) sets the
  implementer's list first, so `allow_add` in the same call follows it. An
  implementer held to the `read-only` preset cannot gain patterns by adding.
  `vendor_env` changes one key at
  a time: a vendor name is `[a-z0-9_-]`, a key is a shell name
  (`[A-Za-z_][A-Za-z0-9_]*`), a value holds no NUL byte, and a vendor with no
  keys left is removed. A hand-edited file that holds values these checks
  refuse still loads: `Load` does not apply them.
  A `TMPDIR` key does not reach a Claude or Codex role: ork sets `TMPDIR` to
  the role's process temp directory (S271; slice runs use the short
  state-root path, S437, adj 491). `ref_bundle` (S1420, adj 1014) is replaced as a whole the same way: absolute clean paths of regular files with distinct base names, copied read-only (0444) under their base names into each run's refs dir when the run starts; *proposed:* a file that cannot be read then fails the launch. A started run does not copy it again and reads only its base names, for the Port modules not staged warning (S1221), so a call that sets it is allowed while runs are unfinished.
- `ork settings set` (*proposed*, S174, owner decision 2026-10-29) writes the
  file-level `global_cap`, `local_slot_cap` and `daemon_idle_minutes`; 0 clears one. Unlike
  `projects set` it is not refused while runs are unfinished: the cap is read
  for every admission and the idle minutes each time the idle clock arms.
  Raising the cap starts queued runs that now fit; lowering it never stops a
  running one. `ork settings show` prints the stored and the effective values
  (2 busy runs, 2 local rounds and 10 minutes when unset); `ork settings show KEY` prints one
  effective value, and `increase`/`decrease` step `global_cap` or
  `daemon_idle_minutes` through the same write (*proposed*, S1777). *Proposed (S314):* `--owner NAME`
  (empty clears it) and `--file-answers on|off` write `owner` and
  `file_answers`, and `show` prints both. Adj 1072 decided that
  `--dashboard-artifact SLUG` writes the file-level `dashboard_artifact`, the
  slug of the published all-projects page; *proposed (S1589):* a slug is 36
  characters, 8-4-4-4-12 lowercase hex digits and hyphens, an empty value
  clears it, `show` prints it, and an older ork refuses a registry with the
  key because `Load` uses strict keys. For adj 1043 (a longer out time for
  codex, configurable per vendor), `--vendor-out-minutes VENDOR=N` (repeatable)
  writes `vendor_out_minutes`, the minutes an automatic vendor-out mark lasts
  (60 by default, 120 for codex), 0 restores the default, an unknown vendor or a
  negative number is refused, and `show` prints the stored lengths and the
  effective length of every vendor name, the `-local` names included (S1533).
- `vendor_env` is not a place for secrets. `projects.json` is written at mode
  0600 (S192, adj 701); a file an older ork wrote at 0644 is tightened at its
  next save. ork never reads vendor credentials. Use `vendor_env` for switches
  such as `VENDOR_CODEX_NETWORK`. ork's text output and error messages name
  the keys of `vendor_env` and never a value. `--json` output of `projects
  list`, `projects show` and `projects set`, and the `snapshot` wire result
  (S679), keep the vendors and keys and mask every value as `***`. The file
  keeps the real values, and a run reads them from it.
- `vendor_env` is shown as an example. The DataBall entry reflects the
  agents repo's note that Codex needs network access for `dotnet test`
  (`agents@d7f869f:setup/lib/workflow-vendor.sh`).

## waves.json

*Proposed (S215; owner decisions 2026-11-07).* A saved wave is a name and the
item ids of one project, so the owner can start the same set again by name
(`ork wave define`, `ork wave start NAME`). The file lives in the directory of
`projects.json`, so it follows `XDG_CONFIG_HOME` with the registry, and it is a
separate file: the registry keeps its version and strict keys.

```json
{
  "version": 1,
  "waves": [
    {
      "project": "ork",
      "name": "pair-a",
      "items": ["S50", "S69"],
      "created_at": "2026-11-01T12:00:00Z",
      "updated_at": "2026-11-01T12:00:00Z"
    }
  ]
}
```

- The key is `project` plus `name`: two projects may each save a wave named
  `pair-a`. Waves keep the order they were saved in.
- A saved wave holds no item status, title or spec. `wave.list` reads those from
  slicer on every call (one `slicer list --all` for each project that has a
  wave), so a member that finishes elsewhere shows as `done` without any write
  to this file. A member that slicer no longer lists shows as `missing`.
- A name is 1 to 32 characters of `a-z`, `0-9`, `.`, `_` and `-`, starts with a
  letter or digit, and never starts with `wave-`, which `ork stop` reads as a
  wave id (adj 138). Names are case-sensitive. A wave has 1 to 20 items, none
  repeated, and each must be an item slicer lists (with `--all`, so a done item
  can be saved) when the wave is defined.
- Defining a name that the project already has is refused with
  `duplicate_name` unless the call sets `replace`; a replace keeps the wave's
  place in the file and its `created_at`, and sets `updated_at`.
- A start of a saved wave leaves out the members that are `done`, `retired` or
  `missing`, and names them with their status. It never rewrites this file.
- `ork projects rm` drops the project's saved waves in the same step; adding
  the project again does not bring them back.
- The daemon writes the file at mode 0600 (it holds only names and item ids, so
  it takes the least exposure), under one lock of its own, as a temporary file in
  the same directory that is synced and renamed over the old one. A failed write
  leaves the old file. A missing file is an empty list; reading it creates no
  file and no directory. `Load` uses strict keys and refuses a newer version, as
  for `projects.json`. An older ork does not know the file and ignores it.

## run.json

*Proposed (S311):* `notified` is an optional list of occurrence keys, written
as `EVENT@UTC-TIMESTAMP` with RFC3339 nanosecond precision. The timestamp is
`wait_started_at` for a question, pause or approval, `updated_at` for a stop,
and `landed_at` for a landing. The daemon records each key before attempting
its executable. Each fresh transition is attempted once, including across
restart (adj 359); same-state updates do not repeat it. A later need in the
same run gets a new key, even if its event name is unchanged. An unsuccessful
delivery does not retry that occurrence. The marker does not change state or
timestamps. With no configured command it writes no notification metadata.
Loading a record does not deliver an old state. A crash between the marker
and execution can lose a notification; delivery is best effort, without
retries. The version stays 1; older ork versions refuse the unknown key.

ork writes `run.json` at mode 0600 (adj #106). It creates the runs root,
each run directory, and role temp directories (including spec check temp
directories) at mode 0700. Saving a run tightens its existing run directory
to 0700 and replaces an old `run.json` at 0600. Opening or listing runs
changes no modes. Existing runs roots and temp directories keep their modes.
A vendor-written role report keeps the vendor's mode; ork writes its own
fallback report at 0600 (S75, owner decision 2026-10-23).
`lineup` and `budgets` are the launch values echoed by the plan
(`run.launch-wire`). The lineup includes any full role chains supplied at
launch (`lineup.launch-edit`); the gate uses the matrix Gate rows, or
the reviewer's chain when no Gate row has an adapter or the launch
overrides the reviewer. *Proposed* (adj 1052): the key `gate-fix` holds the
rows a gate after a fix round runs first, and a reviewer override removes it
(adj 1075). Budgets merge each nonzero launch field over the registry default. These values apply to this run only and do not change
the matrix or registry (`lineup.override-scope`).

A lineup entry is `{vendor, model, effort, requested?}`. *Proposed (S244):*
when the matrix row (or a launch override) named a family as `FAMILY@latest`,
`model` holds the model ork resolved when it built the plan and `requested`
holds the text the row gave. A pinned model has no `requested` key. The engine,
the adapters, the run record and the slicer ledger all use `model`, and a
resumed or retried round reads it from the record, so a run never changes model
halfway. An ork from before S244 refuses a `run.json` that holds `requested`,
because `Store.Open` uses strict keys.

*Proposed (S277):* each generated role brief has a `## Done when` checklist,
including resumed rounds. It is generated from the resolved permission mode and
allowlist, the slice's sections, and round sections; it adds no run-record field.
It states the role's report criteria and blocked-check handling. A finish brief
names its ordered commands and sends a denied finish command to `## Owner needed`
for the orchestrator. Other denied implementer checks belong in report item 6.
Denied tracking is reviewer section (C) commentary or a gate "Deviation for the
orchestrator" evidence line, never a finding (`roles.denied-tracking-step`).

*Proposed (S365):* `orientation.md` is an optional run artifact, outside
`run.json`. The spec check writes one `## Orientation ID` report section for
each item with a planned local primary implementer. ork saves that item's
bounded pack as `orientation.md` beside its `check.json` and `spec-check.md`,
then copies it into the run directory at start. Each pack contains at most
300 lines and 12,000 Unicode characters, with a truncation notice included in
those limits. A new check removes the old pack even if the check fails.
The claude-local implementer's brief includes the saved pack under
`## Orientation`; cloud implementers and other roles omit it. No saved pack
means no Orientation section. The file follows its spec or run directory's
existing retention rules and is saved with mode 0600.

`decisions` is optional (S116, *proposed*). When the owner answered the item's
spec check questions, it holds the `Owner decisions (date)` paragraph that was
appended to the item's spec in the main checkout. The run's worktree lacks
that uncommitted edit, so every role's brief carries the paragraph in an
`Owner decisions` section. Before run start, the paragraph survives daemon
restarts in the item's `answers.json` beside its check, tied to the updated
spec fingerprint. Run start transfers it to this record and removes that
file; a spec change drops the stored answers. The item's check directory is
removed when its run lands, when a run stopped after commit is found merged
and that run has a commit time and no file in the spec check is newer than the commit
(*proposed*, S229 and adj 405: the merge check at a HEAD change finds the
owner's merge, and a restart or a git error never removes a later spec check
of the same item),
or when its project is removed. Startup sweeps
identified directories older than 14 days whose item is done, retired or gone,
using the ordinary slicer list without `--all`. It also removes old directories
for unregistered projects and legacy random-named check directories
(`YYYYMMDD-HHMMSS-xxxx`) older than 14 days. Corrupt or empty `answers.json`
files are discarded and logged with their full path, so the check asks the
owner's questions again.

A sliver run (*proposed*, S62) adds `parent`, the slice it was carved from.
A chain started with `ork run PARENT --slivers` also sets `chain`,
`sliver_index` (one-based) and `sliver_count`. The worktree and branch are
the parent's. A lone sliver has `parent` and no `chain`. The chain holds one
project slot and one global slot until its last sliver ends. A stop releases
the slot, and a retry takes a slot again. A sliver that is not the last ends
`committed` after its finish step and commit, with no landing; the last
sliver waits for the owner's approval and lands the parent; every record of a
chain started with `--review-each-sliver` also sets `review_each_sliver`
(S1590; adj 1066).

```json
{
  "version": 1,
  "id": "ork-20261018-161200-a1b2c3d4",
  "wave": "wave-20261018-161150-77aa88bb",
  "wave_name": "pair-a",
  "decisions": "Owner decisions (2026-10-18): ...",
  "project": "adjudicate",
  "item": "S18",
  "worktree": "/Users/jon/code/squalor-xyz/adjudicate/.worktrees/S18",
  "branch": "S18",
  "relay_run": "run-20261018-161205-c0de",
  "orchestrator_step": "1",
  "contract": 7,
  "state": "review",
  "round": 1,
  "fails": 0,
  "reason": "",
  "pending": null,
  "feedback": null,
  "lineup": {
    "implementer": [{"vendor": "claude", "model": "sonnet", "effort": "high"},
                    {"vendor": "codex", "model": "gpt-6.1-sol", "effort": "medium",
                     "requested": "gpt-*-sol@latest"}],
    "reviewer": [{"vendor": "claude", "model": "opus", "effort": "medium"}]
  },
  "roles": [
    {"role": "implementer", "round": 1, "vendor": "claude", "model": "sonnet", "effort": "high",
     "session": "...", "pgid": 12345, "step": "2", "started_at": "...", "ended_at": "...",
     "exit": "ok", "tokens": 41000, "cost_usd": 0.62, "report": "implementer-1.md"}
  ],
  "checks": [{"round": 1, "command": "go test ./...", "ok": true, "seconds": 58, "log": "checks-1.log",
              "attempts": 2, "flaky": true}],
  "budgets": {"minutes": 120, "tokens": 2000000},
  "approvals": [{"what": "slice", "at": "..."}],
  "questions": [{"role": "implementer", "round": 1, "key": "area.topic", "text": "...", "at": "...", "answer": "...", "answered_at": "..."}],
  "tool_feedback": [{"role": "reviewer", "tool": "slicer", "kind": "friction", "proposal": "...", "evidence": "...",
                     "key": "tool-feedback-slicer-1a2b3c4d", "filed": "S12", "filed_at": "...", "file_error": "...", "asked": 12, "near": ["S419"]}],
  "findings": [{"kind": "later", "role": "reviewer", "round": 1, "title": "Add a --json flag", "text": "...", "at": "...", "filed": "S130", "filed_at": "..."}],
  "filing_warning": "published S1 in p, but its main checkout was not fast-forwarded: ...",
  "card": {"round": 1, "verdict": "PASS", "passed": 12, "failed": 0, "diff_stat": " a.go | 2 +-\n 1 file changed, 1 insertion(+), 1 deletion(-)",
           "untracked": ["b.go"], "human_checks": [{"text": "...", "state": "ticked"}],
           "ui_round": 1, "renders": [{"name": "launch-80x24.txt", "size": 1210}]},
  "fixes": [{"round": 2, "note": "Rename the flag.", "at": "..."}],
  "writes": [
    {"at": "2026-10-19T16:12:05Z", "tool": "slicer", "root": "/.../adjudicate/.worktrees/S18",
     "argv": ["relay-run", "begin", "S18", "--worktree", "/.../S18", "--json"],
     "exit": 0, "ms": 640},
    {"at": "2026-10-19T16:40:11Z", "tool": "slicer", "root": "/.../S18",
     "argv": ["note", "S18", "--text=Review FAIL: ...", "--render", "--json"],
     "exit": 3, "code": "locked", "ms": 5100},
    {"at": "2026-10-19T16:40:16Z", "tool": "slicer", "root": "/.../S18",
     "argv": ["note", "S18", "--text=Review FAIL: ...", "--render", "--json"],
     "exit": 0, "retry": 1, "ms": 420}
  ],
  "commit": null,
  "dismissed_at": "2026-10-20T16:40:00Z",
  "created_at": "...",
  "updated_at": "..."
}
```

*Proposed (S727; adj 772):* `friction` is an optional list of relay friction
events of the run, for example
`[{"kind": "merge-conflict", "at": "...", "seconds": 600}, {"kind": "rebuild-wait", "at": "...", "open": true}]`.
Each has `kind`, `at` and `seconds`, and `open` while the event goes on. The kinds are `merge-conflict` (a landing paused on conflicts),
`stray-tracking` (a landing stopped on uncommitted files in the main checkout),
`unclassified-exit` (a role round that exited unclassified; `seconds` is the
round's run time), `rebuild-wait` (a role start held for a daemon rebuild) and
`flaky-retry` (a check that failed and passed on the retry; `seconds` is the
check's run time). A pause-type event is written with `open` and 0 seconds when
the pause or hold starts, and closed when the run leaves it (close-on-resume):
the merge-conflict pause and the stray-tracking stop end when the run is no
longer paused (retry, resume, stop or land). The rebuild wait starts when a
role start first waits at the daemon's hold, so its minutes include the drain
for other runs' roles but not the build, which runs before the hold is set
(S777); it ends when the hold is released (the daemon stops) or when the
successor daemon resumes the run. An event still open keeps 0 seconds.
`ork stats --friction` reads the list; it is omitted for a run with none.
The version stays 1; an older ork refuses a `run.json` with `friction` because
`Store.Open` uses strict keys. ork keeps only the latest finished runs
(`state.runs-retention`), so the report covers the runs still on disk.

*Proposed (S1694):* `refuted_claim` holds the implementer reason set by checks
for an empty branch and is cleared on reviewer disagreement. It is omitted when
empty. The version stays 1; an older ork refuses this field because `Store.Open`
uses strict keys.

`state` and the role fields are ork's own record of the processes it
started. They are not a copy of slicer state. The ledger link is
`relay_run`, and `orchestrator_step` is ork's own step in it.

*Proposed (S215):* `wave_name` is the name of the saved wave (`waves.json`) that
`wave.start` started the run for. It is a label, not an id: each start of a
saved wave gets a fresh `wave` id, and `ork stop` still takes that id. It is
omitted for a run that was not started from a saved wave. The version stays 1;
an older ork refuses a `run.json` with `wave_name` because `Store.Open` uses
strict keys, as for `dismissed_at`. The engine rows of `ork status --json` carry
`wave` (*proposed*, S222) and `wave_name` (*proposed*, S326, adj 265);
`wave_name` is omitted when the run has none. The TUI does not display the
name.

*Proposed (S342; adj 477 `wave.overlap-order` = hold):* `after` is a list of
item ids of the same wave. `wave.start` sets it on a member whose Files share a
path with an item earlier in the typed list (`slicer deps --overlap`). The run
is admitted `queued` and does not start until each listed item's newest run has
landed; a run that stopped or failed keeps it queued (docs/design.md, Wave
lifecycle). It is omitted for every other run. The version stays 1; an older
ork refuses a `run.json` with `after` because `Store.Open` uses strict keys, as
for `wave_name`.

`state` is one of `queued`, `setup`, `implement`, `checks`, `review`, `architect`, `gate`,
`awaiting-approval`, `finish`, `commit`, `land`, `committed`, `paused` and `stopped`;
`committed` and `stopped` are final. `queued` is not final: the run waits for
a slot under the caps and has no process and no writes. `round` counts implementer rounds and
`fails` counts gate FAILs; *proposed* (S1530; adj 1058, adj 1059): the run
stops when an implementer row has two and no cloud row is left. `reason` says why a slice is stopped or paused,
and `earlier_tests` holds the latest counted Tests line a role reported
(`role`, `round`, `passed`, `failed`), shown to later implementer rounds as
earlier-round counts (S1858). It is omitted until a role reports one.
`files_resynced` is the SHA-256 of the trimmed Files body that ork last copied from main
into the worktree's slice (S1816, adj 1216); it is omitted until ork copies one. The
version stays 1; an older ork refuses a `run.json` with `earlier_tests` or `files_resynced`.
`pending` (kind `question`, `shape`, `lost`, `interrupted`, `budget`, `rounds` or `error`, with
the state and role to re-enter, the reason, and for a question the optional adj
`key`, the text and the answer) is set while a slice is paused.
*Proposed (S294):* a `rounds` pause re-enters `implement` with `feedback`
preserved. Retry advances `round` and sets the durable `round_limit` to the
ended round plus the granted count (default 2). `roles[].tree_sha256` hashes
the implementer's tracked diff against HEAD, including staged and binary
changes, followed by untracked names. `checks[].log_sha256` hashes the bytes
of the saved check log, which holds both runs of the project command when it
was run again (S239). *Proposed (S293):* for a project that lives in a
subfolder of its repository, each `$ COMMAND` line of the check log is followed
by a line `(in libraries/p)`, the folder of the worktree the command ran in; a
project at the repository root has no such line. Both adjacent hashes must be present and equal for
the immediate no-progress pause. Older records without hashes remain readable.
*Proposed (S424):* reviewer, gate and architect rows save
`roles[].start_tree_sha256`, omitted when empty. It hashes the tracked binary
diff against HEAD and each untracked file's name and content (a symlink's
target text). Other untracked entries, including nested repositories, contribute
only their name and mode and are not traversed. The next resumed round compares
it with the previous row of
that role and session to state that the tree is unchanged since that round
(adj 490). *Proposed (S455, adj 645):* that section also says whether the
slice is marked done and whether an implementer round ran after the role's last
report. Neither fact is stored: the status comes from `slicer show`, and the
fix round from the `roles[]` rows. A missing field leaves the
original resumed instructions in place.
This field does not replace `tree_sha256` or change its older comparisons. S1421 (adj 1015): implementer fix-round rows and, *proposed* (S1436), reviewer and gate rows save `roles[].start_tree`, the git tree id of the worktree when the round started, omitted when empty.
*Proposed (S317):* slice Check commands add rows to `checks[]` with `slice:
true`, `command`, `exit`, `ok`, `seconds`, `log` and `log_sha256`. Unsupported
commands have `not_run: "not run by ork: orchestrator"` and no execution.
*Proposed (S406):* a plain `&&` chain has one row for each part, and a part
after a failed one has `not_run: "not run by ork: an earlier part of the chain
failed"` and no execution.

*Proposed (S524, adj 677, `checks.read-only-pipes`):* a supported pipeline of
`ls` and `rg` has one row whose `command` is the whole pipeline. Its `exit`
and `ok` come from the last stage (adj 684), with any stage timeout failing
the row. Its log holds every stage's stderr in order, then the last stage's
stdout. The stages share the row's timeout. A chain part may be a pipeline.

Logs are `slice-checks-ROUND-ROW.log` or `land-slice-checks-ROUND-ROW.log`.
`product_sha256` fingerprints product paths, modes and contents (including
untracked files and symlink targets) plus the Check section. Only `docs/`
and `.slicer/` are excluded. Markdown outside `docs/`, including role prompts
and `CHANGELOG.md`, and files under `decisions/` invalidate the fingerprint.
This persisted evidence survives restart;
only complete unchanged batches are reused, retaining a red result when red.
*Proposed* (S1555): `tree_sha256`, on a project check row whose command ran at
the worktree root, hashes HEAD and the full tree content before the run; it is
omitted when that cannot be read. `reused_log`, on a slice row that was not
run again, names the log of the green check of the same round and tree that
it reused; such a row has `ok` true and `seconds` 0.
Rows are checked again as part of the landing re-check after the moved base is
merged, including a retry with that re-check pending. Landing skips them when the base
has not moved and no re-check is pending. HUMAN CHECK and `[AFTER LAND]` lines
add no row. Cancellation records no row and spends no round; a command that
cannot start pauses at the current state without recording reusable evidence. *Proposed* (S1734): a landing row that is red and did not time out is run once more, and its record has `attempts` 2 and `flaky` true when the second run passed.

*Proposed (S239):* `checks[].attempts` is 2 when the project command failed
and ork ran it once more, and `checks[].flaky` is true when that second run
passed; both are omitted otherwise, and an older reader ignores them. The check
log then holds the first run, a line `$ COMMAND (run again once: the first run
failed)`, the second run, and the `slicer check --json` output. A run's output
longer than 30 KB keeps its last 30 KB, with the failing tests of the cut part
ahead of them. A log of two runs can be longer than the 64 KiB that `ork show
RUN NAME` prints, which then cuts it at a line end; read the file for the rest.

*Proposed (S701):* `checks[].flaky_tests` names the tests that failed in both
project runs and passed when run alone; it is omitted otherwise, and an older
reader ignores it. `attempts` stays 2 and `flaky` is true then, so `flaky` means
a later run passed or all the failing tests passed alone. The check log then
holds a third section after the second run: a line `$ go test ... -count=1 -run
'^(A|B)$' PKG (run alone: the test failed in both runs)` and the focused run's
output, one such section for each failing package. When a focused run fails, the
section is there too, `flaky` stays false and `flaky_tests` is absent. The
fix-round brief reads the second full run, not the focused sections.

S746 (adj 785): when the diff changes a directory of a failing package or of a
package it imports, the log holds one more section for each failing package after
the focused ones: a line `$ go test ... -count=1 PKG (run alone, whole package:
the diff reaches it)` and that run's output. A package run happens only when
every focused run passed. When it fails, the section is there, `flaky` stays
false and `flaky_tests` is absent. The fix-round brief does not read the package
sections either.

*Proposed (S655):* a red round check whose log hash equals the previous round's,
with the tree changed, adds one more row for the same round, with log
`checks-replay-ROUND.log`, from running the round check once more before the
next implementer starts. That row has no field of its own. The no-progress test
reads `checks-ROUND.log` rows only and ignores it. When the rerun is red, it is
the fix round's `feedback` file, and its hash equal to the previous round's
makes the brief's "Checks failed" section open with a possible-replay notice.

*Proposed (S279):* `checks[].deferred` (omitted when empty) lists the
`slicer check` problems on other items that did not make a round check red
because the branch was behind its base. ork's landing merge and re-check
decide them; on a run that stops after the commit (`committed`, no landing in
ork) the owner's own landing decides them.
*Proposed (S275):* `pending.automatic_shape_retry: true` also allows a shape
context while the run stays in its active state. It schedules one automatic
retry of the same role and round, without an owner note. A successful retry
clears that pending context; another shape error pauses with the marker cleared.
*Proposed (S287; adj 277):* `pending.asked: true` on a shape context says the
refused report also asked the owner; the retry brief then tells the role to keep
its question. A shape pause carries it too, so `ork retry` sends the same brief.
The refused attempt's `roles[]` entry keeps `shape_retry`, a pending-shaped
context, until the retry attempt starts, so concurrent reviewer and UI retries survive a sibling taking the single
pending slot. The retry attempt clears its own context's automatic marker when
it ends. The latest entry for a role and round determines its retry context;
older entries are history. Attempt report filenames remain distinct, preserving
the refused report. A restart between attempts pauses the run (kind `shape`,
marker cleared, role contexts dropped), because nothing relaunches an active
run; `ork retry` then resumes the role. Records without these fields
still load; older ork versions reject them because `Store.Open` uses strict keys.
The proposed status fields `shape_retry` on engine runs and role rows are booleans.
An active retry marks the run. Only the `roles[]` entry that ran as the
automatic retry keeps `shape_retry` (the refused attempt's is cleared when the
retry starts), so only that row is marked, and it stays marked after the retry
ends. Text status and the TUI display "shape retry". No owner notice accompanies the first
refusal, including a refused report that also asks the owner (S287).
*Proposed (S298):* a shape pause also carries `pending.shape_pauses`, the count of
consecutive shape pauses of its role and round (the automatic retry carries 0; the
pause after it is 1; a restart pause counts); `pending.shape_error`, the plain
error that the retry brief uses (a capped pause's `reason` adds the refused
report file and the commands for the owner); and `pending.shape_finding`, the
lines of the findings that failed, cut to 2 KiB. At 2 a plain `ork retry` is
refused. `pending.accept_shape` is set by `ork retry RUN --accept-shape` and read
by the next round, which keeps the owner findings that have no options and runs
no role; that round sets `roles[].shape_accepted: true` on the role's newest
entry. A finding kept this way has no `ask` in `findings[]`, and an accepted
`[owner blocker]` is a pending `question` with no `ask`. The reviewer and the UI pass can both fail the shape check in one round while
`pending` stays single: the role that does not hold `pending` keeps its counted
context (the same fields, automatic marker off) in `shape_retry` of its newest
role entry, and its next round reads the count from there; a pause with a higher
count takes `pending` from a lower one and the displaced role keeps its own in
`shape_retry`. A `shape_retry` with `shape_pauses` above 0 is a counted pause,
not an automatic retry, and status does not label that row "shape retry". An
accepted gate round opens a new ledger gate step and closes it with the
report's verdict. A waiting resume
(`resume`) carries the same two flags as `accept_shape` and `again`, and
`restart_chain` (omitted when false; S252, *proposed*; adj 706) for
`ork retry RUN --restart-chain`, and `merge_main` (omitted when false; S695,
*proposed*; adj 738) for `ork retry RUN --merge-main`. Older
records without these fields load; an older ork rejects them (strict keys).
The proposed optional `queued_questions[]` (S135) keeps sibling owner questions
as pending objects while `pending` stays single. Answering the current question
shows the next queued question before roles resume. Each role receives its own
answer from `questions[]`. Old records without the queue still load.
When the first pause is not a question, a retry shows the first queued
question instead of running a role; the optional `pending.retry` (S159,
*proposed*) holds the pause that was retried, with the same fields, and a
role named in it resumes with that context after the answer. Records without
`retry` still load; an older ork refuses one that has it, because
`Store.Open` uses strict keys.
The optional `pending.note` (S256, *proposed*) is the text the owner sent with
`ork retry RUN TEXT`. It goes to the rerun's brief as an owner note and leaves
the record when that round ends. While a sibling's queued question is asked
first, it rides in `pending.retry.note`. Records without `note` still load; an
older ork refuses one that has it, for the same reason.
Both `pending` and each entry in `questions[]` may carry `ask`, the structured
question object: `title`, `options:[{label,summary,change}]`, one-based `recommend`
and `reason` (adj #168). `change` (omitted when false; S1881, adj 1169) marks an
option the role tagged `[change]`. The raw question text is kept alongside it. Older
records without `ask` continue to use free text. An older ork refuses a
`run.json` with `ask` because `Store.Open` uses strict keys. `feedback`
names the file (kind
`checks`, `findings`, `architect`, `fail`, `owner` or `land`) that the next implementer round must act on.
`recheck_slice` (omitted when false; *proposed*, S545, `checks.red-evidence-retry`)
is set by `ork retry` (a paused run and a resumed stopped run). The first slice
check after a retry reruns a red batch even when its product and Check text are
unchanged, and consumes the mark. This is a one-shot grant; a green batch is still
reused and clears the mark too. `land_recheck` (omitted when false; *proposed*, S119) is set before the base
branch is merged into the slice branch and cleared by the first green re-check
after that (or when the landing is handed to the fix round); while it is set, a
retried landing merges the base if it is not in yet, then renders and
re-checks before it fast-forwards. `land_upstream` (omitted when empty; *proposed*,
S1989) is the upstream ref, such as `origin/main`, that a landed slice merges and
pushes again after origin refused its push; ork clears it when the landing finishes.
`landed_at` (omitted until then; *proposed*,
S119) is when ork fast-forwarded the slice onto the base branch and ran
`slicer land`; the daemon sends it as `landed: true` on the run's snapshot row,
with `cleanup_failed` holding `reason` when the cleanup after the landing
failed (the cleanup key clears that reason).
`cleaned_at` (omitted until then; *proposed*, S95) is when the cleanup key
removed the run's worktree and branch. It is set for any committed run the key
cleaned, including one landed with `slicer land` (which leaves `landed_at`
empty), and the same update clears the landing's `reason`. A run is *cleaned*
when `cleaned_at` is set, or when ork landed it and left no `reason`; the
daemon sends that as `cleaned: true` on the run's snapshot row (*proposed*).
`cleaned_reason` (omitted until then; *proposed*, S263, adj 204) is one line
the daemon records when it sets `cleaned_at` for a run whose branch is gone and
not merged, for example `branch s63 is gone and not merged into HEAD`. It is
separate from `reason`, which keeps the landing's text; the daemon does not
send it on the row.
A committed, uncleaned run whose `worktree` path no longer exists also carries
`worktree_gone: true` on its row (*proposed*, S153): the cleanup key then skips
`git worktree remove` and the confirm omits it.
The version stays 1, as for `dismissed_at`: an older ork refuses a `run.json`
with `cleaned_at` because `Store.Open` uses strict keys.
The optional `resume` (S274, *proposed*; adj 177) is an answer or retry of a
paused run that waits for a slot under the project cap or the global cap:
`method` (`answer` or `retry`), `text`, `rounds`, `allow` (S346, *proposed*; the
patterns of `ork retry --allow`), `restart_chain` (S252, *proposed*), `read` (adj 1274: the paths of `--read`), `adj`, `by`
and `at`. An answer
that is filed in adj is filed when it is asked for, so `adj` is then false and
the start does not file it again. The run
stays `paused` and holds no slot. A freed slot starts it, oldest `at` first and
before any queued run, and the field leaves the record as it starts. A stop
clears it; a daemon restart keeps it. Records without it still load; an older
ork refuses one that has it, because `Store.Open` uses strict keys.
The optional `grants` (S346, *proposed*; adj 479) lists the tool patterns the
owner granted this run's implementer with `ork retry RUN --allow PATTERN`,
deduplicated, in the order given. Every implementer round of the run (and of
its lead and parts) adds them to the allowlist it resolves from the registry;
the registry is not written, and no other run reads them. They are stored in
the same update that resumes the run, and stay for the run's later rounds.
Records without it still load; an older ork refuses one that has it, because
`Store.Open` uses strict keys.
`wait_started_at` (omitted when zero; S138) records entry into
`awaiting-approval` or `paused`. Metadata updates, including human-check marks,
keep it. Leaving either state clears it; entering another wait resets it to
that transition's timestamp. A run created in either wait starts at creation.
The version stays 1 under the same additive-field policy as `landed_at` and
`cleaned_at`. Older records without the field still load; older ork versions
that do not know the field refuse records containing it through strict keys.
`stop_after` (*proposed*, S177) records the per-run stop point: `land` or
`commit`. An absent field means `land`. With `commit`, the final state is
`committed` with `landed_at` unset and the worktree and branch retained.
The version stays 1 under the additive-field policy; older records still
load, and older ork versions refuse the new field through strict keys.
The daemon echoes it on the engine-run snapshot row so approval wording
matches the run's choice.
`land_fixes` (omitted when 0; *proposed*, S119) counts the fix rounds a blocked
landing has had; the `land` state allows one (a red re-check after the base
branch was merged in), and a second red re-check stops the run with `land
blocked: ...`. A merge conflict does not count: it pauses the run for the
owner (*proposed*, S238). The daemon echoes `land_fixes` on the engine-run
row, and `ork status` marks a repeat approval with it. A run that landed is
`committed` with its worktree and branch removed; if the cleanup failed,
`reason` says so.
The daemon echoes the record's `wave` on the engine-run row (omitted when
empty; *proposed*, S222), so the TUI can tell which runs share a wave. It
also echoes `wave_name` on the engine-run row (omitted when empty; *proposed*,
S326), so `ork status --json` shows which saved wave started the run.

`local_trial` (omitted when empty; S2211, adj 1458) marks a run planned
under a counted local size trial and holds the trial size; the runs left
are counted from records carrying this mark, created at or after the
setting's `set_at`. An older ork refuses a record with `local_trial`
through strict keys.

The `architect` state runs only when the lineup includes that role (adj #151),
after accepted reviewer findings and before the gate (adj #123). Its whole
report becomes `architect` feedback for a fix round (adj #150).
`findings` (omitted when empty; *proposed*, S120, adj #163) holds the review
findings that are not fixes: `kind` `owner` (an owner question that does not
block, with the structured `ask` and an optional `key`) or `later` (an offer to
file a slice). `title` is the finding's one-line title and `text` its body.
`filed` and `filed_at` are set once the owner confirmed and ork ran
`slicer add` and `slicer promote` for it; `filed` is the new slice id. A finding
raised again under the same title is kept once. A later finding whose title is
similar to an earlier later finding of the run (word-set similarity 0.5, adj
493) is merged into it, and the kept finding's `text` gains the line "Also
reported by the ROLE in round N." (*proposed*, S732).
Proposed (S137): optional `scores` carries a role's proposed `importance`,
`urgency` and `effort` (each 1 to 3). ork applies a complete proposal with
`slicer set` after filing; absent scores leave the slice unscored.
An answered non-blocking owner finding has `answer` and `answered_at`.
Recording it does not pause or advance the run, except that an answer that
picks a change option, given while the run awaits approval, starts a fix round
(S1881, adj 1169). `fix_round` (omitted when zero) is the round that took such
an answer as its note. A key also files the answer
in adj when the project has adj.
`ledger_question` (omitted when empty; *proposed*, S223) is the id of the owner
finding's question in the relay ledger, asked without `--blocker`. ork writes an
answer given in ork to that question and reads the question before the card and
before the finish step; an answer found there is recorded as `answer` and
`answered_at` and is not filed in adj. It stays empty when the ask failed, the
run had no ledger run, or the run already had a commit.
The record version stays 1. Records without these fields still load; an older
ork that does not know `scores`, `answer`, `answered_at`, `ledger_question`,
`answered_by`, `read_paths`, `fix_round`, `change` or `routine` refuses a `run.json` containing them because `Store.Open` uses strict keys.
Landed, dismissed and superseded runs retain their findings for the run pane,
but those findings no longer contribute to Needs you or status counts.

`answered_by` (omitted when empty; S1899, adj 1270) is `ork` on an answer that
ork gave under the project's `auto_answer` or `auto_answer_routine` (S2142) setting, on a finding or on a question
in `questions`; an owner's answer leaves it empty. `routine` (omitted when false;
S1899, adj 1270) is the role's `Routine: yes` mark, kept on the question's `ask`. A pause that ork leaves to the owner (S2142) drops `routine` from the pause's `ask`,
so the pause no longer counts as routine; the question keeps its mark in `questions`.

`filing_warning` (omitted when empty; S2100, adj 1320, adj 1324) is the last
publish warning of this run: when a filing publishes its commit and the
fast-forward of the main checkout then fails, the filing is kept and the
warning names the failure here. A filing that cannot publish at all files
nothing and leaves this field alone.

`card` (omitted until the gate first passes; *proposed*, S118) is the approval
card, built each time the gate passes: the gate's `verdict` and test counts
(`passed`, `failed`, from its `Tests:` line), `diff_stat` (the output of `git
diff --stat HEAD` in the worktree, which ork has not committed yet) and
`untracked` (new files that stat does not count), and `human_checks`, the
`[HUMAN CHECK]` bullets of the slice read with `slicer show`. Each check's
`state` is empty (open), `ticked` or `later`; the owner sets it with
`run.check`. A check with the same text keeps its mark when the card is built
again after a fix round. *Proposed* (S204): a bullet or numbered line of the
slice's Check section marked `[AFTER LAND]` (with or without `[HUMAN CHECK]`)
is also a check. Its `text` is `deferred to land: ` and the line without the
markers, and it starts in state `later` when the owner has made no mark on that
text, so a check the owner reopened stays open. The text prefix is the whole
mark: `human_checks` has no extra field. `checks_error` says why the checks
could not be read. `gate_in_code` (omitted when false; *proposed*, S1552) is
true when ork passed the gate of a clean first round in code, with no model
call. An older ork refuses a `run.json` with it because `Store.Open` uses strict
keys.
`ui_round`, `renders` and `renders_dropped` (omitted when empty; *proposed*,
S121, adj #165) list the views the UI pass wrote: `ui_round` is the round of
the latest UI pass that ended well (omitted when none ran), `renders` the
`.txt` files it left in `tmp/ui-<round>/renders/` as `name` and `size` (the
bytes of the plain text that `run.render` returns), in this order: each view's
`-80x24`, `-120x40` and `-ascii` files, the views by name, then other files by
name; `renders_dropped` counts the files past the limit of 24. The card holds
no render text, so neither `run.json` nor a snapshot does: the text stays in
the file and is read on demand (`run.render` in `design.md`). A render is
plain text of at most 64 KiB (adj 914); ork drops terminal escape sequences and
other control characters, and cuts a longer one at the last line end within
64 KiB (at the 64 KiB mark when there is none), with a last line `(cut: over 64
KiB)`. A renders directory that is a link is not read. The files stay in the
run directory. `renders_error` (omitted when empty; *proposed*, S147) says why
the renders directory, or a render file it lists, exists and could not be read
(for example `permission denied`; a single file reads `NAME (WHY)`, such as
`b-80x24.txt (permission denied)`, and a link put in a file's place reads
`replaced while being read`), like `checks_error` for the checks. A missing
directory is no error: the card then has `ui_round` and no `renders`.
The record version stays 1; an older ork refuses a `run.json` with
`renders_error` because `Store.Open` uses strict keys. `unrendered` (omitted
when empty; *proposed*, S1831) lists the output strings the diff adds to
`internal/cli` source that no UI-pass render shows; it is advisory. An older
ork refuses a `run.json` with it because `Store.Open` uses strict keys.
`fixes` (omitted when empty; *proposed*, S118) keeps each note the owner sent
to a fix round from the card: the `round` that acts on it, the `note` and the
time. The note is also the file `owner-fix-N.md` in the run directory, which is
the `owner` feedback of that round. An older ork refuses a `run.json` with
`card` or `fixes` because `Store.Open` uses strict keys.
A role with no `ended_at` is running; a restart marks it `lost`. A role the
cloud watchdog killed after 30 minutes without output has `exit` `hung` (S182,
*proposed*) and an `ended_at`; its pause is kind `lost`. Time the machine
slept is not counted in those 30 minutes, and nothing about sleep is stored
in `run.json` (S235, *proposed*). A local role exceeding 90 minutes of
elapsed runtime instead has `exit` `error` and an `ended_at`, and follows
the existing lineup fallback rules (S343, adj 315). Output does not extend
that limit, and time the machine slept is not counted in it. `commit` is
`{"sha","title","at"}` once ork has committed. The fields `orchestrator_step`,
`fails`, `reason`, `pending`, `feedback`, `created_at`, `updated_at`, the
role's `model`, `effort` and `denials`, a check's `log`, and a write's
`error` are *proposed* (S04).

*Proposed (S864):* a role record has `reason`, omitted when empty: the
one-line cause of an exit other than ok. It stays with that attempt when a
later attempt runs. `ork show` prints it as a `cause:` line under the attempt. *Proposed (S1218):* `roles[].exit_log`, omitted when empty, names the exit log file of an implementer or part round that did not exit ok; a failed write of that file adds `; exit log: ERROR` to `reason`, and `ork show` names the file on the attempt's line as `exit log NAME`. *Proposed (S1530; adj 1058, adj 1059):* `roles[].gate_fail`, omitted when false, marks the implementer round whose diff the gate failed; `currentEntry` moves past a row with two, and an older ork refuses a `run.json` that has it (strict keys). `roles[].verdict_fail` (S1590; adj 1065), omitted when false, marks the gate round that gave FAIL; the last sliver of a batched chain is reviewed again when no reviewer round has finished since, and an older ork refuses it too. A `roles[]` row with `role` `help` (S1921, adj 1630) is the helper of that round, and of that `part` in a split run: the read-only claude haiku session that answers the one question of a local implementer or part.

*Proposed (S380, adj `usage.session-total-fields`):* a role's `tokens` and
`cost_usd` are that round's own usage. A resumed Claude session reports its
running `total_cost_usd`, and a resumed Codex thread reports its running token
usage (the fixtures `testdata/vendors/claude/03-resume.stdout` and
`testdata/vendors/codex/02-resume-by-id.stdout` show both; Claude's and Grok's
tokens are per step). For those two values ork keeps the vendor's reported
total in `roles[].session_tokens` (int) or `roles[].session_cost_usd` (float),
both omitted when zero, and records the step as the total minus the latest
earlier nonzero total for the same `session` (a row that kept no total is
skipped). A new session id, as after a fallback, starts from zero, and a total
below the last one is taken whole. A run's tokens and cost are the sum of its
rows, as before, so each session's usage is counted once, at its last total;
a run that used several sessions shows the sum of those sessions' last totals.
A record written before S380 has neither field and is read and shown as it is;
its rows are not rewritten.

*Proposed (S358):* `roles[].restarts`, omitted when empty, records each fresh
claude-local session within the same role round as `{"at": TIMESTAMP,
"tokens": INPUT_CONTEXT_TOKENS}`. Cached input is included. It is a list on
one role row; `started_at` and the 90-minute runtime limit span all sessions.
The row's tokens and cost include interrupted sessions; its session and PGID
refer to the latest session. The TUI keeps one row. The record version
stays 1; older ork versions that enforce strict fields refuse `restarts`.
The role's progress note is `RUNDIR/tmp/progress-ROLE.md` (S361, adj 347), outside
the run record, and is passed with the original brief and the worktree's diff
stat when ork starts a fresh session. Read-only Claude local roles have an
exact-file Edit/Write exception for this note and no other file.
The note stays in the run's state directory; ork creates no project
`.scratch/` directory for it.

*Proposed (S1240):* `roles[].prompt_tokens`, omitted when zero, is the first
context size (input plus cached input) of a claude-local round's first
session: the size of the prompt it started with. A fresh session does not
change it, and a cloud round leaves it out. *Proposed (S1634, adj 1094):*
`roles[].context_tokens`, omitted when zero, is the input-token total of a
codex-local round's last `turn.completed`; ork records it and never ends the
round for it. `roles[].local` (S2136; adj 1416 and adj 1417 decide how `local_roles` and `first_event_ms` count), omitted for a cloud round, holds a local round's own `input_tokens` (every input token, cached included), `cached_tokens`, `output_tokens`, `first_event_ms` (from the round's start to its first model output, 0 when none), `output_tok_per_sec` (after that output, 0 when missing) and `local_roles` (the local vendor processes running when it started, this one included) and `served_model` (the model id the server reported, S2140; omitted when none); a resumed codex session's round holds its own share.

*Proposed (S2226):* `roles[].haiku_requests` (int) and `roles[].haiku_long_requests` (int), both omitted when zero, count a cloud haiku round's `message_start` requests and those whose prompt (input plus cache creation plus cache read) is over 100,000 tokens.

*Proposed (S371, S864):* the role's read log is
`RUNDIR/tmp/readlog-<role>-<round>.txt` for attempt 1 and
`RUNDIR/tmp/readlog-<role>-<round>-attempt-<n>.txt` for later attempts,
outside the run record, mode 0600, one line per allowed Read (`path:start-end`)
or Grep (`pattern in path`), appended in call order. *Proposed (S811):* an
allowed `ork api outline` is `outline PATH`, and an allowed `ork api sym` is
`sym NAME` or `sym NAME in PATH`. *Proposed (S804):* an allowed `ork api files`
is `files ID`. *Proposed (S805, adj 822):* an allowed
`ork api spec` read-log line is `spec ID`. *Proposed (S812, adj 838,
roles.changed-base):* an allowed `ork api changed` read-log line is
`changed`. *Proposed (S813):* an allowed `ork api refs` read-log line is
`refs NAME` or `refs NAME in PATH`. A fresh session's brief
holds it merged (a repeated line shows once, newest last, at most 80 lines)
under `## Already read`. A retry starts its own log and no longer removes an
earlier attempt's log (S864, *proposed*). A cloud role
has none.

*Proposed (S255):* `chain_from` is an index into `roles[]` (omitted when 0).
The vendor chain of every role is derived from the role records from that
index on, so a retry that starts a fresh round restarts each role at its first
lineup row (decisions 214, 215, 216). A retry at a `rounds` pause and the
resume of a stopped run set it to the number of role records, in the same
update that advances `round`. `ork retry RUN --restart-chain` (S252, *proposed*;
adj 706) sets it at any other retry too. No other retry sets it. The older
records stay. `gate_from` is the index into `roles[]` from which gate FAILs count toward escalation (omitted when 0, S1542, adj 1074); `--restart-chain`, `--implementer` and a stopped-run resume set it, and a plain retry at a `rounds` pause does not.
The version stays 1; an older ork refuses a `run.json` with `chain_from`
because `Store.Open` uses strict keys, and an older ork refuses a `run.json` that has `gate_from` for the same reason.

*Proposed (S296):* `stopped_from` is the state a stop left: the state the run
was in, or for a paused run its `pending.state`. It is omitted until a stop.
`ork retry RUN` resumes a stopped run that has no `commit`, whose
`stopped_from` is not `setup` or `queued`, and whose worktree is intact.
A stopped run that has a `commit` and `stopped_from` `land`, with its
worktree and branch still there, is the exception (adj 458, adj 459):
`ork retry RUN` sets `land_fixes` to 0, `land_recheck` to true and `state`
to `land`, and does not change `round`. When the run is already at the
round cap, it sets `round_limit` to `round` + 1 so the one land fix can
start; otherwise it does not change `round_limit`. `--rounds` is
refused. `ork run` and `ork wave start` do not resume that run. Any other committed run stays
refused. For a run with no commit, the
resume clears `stopped_from`, `reason` and `dismissed_at`, advances `round`
(to the next round for the checks; unchanged when no implementer round ran
and the run re-enters `implement`), sets `round_limit` to that round plus the
grant for the checks (default 2), or to the round plus the grant minus 1 for
`implement`, whose round 1 is the first granted round (the first-pause floor
of 3 still applies), sets `wave` and `wave_name` (empty for an unnamed wave) when a start resumed it, replaces `relay_run` and `orchestrator_step` with the new
ledger run's, and sets `state` to `checks`, or `implement` when `roles[]` has
no implementer row. The older `roles[]`, `checks[]` and reports stay. The
version stays 1; an older ork refuses a `run.json` with `stopped_from`
because `Store.Open` uses strict keys.

A stopped run can be dismissed with `ork dismiss RUN` (S34, adj #117).
This sets `dismissed_at` to the dismissal time. It is omitted until then.
The snapshot keeps the run marked `dismissed: true`, hidden from lists,
Needs you and `ork status` text. Its findings are excluded from counts.
`ork status --json` includes the dismissed run. Dismissal keeps the record
and the run files. It removes a clean worktree and a merged branch, unless
another run owns the worktree. A worktree with uncommitted changes is kept, with
its branch, unless `--force` (S1923). An unmerged branch is kept unless
`--force`. Finished-run retention is unchanged.
A dismissed run still hides older stopped runs of the same slice.
*Proposed (S296):* `ork retry RUN` on a dismissed run resumes it only while its
worktree still exists, and clears `dismissed_at` when it does. Dismissal removes
the worktree unless another run owns it or it has uncommitted changes (kept
unless `--force`, S1923). `ork run` never resumes a dismissed run.
Repeating dismissal does not change the record. A run that is not stopped
returns `run is not stopped` (`ErrNotStopped`). The version stays 1.
An older ork refuses a `run.json` with `dismissed_at` because `Store.Open`
uses strict keys (`DisallowUnknownFields`).

A role's `denials` lists the tool name of each permission denial the vendor
reported. `denied_commands` (S45, adj #105) holds one `{tool, command, reason}`
entry per denial, in the same order. `reason` (*proposed*, S1731) is
the approval hook's deny reason for the call, capped to 200 characters with
`...` as `command` is, and left out when the vendor refused it alone.
`command` is the Bash command of a Bash call,
or the file path (`tool_input.file_path`) of a file tool. It never holds file
content, and it is left out for a denial with neither. A recorded command can
hold secrets, so it is capped, not scrubbed. CR and LF become spaces, then
every other control character (ESC, NUL, TAB and the rest) is removed from
commands recorded from S51 on (adj #106), so no escape sequence from them
reaches `ork status` or the TUI. A pre-S51 record keeps the text it stored.
Then at most 200 characters are kept including the trailing `...` (a longer
text is cut to 197 characters and `...`). ork does not remove secrets from it.
For that reason ork writes `run.json` and the other files it writes in a run
directory (the check logs, and a report ork saves from the vendor result) at
mode 0600, and writes an existing file back at 0600 (adj #106). A record with no
denied commands is written as before, and the version stays 1. A pre-S45 ork
refuses a run.json that holds `denied_commands`, because it refuses unknown
keys. A pre-S1731 ork likewise refuses a run.json that holds a denied command's
`reason`.

For a paused `question`, `ork answer RUN TEXT` resumes the role with the
answer; `--read PATH` also records PATH in the question's `read_paths` (adj 1274), which every later round of the run grants read-only. For a `shape`, `error`, `lost` or `interrupted` pause, `ork retry RUN`
calls `Engine.Retry` to rerun the pending role or step (adj #101,
`engine.pause-resume`). `lost` also means a hung role that the watchdog killed
(S182, *proposed*); its `reason` names the role, round, limit and, when ork recorded one, the
killed process group. The kill also reaches the processes below the role that
left its group (S236, *proposed*; see `design.md`); the record holds only the
group id, so nothing new is stored. `ork stop RUN` stops the run. Retrying a question
names `answer` and `stop`; answering a pause without a question names
`retry`.

Question `key` is optional and omitted when absent. It comes from a role report
line `Decision key: area.topic` under `## Owner needed` and is also copied to
`pending.key`. The proposed display field `EngineRun.key` carries it to the TUI.
*Proposed (S568, adj 592):* `pending.adj_id` is the adj record id of the answer
filed for the question: the record the answer decided, or the record already
decided for the key. It is omitted (zero) when nothing was filed. The rerun
brief's `Owner answer` section names the key and this id.

`writes` lists every slicer, adj and git write ork makes for the run, with
its argv, root, exit, error code and retry count, so a restart or the
owner can see exactly what ork changed (`state.writes`, S04). `argv` leaves
out the `--root` or `-C` that `root` records. A call that exits with the
tool error code `locked` (exit 3) is retried after 250 ms, 500 ms, 1 s,
2 s and 4 s, and every attempt is an entry: the first has no `retry`, the
retries count from 1. A failure that is not an exit, such as a timeout or a
missing binary, has `exit` -1 and an `error` text. Reads (`slicer show`,
`check`, `config`, `git status`, `rev-parse`) are not writes. As an exception,
all adj calls while filing an answer (`check`, `ask`, `decide`) are recorded
with tool `adj` and the project main checkout as root. Both writes receive
the caller's attribution through `--by`. ork's own edit
of `info/exclude` is a git write with argv `["exclude", ".worktrees/"]`.
If recording a CLI write fails, the writer returns that error and makes no
further retry. The CLI may already have changed the project.

## Run event states (S257, *proposed*)

One list of the states of a run that the owner or a script waits for. `ork
wait --until` takes it (S257), and the notify command (S311) and the batched
spec questions (S312) share it (adj 202, `cli.run-event-states`). Each name is
read from the run record, not stored in it:

| Name | Read as |
| --- | --- |
| `question` | `state` `paused` and `pending.kind` `question`, except a run that only waits for a slot or for the daemon |
| `awaiting-approval` | `state` `awaiting-approval` |
| `paused` | `state` `paused`, any `pending.kind`, except a run that only waits for a slot or for the daemon |
| `stopped` | `state` `stopped` |
| `landed` | `state` `committed` and `landed_at` set (`run.show` has `landed: true`) |

A question is also a pause, so a run on a question matches both `question` and
`paused`; `ork wait` reports it with its own exit code.
A run whose resume only waits for a slot (`ResumeWaiting`) or for the daemon
(those two `Wait` texts, `waiting for daemon rebuild` and `landing waits for
daemon build`) counts as in progress and matches no wait state (adj 613,
adj 807, `wait.paused-slot`). A pause that needs the owner still matches.
`ork wait` reads both hints from the status call, and `run.show` gains no field.

There is no `failed` name for now (adj 247, `cli.wait-failed-state`, which
narrowed adj 202). It would mean a slicer ledger run that ended with outcome
`fail`; the run record and `run.show` do not say that, and ork itself ends a
ledger run only with outcome `pass` or `stopped` (`internal/engine/engine.go:740`,
`internal/engine/states.go:890`). `ork wait --until failed` is an unknown
state. S311 can add `failed` to this list, with the ledger read it needs.

`ork wait` exit codes (adj 201, `cli.wait-exit-codes`, extended by adj 450):
0 a run changed state or entered an `--until` state, 3 a question is pending,
4 nothing is active, 5 timeout, 6 `--stage` and only a stage end (S403). With
several results in one read, 3 wins over 0, and 0 over 6. S311 uses the same
numbers 0, 3, 4 and 5.

## Engine display snapshot

The daemon's snapshot has an `engine_runs` list, built by the same code as
`ork status`. Each entry has `id`, `item`, `state`, optional `wait`, optional
`relay_run`, optional `pending`, `created_at`, and optional `denials` (an array
of distinct denial texts, `Tool` or `Tool: command`, in first-seen role order).
Texts are deduplicated across all roles. Repeats append a count, such as
`Write: /x.txt x2`. A denial with no command is its tool name alone. A record from before
S45 has no `denied_commands`, so its `denials` are tool names. Denials are
omitted when empty and rendered by status and the TUI (`ui.denials-display`).
*Proposed (S243):* text status counts the distinct denial texts and shows the
first cut to 40 runes (37 plus `...` when longer). The `denials` array,
`ork status --json` and the TUI's three-and-more display stay unchanged.
The *proposed* optional `error` field holds a recovery or background job error.
It lives in daemon memory only and is absent from `run.json`. It appears when
the run is not busy. The next job clears it; cancellation is not a failure.
The stored state stays unchanged (adj 116).
The *proposed* optional `unavailable` boolean marks a run with no engine because
its project is no longer registered. It has no owner actions and belongs in
Needs you. The daemon still returns its record and error to Go callers.
The socket reply returns the error alone; the next snapshot carries the row.
The *proposed* `projects.list.unavailable` list holds display-only project
statuses, separate from the registered `projects` list. Each has the recorded
project name, `unavailable: true` and its engine rows. Status includes these
groups with the same optional `unavailable` flag. Their snapshots contain
only stored engine rows and the *proposed* `unavailable: true` flag.
For a paused run, optional `pending` is the record's pending kind: `question`,
`shape`, `lost`, `interrupted`, `budget` or `error` (`ui.pending-kind`, adj #108). Other
states omit it; older snapshots may omit it too.
For a paused run, `wait` includes the pause reason or question and the next
command: `ork retry RUN` without a question, or `ork answer RUN TEXT`.
The `relay_run` and `created_at` fields link ledger progress and
order replacement runs for the Overview (`ui.engine-runs-read`,
`ui.run-join-key`, `ui.stopped-newer`). These are read-only display fields.
The *proposed* optional `updated_at` comes from the run record's last update.
It is omitted when zero. Snapshot and `ork status --json` include it.
Stopped Overview rows use it to show their age.
The optional `wait_started_at` comes from the persisted wait-entry timestamp
and is omitted when zero. Awaiting-approval and paused Overview rows count
from it using the current clock. For older records without it, they use
`updated_at`, then the run's start when neither timestamp is present. Those
older records cannot distinguish a metadata update from the start of a wait.

The optional `branch` and `worktree` display fields are *proposed* and come
from the run record. An omitted `merged` means the merge state is unknown;
true means merged and false means unmerged. The daemon supplies it from the
HEAD-change check (`landing.merge-detect`, adj #128). It remembers the last HEAD per project. The first successful HEAD
read and each changed HEAD check every committed branch with
`git -C PATH merge-base --is-ancestor BRANCH HEAD`. Exit 0 means merged,
exit 1 means unmerged, and another error leaves the state unknown. When that
error is a missing branch (`git rev-parse --verify --quiet refs/heads/BRANCH`
exits 1) and the run's worktree path no longer exists, nothing is left to merge
or clean, and the daemon sets the run's `cleaned_at` (S153, S263; adj 205). If
its `commit.sha` is in HEAD the run is from before S95 and nothing more is
recorded. If the commit is not in HEAD, or no usable commit is recorded, the
daemon also records `cleaned_reason`. The state stays `committed` and the row
shows no merge state. A missing branch with a worktree still there, or a git
error reading the branch or the commit (anything but exit 0 or 1), leaves the
state unknown. The daemon logs a merge detection error for a run once, and
again only when its text changes or after a pass for that run succeeded (S263;
adj 206); the memory is kept in the daemon process only, so a restart logs each
run's error once more. A pass does not write a merge
state for a run that was cleaned while git ran. An
unchanged HEAD adds no merge reads. While a pass runs, each run keeps the
value of the last pass, so a snapshot and the cleanup key never see "unknown"
because of a pass in flight; the pass writes its results back when it ends.
A cleaned run is not checked: its branch is gone, and it shows no merge state.

The optional `roles` array is *proposed*. Each entry carries `role`, `round`,
`vendor`, optional `model`, `effort` and `step`, `started_at`, optional
`ended_at` and `exit`. It omits process, session, report and usage data.
The daemon builds it from the run record for the run tree (`ui.run-tree`).
The TUI uses the linked ledger steps when present, or these role rounds when
the ledger run is absent from the active snapshot. In `ork status`,
`active_relays` keeps ledger counts only. Its `engine_runs` carries the same
*proposed* `roles`. The ledger `Relay` wire gains no tree field.

## Rules

- **Atomic writes:** write a temporary file in the same directory, then
  rename it.
- **One directory per run,** so parallel runs never write the same file.
- **Strict keys:** an unknown key in `projects.json` is an error naming it;
  new fields come with a version bump (`registry.unknown-keys`).
- **Zero means unset:** `global_cap`, `local_slot_cap`, `daemon_idle_minutes`, `cap` and
  `check_minutes` of 0 read as absent, and the default applies
  (`registry.zero-values`). `ork settings set` and `ork projects set` clear a
  value by writing 0, and ork does not write a zero value.
- **Versioned files:** every file has a `version`, and ork refuses a
  version it does not know. `projects.json` is at version 3 (S314,
  *proposed*); ork still reads version 1 files, which lack
  `daemon_idle_minutes` and are strict about it (a version 1 file with that
  key is an error), and version 2 files, which lack `owner` and
  `file_answers` and are strict about them. The next save writes version 3.
- **No secrets:** no tokens or credentials in any ork file. Fixture
  candidates are the exception: they hold raw vendor output at mode 0600
  under the state directory, never in a repo, and are redacted when the owner
  promotes one into `testdata/` (`vendor.fixture-candidates`).
- **Retention:** when more than 100 finished runs exist, the daemon removes
  the oldest run directories. It never removes a run whose branch is not
  landed, a run that is still active, or a run updated in the last 8 days, so
  the web dashboard's 7-day counts are whole (adj 1050). `runrec.Store.Prune` takes
  that age and a `landed` predicate and removes nothing without one. The daemon calls it
  once after recovery and once after each project merge-check pass, using
  cached merge results. Unknown and unmerged branches stay. A cleaned run
  (S95) counts as landed for this, whatever its merge state. Pruning removes
  run directories only; worktrees and branches require confirmed cleanup
  (`git.cleanup-key`, adj #152). Failed cleanup keeps the run record.


## Self-hosting (engine.self-host, adj 166)

*Proposed wire fields:* each status project carries `self_host` and
`behind_main`. Snapshots carry both fields and the existing global
`roles_running` state to the TUI for the idle notice. They are derived from
the daemon's VCS revision and the branch the main checkout is on, with no
registry field. A dev build without a revision or an unknown commit never
matches. Behind means a different branch tip that descends from the build
revision. Detached HEAD, an unborn branch or failed Git reads do not
establish behind state. The field remains named `behind_main`.

*Proposed (S103):* registered-project snapshots also carry `daemon_build`,
the daemon's build ID (omitted when empty). It refreshes the TUI's stale-build
marker after a daemon restart. Empty values keep the last known build, with
the startup daemon.info value as the fallback. Unavailable-project snapshots
remain unchanged.

*Proposed behavior and wording:* `daemon behind main: restart with ork daemon restart`.
It fires on any landing on the base branch, not only engine landings, while
no run is active. In the TUI it replaces the stale-build marker while shown. Text
doctor prints `[WARN] daemon behind main: restart with ork daemon restart`
on stdout. Status prints `ork: warning: daemon behind main: restart with ork daemon restart`
on stderr. The daemon continues using its original binary, never a relay
worktree build, and never restarts itself. See docs/design.md for wave
admission rules.

*Proposed (S315):* status projects also carry `build_command` when set.
Status and doctor then append `--rebuild` to the behind notice's command.
The TUI's landed action line offers `ork daemon restart --rebuild` for a
self-host project behind main with a build command. The explicit CLI command
checks status for running roles before building, names a busy run, and refuses
if status cannot be read, the project is not self-host, or the command is
unset. A failing or timed-out build keeps the old daemon running and prints
the last twenty output lines and `daemon not restarted`. No automatic build
or restart occurs. The build has a ten minute timeout.

### Vendor memory (S169, *proposed*)

The vendors that are out, and the rounds that wait for a vendor slot, are
daemon memory, with one exception (S299, *proposed*): the marks the owner sets
with `ork vendor out`. Nothing is in `run.json` or `projects.json`. A daemon
restart clears the rounds that wait for a slot (a run that resumes starts with
no wait) and the marks made by a rate-limit or out-of-credits exit, which last
the vendor's out minutes (`vendor_out_minutes` in `projects.json`: 60 by
default, 120 for codex; S1533, adj 1043) or until `ork vendor back`. An owner mark holds until `back`, or
until the time given with `--until`, and is written to `vendors-out.json`:

```json
{"version": 1, "marks": [
  {"vendor": "codex", "reason": "weekly limit",
   "since": "2026-11-03T23:56:00+01:00", "until": "2026-11-04T07:12:00+01:00"}
]}
```

`until` is absent for a mark with no end. The daemon rewrites the whole file
(a temp file in the same directory, then a rename, mode 0600) on every
`out` and `back` of an owner mark (it also syncs the directory), and a call
whose write fails changes nothing and returns an error. It reads the file once,
at start, and drops a mark whose `until` has passed. A file that is not valid,
or has a version this ork does not know, is reported on the daemon's standard
error and starts the daemon with no owner marks; the next owner mark replaces
the file. A stored mark of a vendor ork cannot run is not loaded, and the next
write drops it. The cloud slot cap (`codex` 1, `claude` unlimited) and the
shared two slots across `claude-local`, `codex-local` and `grok-local` are
built in, not registry fields. Each local vendor has its own out mark,
independent of its cloud twin. A run whose admitted primary implementer is
local reserves one shared local slot until it stops or commits, except while it
waits for approval or is paused: it gives the slot back then, and a resume takes
one again (adj 1341, S2139). Its local roles use
that slot one at a time. It takes no global/project cap slot. A
frontier-primary run still uses the global/project caps after local fallback;
each local role in that run takes a shared slot of its own. The cap class is
derived from the stored implementer lineup's first entry, never from the
currently executing role. Reservation handles and the serial local-role
queue are daemon memory. Shutdown cancels and joins roles before releasing
handles; recovery takes no local reservation, since an interrupted run comes
back paused and a resume takes a slot again (adj 1341, S2139). No new stored field or registry setting is needed.
Local fixture candidates use their launcher
name as the vendor directory. Local launchers inherit the daemon environment,
with no local endpoint, key or model setting in `projects.json`; a cloud
`vendor_env` entry never applies to its local twin. The run tree labels a
local role's cost `local`, with no dollar amount. No run-record schema
changes are needed. The proposed snapshot fields `vendors_out[]`
(`vendor`, `reason`, `since`, and `until`, absent for an owner mark with no
end) and `engine_runs[].vendor_wait` carry
them to the clients.

### Transient role detail (S99)

The output tail is daemon memory only. It is never a `run.json` field and is
never copied to a report file. Each role attempt resets its 2 KB tail and
live token count; ended attempts and daemon restarts expose no tail. Run
environment values selected by the rule in tui.md are masked before
text enters the buffer. The rule cannot mask secrets it does not know.

The proposed snapshot fields `engine_runs[].tail`, `tokens` and `cost_usd`
carry transient assistant text, recorded plus live tokens, and completed
round costs. The proposed role display fields `tokens` and `cost_usd` copy
the existing RoleRecord values. Final Result usage remains the authoritative
persisted usage; live usage never writes the record. This adds no state file.
Vendor raw output and final reports keep their existing handling; this tail
rule does not redact those independent artifacts.

Proposed snapshot flags `usage_known`, `live_usage_known` and
`tail_truncated` carry usage presence (including reported zero) and whether
the memory buffer dropped older text. These flags are not written to disk.
A stored zero cost from a vendor without a cost field is displayed as `$-`.
*Proposed* (S129): any finished role with zero stored cost shows `$-`; a
non-zero cost is displayed regardless of vendor. A finished role with zero
tokens and zero cost has no recorded usage and shows `tokens -  $-`.
These recorded values cannot distinguish unrecorded usage from a reported zero.
