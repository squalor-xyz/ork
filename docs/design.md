# Engine design

How ork runs a wave of slices. Owner decisions are cited by adj key.
Anything not backed by a decision is marked *proposed*. Vendor CLI behavior
marked *unverified* must be confirmed by the vendor spike before code
depends on it.

## Shape

```
ork (TUI)  ork status --json (CLI)
     \           /
      unix socket (JSON)
           |
       ork daemon  -- run records, registry (state.md)
       /    |    \
  slicer   adj   git        <- CLI calls only
           |
   role processes: claude -p / codex exec / grok -p   (one per role round)
```

- **The daemon** owns waves, slices and role processes. The TUI and the
  CLI are clients (`daemon.lifetime`).
- **Start.** Running `ork` starts the daemon if no live socket exists. A
  CLI command that needs the daemon does the same: it calls its start
  function once when nothing answers, then retries the socket for a few
  seconds. The daemon exits when no wave is running and no client has been
  connected for `daemon_idle_minutes` (10 by default; 0 means the default;
  `daemon.idle`, `daemon.start`). The timer stops while any client is
  connected and starts again, in full, when the last one leaves. An active
  engine run also holds off idle exit (S17). A run that failed to reconcile
  does not hold off idle exit or daemon stop. A background failure still
  counts as active while its state is active. A run waiting
  for approval or an answer may idle-exit; it is recovered on restart. The start runs `ork daemon run`
  from the same binary, detached in its own session with stdin and stdout on
  `/dev/null` and stderr appended to `daemon.log` beside its socket (mode
  0600 on creation), and does not wait: the command waits for the socket for
  five seconds (S13). A daemon that finds the lock held while nothing
  answers retries it for two seconds, because an idle exit unlinks its
  socket before it releases the lock (S13).

- **Autopilot pass.** The autopilot lives in the daemon, behind an allowlist
  that `ork auto on|off` edits (adj 1069, adj 1070). *Proposed (S1594):* the
  daemon's background work includes one autopilot pass every 10 minutes, and a
  daemon restart does not reset the wait: the first pass after a start comes
  when what is left of the interval since the last completed pass has run
  out, or at once when that is already past, and `ork auto status` keeps only
  the time of the last pass of each project across a restart (adj 1461). For
  each project with `auto` set it runs the wake steps in process, as
  `project.wake` does, and then it saves the session handoff once
  (`internal/daemon/auto.go`, `autoPass`). *Proposed (S1617):* after the wake
  steps of a project comes its refill step (`internal/daemon/autorefill.go`,
  `autoRefill`). It reads the free cloud and local slots (`slotUseLocked`) and
  reads nothing when none is free. *Proposed (S1984):* it walks the release
  targets in the order of their first unfinished slice in the list, and each
  target's planned waves from lowest to highest (`internal/daemon/wavenext.go`,
  `waveGroups`, `narrowWave`). A group's candidates are the members of every
  parallel set of its planned wave, in plan order (adj 1256). One pass takes from
  one parallel set (adj 692): once a slice has started, only from its set. The
  refill works in rounds until the free slots are
  full or a round takes nothing: a round takes the candidates that fit those
  slots, a local plan counting against the local slots, and a slot reserved for
  a slice that did not start is given back. Held and needs-owner slices are left
  out (adj 1068, adj 1070). It runs the spec check on the slices a round took
  and starts each ready one with `startWave`. A slice
  with a spec question is skipped, and the question is filed in adj under its
  decision key, or under `autopilot.ITEM-qN` when it has none
  (`autoAskSpecQuestion`; adj 1071). A project with no adj, or with
  `file_answers` off, files nothing and skips the slice. The started and
  skipped slices are kept for `auto.status`, a slice skipped with reason
  `finding` with the finding texts in `findings` (`internal/daemon/autorefill.go`,
  `autoNotReady`; adj 1454), and with them the free slots the step left and
  why each slice that did not start waited (`AutoFree`, S1984; adj 1250;
  none when the step returned an error), and an error of the step, or owner
  text the spec check leaves with no question, joins the
  project's error. A project's error is kept for
  `auto.status` and the pass goes on with the next project. While a pass runs, each project it covers with no result from it yet is kept as pass in progress since the start time of the whole pass (adj 1271). *Proposed (S1618):*
  between the wake steps and the refill comes the recovery step
  (`internal/daemon/autorecover.go`, `autoRecover`). `recoverKind` names the
  runs it may retry: a stop on exit connection or unclassified, a pause of
  kind lost, interrupted or error, and a stop on rate_limited or
  out_of_credits once `Vendors.IsOut` is false for the vendor. It leaves out an
  owner stop, a run with nothing to resume (`engine.NotResumable`), a run a
  newer run of the item supersedes, a run whose resume already waits for a
  slot, and a stopped run that is dismissed, has no worktree or shares its
  item with another unfinished run, all of which `run.retry` would refuse. A
  daemon restart loads no stopped run into the run manager, so the step also
  reads the stopped runs from the run store (`autoRecoverable`), and a run
  stopped before a restart is retried after it. A stopped run needs a free slot
  in its pool, counted down for each retry in the pass. The step prepares each run as
  `run.retry` does and calls `ownerRunReply`, so the retry is the owner's
  (adj 1086). The run ids it retried are stored in `auto-retried.json` in the
  state directory before the retry starts (`autoRetriedAdd`), so a run gets
  one retry across restarts. *Proposed (S1619):* after the refill comes the
  spec-ahead step (`internal/daemon/specahead.go`, `specAheadShare`, `specAheadOne`; adj 1083). When
  `SpecAheadPick` counts fewer than the project's `spec_ahead_buffer` slices (default 8; S1898, adj 1175) placed in a wave, it drafts the next
  up to 5 unspecced slices per project in list order (`specDraft`), and a slice skipped before a draft does not count toward the 5. *Proposed (S2171):* it also drafts `no_files` slices, promoting a row with no slice file first (`promoteRow`), and a pass runs spec-ahead after every project's refill, one slice per project per round, starting after the project that drafted last (`specAheadShare`; adj 1407, round-robin). It applies each section with no problem
  (`specDraftApply`), puts the spec-ahead note on the slice, commits the slice's tracking files on main when `wake_commit` is on (S2057, adj 1296; with it off nothing is committed), and runs `specCheck`.
  A draft with an owner question is filed in adj as `autopilot.ITEM-draft`, then
  `autopilot.ITEM-draft-2` and so on (`engine.AskRecord`; adj 1235), and the
  slice is skipped. With no adj, or with `file_answers` off, nothing is filed, so
  the draft's spec fingerprint is kept in `auto-asked.json` (*proposed*, S1986;
  `internal/daemon/specahead.go`, `setAsked`), and the slice is skipped with
  "draft question unanswered" until an answer given with `ork spec draft` and
  `--answer` leaves a draft with no question, or until the spec changes. A
  question that is open or closed skips the slice with no new draft (adj 1233). With `auto_answer_routine` on and every question of the draft marked routine, ork decides the new record as `ork-autopilot` (`internal/daemon/specahead.go`, `specAheadOne`; adj 1451), once per slice (adj 1453); a later draft question waits for the owner. A decided question is redrafted from once, and each
  decided question goes into the brief as adj holds it (adj 1229, adj 1234). *Proposed (S2227, adj 1485, adj 1490):* when that record's decision takes every recommended option and the saved draft matches it (`citeRecommendedDraft`, `citeEntry`), the pass runs no draft: it cites the record in the saved sections and applies them. The
  record's number is stored in `auto-redrafted.json` before the redraft starts,
  and a redraft that the cap or a move of main stopped does not count. Once per pass, when `dashboard_artifact` or a
  `report_artifact` is set, the pass builds the publish pages
  (`internal/daemon/dashpublish.go`, `dashboardPublish`; adj 1063), through the
  code that `ork dashboard publish` uses. A session still publishes them. The
  next timer is set when a pass ends, so passes do not overlap. While any project has `auto`
  set the daemon does not idle-exit; a registry it cannot read counts as none.
  The pass results are held in memory and are gone after a restart. A daemon
  that exits lets a tracking commit in flight finish, so git leaves no
  `index.lock`, and cancels the rest of the pass. *S1646 (adj 1111, decided: pass-any):* `auto.pass` (`ork auto pass [PROJECT]`) runs one pass now (`internal/daemon/auto.go`, `autoPassNow`). It sends the request to the loop (`autoLoop`), which runs `autoPassFor` on its own goroutine and context, so it never overlaps the timed pass and a client that leaves does not cancel it; the timer restarts after it. With a name it runs that project whatever its switch and leaves the switch alone; with none it runs the projects with `auto` set and is refused when there is none. It replies with the `auto.status` result. A daemon with no loop runs the pass in the call. *S1897 (adj 1068, adj 1174, adj 1176; decided):* each project's pass first approves its qualifying runs that wait at approval with a PASS card (`internal/daemon/autoland.go`, `autoLand`), the wake push pulls with `--ff-only` first, and a pass that hits an error runs the project's `notify_command` with `ORK_EVENT` `auto-failure` (`internal/daemon/notify.go`, `autoNotify`). *Proposed (S1985):* an open question of an auto-on project is held rather than sent. A question that holds work is a blocker, and the pass sends it as `auto-question` once, and only when a cloud slot is free and no ready slice can take it (`internal/daemon/blockers.go`, `autoQuestions`). The other questions are held, and the pass sends one `auto-summary` per local day, at or after 08:00, to each notify command (`summarySends`). A paused question run of an auto-on project gets its `question` notice from the pass when work stalls (`pendingQuestion`). The notices sent are kept in `auto-questions.json`. `ork status` and `ork wave tick` list the blockers apart from the held questions (`markOwnerBlockers`). The pull and push skip with an error if a landing holds the project lock (`internal/daemon/wake.go`, `projectWake`).

- **Stop and restart (S46).** `ork daemon stop` requests shutdown over the
  socket. It refuses while a role or engine job is active, unless `--force`
  is given. The daemon closes admission before cancelling and waiting for
  jobs. It writes the reply before closing the socket. The CLI waits for
  the socket to disappear. `ork daemon restart` then starts the current
  executable and waits for it to answer. A restart keeps the existing saved
  PATH folders the shell lacks, naming them in a warning, unless `--drop-path`
  is given (S2213, adj 1463; `internal/daemon/restart.go`, `SaveRestartPath`).
  Stopping an absent daemon succeeds.
  A socket that refuses connections also means absent; restart uses the normal
  start path, which clears the dead daemon's stale socket.
  *Proposed:* both commands use the normal exit codes and accept `--json`.
  A daemon that predates `daemon.stop` answers `unknown_method`. Both
  commands then exit 1 without starting anything. They print the pid from the
  pid file and `kill -TERM PID`, and warn that a role is running (an active
  relay with running roles, or an engine run not idle) or may be running
  (the status call failed). The hint's status call has a five-second timeout;
  on expiry it warns that a role may be running. ork sends no signal itself
  (decision 118). The owner runs the kill, then `ork daemon restart`.
  An unreadable or invalid
  pid file gives the pid file path instead of a pid. *Proposed:* the wording.

- **Waiting through a restart (S734, *proposed*; adj 753-755).** A CLI call
  whose connection ends with EOF or a reset before the daemon replies is a
  daemon restarting, for example after its own auto-rebuild. The call prints
  `ork: waiting for the daemon to restart` on stderr once and tries again
  against the restarted daemon, polling for the same time that the command
  waits for a started daemon (five seconds by default). A dial that is refused
  goes through the existing start-and-wait of the connect step and prints no
  waiting line; a refused dial after a dropped connection is part of the retry.
  The request itself is sent again once (adj 753): the retry polls the socket
  and the build check until the time passes, but a call whose connection ends
  a second time after the request was sent fails with `the daemon dropped the
  call again at SOCKET after it was sent a second time: ERROR`. When the time
  passes first the call fails with `the daemon did not answer at SOCKET within
  TIME: ERROR`. Both name the socket and the last error. When the last error
  is a refused or failed dial, the error text is cut to its cause (`connect:
  connection refused`), so the socket is named once. An error the daemon
  sends is never retried, and a cancelled context ends the wait at once.
  A command that makes one request through `callRewriting` retries that
  request. A command that makes its own requests inside `withDaemon` retries
  only the connect and the build check. *Proposed:* the wording.

- **Build identity** (`daemon.build-id`, adj #102). The executable reads
  `vcs.revision` and `vcs.modified` from `runtime/debug.ReadBuildInfo`.
  Without a revision it uses the build-time `version` variable. *Proposed:*
  the wire spelling is `REVISION+modified=true|false`. Status includes
  `build_id` and `roles_running`; the latter conservatively includes active
  engine jobs and unreadable run state. *Proposed:* `daemon.info` returns only
  `build_id`, without loading the registry or reading projects. Commands,
  TUI startup, stop/restart and doctor use this cheap call for build checks.
  Doctor also reads status for the self-host restart notice, including while
  roles run; a failed
  status read omits that notice and does not fail doctor.
  `ork status` makes one full status read. Commands warn on stderr when the
  daemon build is stale, including an older daemon with no build ID. The
  warning names `ork daemon restart`. An `unknown_method` reply from an older
  daemon means build `unknown`, which is stale. Doctor probes an existing
  daemon without starting one and reports a mismatch as a warning. A mismatch
  does not change the command's exit code. Revision plus modified state
  cannot distinguish two builds of different edits at the same revision.
  CLI checks ignore revision differences when both builds have clean 40- or
  64-hex revisions and a registered repository proves that no binary input
  changed. In registry order, the first repository containing both commits
  supplies `git diff --quiet R1 R2 -- . ':(exclude).slicer'
  ':(exclude)docs' ':(exclude,glob)*.md' ':(exclude,glob)**/*_test.go'
  ':(exclude)testdata' ':(exclude).github'`. Only exit 0 suppresses the
  warning. Unknown revisions, modified builds and failed comparisons keep
  the warning. Root Markdown is excluded; embedded Markdown such as role
  prompts and CLI instructions counts. Each search is bounded to ten seconds.
  Warnings still print once per command, including on stderr with `--json`.
  The TUI keeps its build-string comparison.
  `ork daemon status` probes without starting a daemon and exits 0 when none
  runs. It prints the socket, pid (or unknown), short build, stale state,
  running roles and self-host behind-main state. A failed status read leaves
  the roles and main lines out but keeps the build and pid. Its JSON includes
  `running`, `socket`, `cli_build_id` and, when running, `build_id`, `stale`
  and a known `pid`; `roles_running` and `behind_main` are present only after
  a successful status read. Doctor always prints a daemon line and includes
  `daemon_running` and a known `daemon_pid` in JSON. Its behind-main warning
  is followed by a line `       roles are running; restart waits` while roles
  run, so no doctor line passes 80 columns; its JSON `behind_notice` keeps
  the text as the suffix ` (roles are running; restart waits)`.
- **Socket.** `$XDG_STATE_HOME/ork/ork.sock`, else
  `~/.local/state/ork/ork.sock`. The directory is created with mode 0700 and
  the socket is mode 0600.
- **Single instance.** The daemon holds an exclusive lock on `ork.pid`, beside
  the socket, and writes its pid there. A second daemon cannot take the lock
  and exits with an error that names the running pid. A daemon that takes the
  lock removes a socket left by a dead one (a stale socket) and replaces it,
  but only after a short dial shows that nothing answers on it; a socket that
  answers, for example under a deleted pidfile, also gives the refusal. It
  refuses to remove a file at the socket path that is not a socket. The pid is
  written before the file is shortened, so it is never read empty. The socket
  path is limited to 103 bytes (macOS), and the directory is set to mode 0700
  even if it existed. The pidfile stays after exit, because the lock, not the
  pid in it, says whether a daemon lives.
- **Protocol.** One JSON message per line (`internal/ipc`). A client sends
  `{"id","method","params"}` and the daemon answers `{"id","result"}` or
  `{"id","error":{"code","message"}}`, with the id as the client sent it.
  Requests on one connection are answered in order. A slicer or adj tool error
  keeps its `code` and `message`; any other failure has code `internal`.
  Methods (`internal/daemon`; S03, and `subscribe` and `refresh` from S15):

  | Method | Params | Result |
  |---|---|---|
  | `status` | `{"project"?}` | `{"build_id","roles_running","projects":[{name, path, adj, needs_you, open?, held?, spec_questions?, active_relays, engine_runs, errors?}]}` |
  | `daemon.info` (proposed wire) | none | `{"build_id"}`; no registry or project reads |
  | `daemon.stop` (proposed wire) | `{"force"?}` | `{"stopped":true}`; `daemon_busy` refuses active work without force |
  | `snapshot` | `{"project"}` | the project's `source.Snapshot` (`items`, `deps`, `goals`, `runs`, `open`, `decided`) from the cache, plus the daemon's `engine_runs` array and *proposed* `board_runs` (neither is a Part); *proposed (S103)* `daemon_build` is the daemon's build ID, omitted when empty, for refreshing the TUI stale-build marker; each part is `{"value", "age_ms", "read_at"?, "stale"?, "error"?}`: the last good value, its age in ms (0 if never read), when it was read (absent if never), and the last read's error; the result's `project` is the registry entry as `projects.list` returns it, with `vendor_env` keeping its keys and masking every value as `***` (adj 701) |
  | `item.park` (proposed wire, S67) | `{"project","item"}` | `{"item"}`; slicer park at the registered root, then refresh Items and Deps; an unfinished run on the item is `refused`, naming the run; *proposed (S396):* an unfinished run found after the write undoes the park with slicer unpark, then Items and Deps are refreshed and the call is still `refused`, naming the run; a failed unpark is `internal` and says the item is parked although the run is unfinished; an item id that starts with `-` is `bad_params` |
  | `item.unpark` (proposed wire, S67) | `{"project","item"}` | `{"item"}`; slicer unpark at the registered root, then refresh Items and Deps; runs do not block unpark; an item id that starts with `-` is `bad_params` |
  | `item.move` (proposed wire, S67) | `{"project","item","other","position"}` | `{"item","changed"}`; position is `before` or `after`; compare the item's index in slicer list before and after the write, then refresh Items and Deps; blank fields or an invalid position are `bad_params`; an item or other id that starts with `-` is `bad_params`; slicer errors keep code and message |
  | `item.note` (proposed wire, S171) | `{"project","item","text"}` | `{"item"}`; slicer note at the registered project root, then refresh Items; a failed refresh after the write is not an error; blank item or text is `bad_params`; an item id that starts with `-` is `bad_params`; slicer errors keep their code and message |
  | `feedback.file` (proposed wire, S723) | `{"project","tool","kind","proposal","evidence","by","item","run"}` (item and run optional) | `{"key","project","filed","existing","asked","near","covered"}`; files one tool feedback entry from outside a run through `engine.FileToolFeedback` (key, dedupe by `slicer add --key`, target routing, near-duplicate notes; a `feature` entry is asked in adj); `project` is where it was filed or asked; a refresh of the target's Items and Deps follows and a failed refresh is not an error; a blank or bad field, a kind other than the three, a blank `by` or an item that starts with `-` is `bad_params`; an unknown project is `not_found`; slicer errors keep their code; *proposed (S767):* a failure after the item was filed has a message starting with `filed ID in PROJECT, but` and says running `ork feedback` again is safe; the error keeps the code of the failed tool call; writes no run record |
  | `item.show` (proposed wire) | `{"project","id"}` | `{"detail"}`; slicer show for the registered project; an id that starts with `-` is `bad_params` |
  | `wave.start` (`run.launch-wire`; proposed shape) | `{"items":[RunParams...]}`; each item has `project`, `item`, `well_specified`, `split`, optional `lineup`, `budgets`, `expected` and, from S265 (*proposed*, adj 191), `allow_no_check` as in `run.start` | `{"wave","items":[{"item","run"?,"error"?}]}`; one wave id, one project, admission errors kept per item; a project with no check command refuses the whole wave with `refused`, before any member is admitted, unless every item has `allow_no_check`; *proposed (S215):* an optional `"name"` starts a saved wave: the project must have a wave of that name (else `not_found`) and every item must be one of its members (else `bad_params`), both checked before any read of slicer or admission; the name is stamped on each run record as `wave_name` and returned as `"name"`, and the wave id is still a fresh one |
  | `wave.define` (proposed wire, S215) | `{"project","name","items":[ID...],"replace"?}` | the saved wave `{"project","name","items","created_at","updated_at"}`; the project must be registered (`not_found`, with the registry guide text); the name and items follow the rules in docs/state.md (`bad_params`) and every item must be listed by `slicer list --all` (`bad_params` names the unknown one); a name the project already has is `duplicate_name` unless `replace` is true; written to `waves.json` under a lock of its own |
  | `wave.list` (proposed wire, S215) | `{"project"?}` | `{"waves":[{"project","name","items":[{"item","status","title"}],"created_at","updated_at","error"?}]}` in the order saved; `status` and `title` come from one `slicer list --all` for each project that has a wave to show, and a member that list lacks has status `missing`; a project whose slicer read fails (or that is no longer registered) puts `error` on its waves and the members carry no status, and the other projects still list; an unknown `project` filter is `not_found`; slicer runs on each call; nothing is written |
  | `wave.rm` (proposed wire, S215) | `{"project","name"}` | the saved wave that was removed; `not_found` when the project has no wave of that name |
  | `wave.stop` (proposed wire) | `{"wave"}` | the same wave result; stops each unfinished member through `run.stop`, skips final members |
  | `wave.approve` (*proposed* wire, S222) | `{"wave"}` (a `wave-` id: anything else is `bad_params`; an unknown wave is `not_found`) | `{"wave","items":[{"item","run","outcome","error"?,"state"}]}`, every run of the wave in start order; approves each run that awaits approval one after the other through the path of `run.approve`, which returns once the run rests again, and stops at the first run that does not end `committed`; `outcome` is `landed` (committed with `landed_at`), `committed` (committed without a landing, `stop_after` `commit`), `failed` (an error, or the run rests in another state: a landing that went to its fix round is `awaiting-approval` with `land_fixes` above 0, and `state` says which; the loop stops here), `not-attempted` (waits for approval, after the stop), `not-waiting` (in another state, left alone) or `done` (already committed). A wave with no run awaiting approval, or with a human check open on any waiting run, is `refused` before anything is approved; the refusal names each run and its open checks. It never ticks or marks a check. The call checks its context between runs: when it is cancelled the runs not yet approved are `not-attempted` and the one in flight finishes |
  | `wave.suggest` (proposed wire) | `{"project", "next"?, "release_target"?, "wave"?}` | slicer's `plan-parallel` result with the engine rule applied (S218; see Self-hosting), annotated from the current list with each item's `release_target` (falling back to `pass`) and `planned_wave`; `next` narrows to one planned wave's first parallel set within the effective cap and adds `next: {release_target, wave, cap, deferred}` (adj 691-693). Slicer runs on each call, not from the cache |
  | `roles.matrix` (proposed wire, S168) | `{"project"}` | `{"markdown","rows":[{"id","role","agent","vendor","model","reasoning","note","use"}],"rules":[{"id","text"}]}` from `slicer relay-roles show --json`: slicer's own text (*proposed*, S173: `vendor`, `model`, `reasoning` and `note` are omitted when empty), and for each row what ork does with it (`use`: `used as claude\|codex\|grok`, `UI pass row, ...`, `Spec check row, ...` and `Spec draft row, ...` (*proposed*, S2229, adj 1484) (every row that the project's role row setting or a rule classifies), `skipped: no adapter for AGENT` (a Gate row uses these same adapter words: `used as claude|codex|grok`, or `skipped: no adapter for AGENT` when the agent has none), `not run by ork`, `not used: ork has no role ROLE`); read-only, no slicer write; slicer's error keeps its code and message; slicer runs on each call |
  | `matrix.apply` (*proposed*, S250) | `{"project","set","dry_run"?}`; `set` is a JSON object with exactly one of `ops` and `replace` | `{"slicer": RESULT,"warnings": [...]}`; passes the set unchanged on stdin to `slicer relay-roles apply --stdin --render --json --root ROOT` in the registered project's main checkout, with no run record and the write left uncommitted. A dry run replaces `--render` with `--dry-run`. Slicer validates all other set contents and owns the atomic save and revision guard. Its result is preserved under `slicer`. Each resulting row with no ork adapter whose `add` or `set` step has `changed: true` gets `ID: agent "AGENT" has no ork adapter: a plan skips this row`. Untouched rows get no warning. Slicer's refusals keep their code and message, including `stale_revision` and `usage` for an unsupported `replace`. An argparse `invalid choice: 'apply'` refusal (exit 2) becomes `slicer_too_old: slicer relay-roles apply is not available in this slicer; upgrade slicer (ork doctor --upgrade)`. Missing project or invalid set shape is `bad_params`, an unknown project is `not_found`, and neither calls slicer. Doctor's minimum version stays unchanged. |
  | `matrix.copy` (*proposed*, S261) | `{"from","to"?,"all"?,"dry_run"?,"expect_steps"?,"expect_rows"?}`; exactly one of `to` (project names) and `all` (every registered project except `from`); `from` is never a target; `expect_steps` maps a project name to the `steps` its preview showed (S548, owner decision `matrix.copy-bind-preview`); `expect_rows` maps a project name to the `digest` its preview showed (S558, owner decision `matrix.copy-bind-content`) | `{"from","projects":[{"project","status","steps"?,"digest"?,"warnings"?,"error"?}],"partial"}` in request order. Copies the matrix of the registered project `from` to each target (owner decisions 2026-11-25: the owner names the source on each call; rows and rules; each target keeps its own Spec check, Spec draft and UI pass rows and rules (*proposed*, S2229, adj 1493: the target's `Spec draft row (rNN)` rule and its row are kept too, and a target with no `Spec check row (rNN)` rule is still refused)). It reads both matrices with `slicer relay-roles show --json` and sends a whole-matrix `replace` to `slicer relay-roles apply --stdin` in each target's main checkout, with no run record; slicer owns the file and the write is left uncommitted. Rows are the source's, in order, without ids, so slicer adds them; the target keeps by id its spec check and UI pass rows (owner decision 2026-11-24, `matrix.copy-settings-rows`: the rows that a rule names as `Spec check row (rNN)` or `UI pass row (rNN)`, the rows listed in the target's `spec_check_rows` and `ui_pass_rows` settings, and its `Local spec check row (rNN)` and `Local UI pass row (rNN)` trial rows) at the places of the source's own such rows, which are not copied, and a source row equal to a target row (role, `when`, agent, vendor, model, reasoning and note) is kept by id too, so that a second copy changes nothing. Rules are the target's rules that name those rows first (slicer moves no rule), then the source's other rules (a source rule that names a row of the source's own sets is not copied); a copied rule of the same text as a target rule keeps its id. Row ids in copied rule text are rewritten to the target's, whole tokens `rNN` only: when a rule names a row that slicer adds, a first dry run learns its id from the `add` steps, which keep the order given, and a second dry run checks the rewritten set and must add the rows under the same ids as the first (otherwise the project fails with `add_id_mismatch`, comma-separated id lists, a statement that nothing was written to it and a `preview again, then copy` hint). Every target is checked with a dry run first; with `dry_run`, or when any check fails, nothing is written. In a write with `expect_steps`, a target that has an entry there must make exactly those steps (the same `op`, `id`, `changed` and changed set `fields`, in order) in its dry run, else it is refused with `stale_preview`, written nothing and counted in `partial` when others changed; the other targets go on. A target without an entry is not bound, and `dry_run` ignores `expect_steps`. A would-change preview carries `digest` for the project: a SHA-256 (`sha256:` and hex) of the rows and rules the copy plans for it (each row's id, role, `when`, agent, vendor, model, reasoning and note, and each rule's id and final text). In a write with `expect_rows`, a target that has an entry there whose planned rows now hash to another digest (a source row or copied rule text was edited after the preview, which leaves the steps as they were) is refused with `stale_preview` in the same way, written nothing, while the other targets go on; a target without an entry is not bound, and `dry_run` ignores `expect_rows`. Otherwise each target is written, one at a time, with `expect` set to its dry run's `revision_before`, and a refusal does not stop the others. `status` is `would change` (checked, not written), `unchanged` (slicer reports `changed: false`; no write), `changed`, `skipped` (the project has no matrix: `error` has `no_relay_roles` and `run ork projects setup P relay-roles-init`) or `failed` (`error` is slicer's or ork's code and message, unchanged); `partial` is true when a write changed some projects and failed others. `warnings` name a kept rule that names a row the copy removes (`u6 names r4, which the copy removes`) and, once per agent, an agent with no ork adapter among the rows slicer adds. ork's own refusals, per project: `no_spec_check_row` (the target has no rule that names a Spec check row; the message names `slicer relay-roles rule-add` without repeating the project name) and `copy_conflict` (a copied rule names a source row that the copy does not copy, such as a row of the source's spec check or UI pass sets). A missing `from`, both or neither of `to` and `all`, an empty `to` or a target equal to `from` is `bad_params`, an unknown project is `not_found`, and neither calls slicer; an unreadable source keeps slicer's code and message; an argparse `invalid choice: 'apply'` refusal becomes `slicer_too_old`. |
  | `matrix.edit` (*proposed* wire, S173) | `{"project","op","id"?,"fields"?,"before"?,"last"?,"text"?,"preview"?}`; `op` is `add`, `set`, `remove`, `move` or `rule-edit`; `fields` maps a flag name (`role size effort importance urgency well-specified split sliver agent vendor model reasoning note`) to a text value for `add` and `set`: an absent name is not passed, an empty value clears the field; `move` takes exactly one of `before` and `last`; `rule-edit` takes `id` and `text` | `{"command","warning"?,"id"?,"done"}`; previews (`preview`, `done` false) or runs one `slicer relay-roles` write in the registered project's main checkout with `--render`, with no run record; the change is left uncommitted for the owner, and slicer owns the file; `command` is the line the owner confirms, quoted for a shell; slicer's refusal comes back with its code and message; `warning` when `fields.agent` matches no adapter (`agent "X" has no ork adapter: a plan skips this row`), and the edit still runs; `id` is the new row after `add`; a missing project, an unknown op, a missing id, a field name outside the list, `fields` on `remove`, `move` or `rule-edit`, a blank text or a text that starts with `-` and has no space (slicer's parser would read it as a flag) is `bad_params`, with no slicer call; no cache refresh, because `roles.matrix` reads slicer on each call |
  | `wave.overlap` (proposed wire) | `{"project","items":[ID...]}` | `{"overlap":[{"a","b","shared"?}]}` from `slicer deps --overlap`; `shared` is absent when a pair shares no path; fewer than two items is `bad_params`; slicer runs on each call |
  | `subscribe` | `{"focus":[names]}` | none; the connection gets notices (below) and the named projects become visible |
  | `run.landcheck` (*proposed*, S217) | `{"run"}` | `{"base"?,"blockers"?,"reason"?,"error"?}`; current advisory landing check; absent fields are empty |
  | `refresh` | `{"project"}` | none; reads every part of the project now and returns once they are read |
  | `projects.list` | none | `{"projects":[...]}`; an empty registry is valid; each project's `vendor_env` keeps its vendors and keys and masks every value as `***` (S192, adj 701) |
  | `projects.show` (*proposed*, S247) | `{"name"}` | `{"project","global","slicer":{"config","matrix","errors"},"adj"}`, in that key order, every part present: `project` is the registry entry as `projects.list` returns it (`vendor_env` keeps its keys and masks every value as `***`; S192, adj 701); `global` is the `settings.get` result; `slicer.config` is the object `slicer config --json` prints, unchanged; `slicer.matrix` is `{"rows":[...as roles.matrix...],"rules":[...],"revision"?}` from `slicer relay-roles show --json`, with `revision` copied when slicer prints one and omitted otherwise; a part slicer could not read is `null` and `slicer.errors` holds `{"part":"config"\|"matrix","code","message"}` with slicer's own code and message (a project without `.slicer/` has both null), and the call still succeeds; `adj` is `{"enabled","config_file"}`: `enabled` is the registry flag and `config_file` is true when `.adjudicate.json` is a regular file (a stat; ork does not read it); a blank name is `bad_params` and an unknown project `not_found`, with no slicer call; read-only, nothing is written and no lock is held beyond the registry read; slicer runs on each call |
  | `projects.add` | `{"path","name"?}` | the added project; the first add creates the registry |
  | `projects.rm` | `{"name"}` | none; *proposed* `project_busy` refuses unfinished runs |
  | `projects.set` (*proposed*, S161) | `{"name", ...}` plus at least one of `push`, `bell` (a boolean, S224, *proposed*), `ui_doc`, `ui_pass_skills` (a list, S209), `spec_check_rows` (a list, S258), `ui_pass_rows` (a list, S344), `worktree_pattern`, `branch_pattern`, `check_command`, `check_minutes`, `cap`, `budget_minutes`, `budget_tokens` and, from S174, `environment_lines` (a list), `ref_bundle` (a list of absolute file paths, S1420, adj 1014), `permissions` (`{ROLE: "read-only" or [patterns] or null}`) and `vendor_env` (`{VENDOR: {KEY: "value" or null}}`), and, from S265 (*proposed*), `implementer_preset` (`go` or `python`) and `allow_add` (`{ROLE: [patterns]}`), and `dry_run` (a boolean, S248, *proposed*), which the field check ignores | `SetProjectResult` (`{project,added?,already_listed?}`, S307, adj 512), with pattern lists grouped by role; with `dry_run` the project as it would be saved, without saving it, every check of a real call running; otherwise the project as saved; in both the project's `vendor_env` masks every value as `***` and the saved registry keeps the real values (S192, adj 701); an omitted field keeps its value, `""` or 0 clears one, `[]` clears `ui_pass_skills`, `spec_check_rows` or `ui_pass_rows`; `null` removes one role or one vendor key, and the other roles and keys stay; `allow_add` appends the patterns not yet in the role's list (from the built-in default when the role has no entry) and `implementer_preset` sets the implementer's list first, so `allow_add` in the same call follows it; `bad_params` for an unknown field, no field, an invalid value, an unknown preset, or `permissions` naming a role that `allow_add` or `implementer_preset` names (a refusal about a role starts with `permissions.ROLE: `, and an unknown role lists the valid roles; S192); `not_found`; `project_busy` while a run is unfinished and the call sets a field other than `cap`, `bell`, `budget_minutes`, `budget_tokens`, `worktree_pattern` or `branch_pattern` (S265, S224, *proposed*; the message names the refused fields as command line flags, for example `--push`); a call that sets `cap` also starts the queued runs that now fit, as `settings.set` does |
  | `project.setup` (*proposed*, S249) | `{"project","step","preview"?}` | `{"command","done","adj"?}`; steps `slicer-init`, `relay-roles-init`, `adj-init`, `adj-off`; previews run nothing; adj steps return the current registry flag and refuse writes while runs are unfinished (`project_busy`); tool errors retain their code and message |
  | `settings.get` (*proposed*, S174) | none | `{"global_cap","daemon_idle_minutes","local_slot_cap","effective_global_cap","effective_daemon_idle_minutes","effective_local_slot_cap","owner"?,"file_answers"}`; the first three are the stored values (0 is unset; `local_slot_cap` is decided, adj 1342, and built in S2138); from S314 (*proposed*) `owner` is the stored name (absent when unset) and `file_answers` is true unless the registry turns it off |
  | `settings.set` (*proposed*, S174) | `{"global_cap"?,"daemon_idle_minutes"?,"local_slot_cap"?,"owner"?,"file_answers"?}`, at least one | the same shape as `settings.get`; 0 clears one, `""` clears `owner` and `true` clears `file_answers` (on is the default and is not written); `bad_params` for no field, a negative number or an owner that is not one line; not refused while runs are unfinished; a raised `global_cap` starts the queued runs that now fit |
  | `auto.set` (*proposed*, S1594) | `{"project","on"}` | `{"name","on"}`; stores the project's `auto` switch; `bad_params` for no project, `not_found` for an unknown one; not refused while runs are unfinished |
  | `auto.status` (*proposed*, S1594) | none | `{"every_minutes","projects":[{"name","on","last_pass"?,"pass_started"?,"tracking"?,"push"?,"error"?,"free"?}],"error"?}`; every registry project in its order; `free` (S1984; adj 1250) is `{"cloud","local","slices"?}` when the last pass's refill left a slot free and returned no error, and `slices` lists each slice that did not start with its reason, in walk order; `last_pass` is RFC 3339 UTC; `pass_started` (S1929; adj 1271) is the start of a running pass, RFC 3339 UTC, while the project has no result from it yet; `tracking` and `push` are the wake report's states and the outer `error` is the last handoff save's |

  Error codes the daemon adds: `unknown_method`, `bad_params`, `not_found`,
  `duplicate_name`, `invalid_path`, `registry`, *proposed* `project_busy`, *proposed*
  `refused` (an owner action the engine refused) and *proposed* `no_spec_check_row`
  (S258: a spec check with no row to run on; the message gives the fix command).
  Registry writes happen in the daemon, one at a time. The TUI reads through
  the daemon with `snapshot` from S13. Before the daemon it called the
  adapters directly (`dash.pre-daemon`).

  **Snapshot cache (S15, `dash.cache`, `dash.refresh`, `boundary.git-head`).**
  The daemon holds one in-memory value per project and part, shared by all
  clients, and reads each part on its schedule: items, deps, runs and open records
  every 5 s for a visible project and every 30 s for the others; goals and
  decided records every 5 min, on a git HEAD change, when a project is opened
  and on `refresh`. A git HEAD change is `git -C PATH rev-parse HEAD` and
  nothing else, read on the same 5 s / 30 s tick as items, deps, runs and open
  records. The runs part is read every 2 s instead while the project is
  visible and its last good read holds a run that is not stale (*proposed*,
  S109; 2 s since S336, adj 301); when that read shows no such run it returns to 5 s, and a project that
  is not visible stays at 30 s. The interval belongs to each project, so the
  Running entry, which makes every project visible, reads the runs of each
  project with a live run every 2 s and no other part faster (*proposed*,
  S110); the 4-process limit holds however many projects that is. Only the runs part speeds up; a change in it
  reaches the clients through the usual notice. Each read is one CLI call,
  except the items, goals and runs parts (*proposed*, S335, adj 299, 305, 306).
  Those reads that come due within 10 ms of each other, across projects, are
  one `slicer snapshot --parts ... --root ...` process (slicer snapshot schema 2,
  whose three parts equal `list --json --lean`, `goals --json` and `relay-run
  list --json --active`). Each part keeps its own interval and its own read
  time. The cache sends the revision it holds of each part, and a part whose
  revision is unchanged is not decoded: its read time moves, its value stays and
  no notice goes out (after a failed read, the recovery is still a change). The
  source implements this with the optional `source.Batcher` interface, which the
  cache finds by type assertion; a fetcher without it is read part by part, as are
  deps, open and decided records and git HEAD. A batched call that fails as a
  whole is read part by part for that tick; a project that the reply marks with
  an `error` fails only that project's parts, and the others keep their values
  (adj 300). A read that is already running is
  shared, and at most 4 CLI processes run at once across all projects, a batched
  call counting as one. A
  read that comes due, or that a HEAD change asks for, while another runs for
  its part starts when that one ends, so a part never has two reads at once. A
  failed read keeps the last good value, with its error and the time it was
  read; a `corrupt`, `locked` or timeout failure is tried once more at once.
  The cache keeps no files and watches none. *Proposed* (S336, `poll.idle-backoff`, adj 301): while no TUI is attached (no connection has called `subscribe`), the cache reads nothing on a timer, the git HEAD read included; a read that a client asks for (a snapshot, `refresh`, the refresh after a write) still runs once, and (S1237, adj 1017 `poll.one-shot-freshness`) a read of a part whose last read started at least its interval ago (5 s or 30 s for items, deps, runs, open records and HEAD; 5 minutes for goals and decided records) reads it again before it answers, so a one-shot client such as `ork status` sees data at most an interval old. When a TUI attaches, each part of the projects it shows that is due is read at once (after an idle longer than a part's interval, that is every part; a part read within its interval waits for it), goals and decided records are read for a project newly shown, and the other projects are read an interval later. Merge detection (`checkMerged`) rides on the HEAD read, so with no TUI attached it waits (owner decision 2026-11-11): merged-run state, the removal of merged spec directories and run pruning happen when a TUI attaches and the HEAD read runs.

  **Notices (S15).** A connection that called `subscribe` gets one line per
  change, without an id: `{"method":"snapshot.changed","params":{"project",
  "parts":["items"],"at"}}`. It is sent when a part's value or error state
  changes, and never when a read gives the same data again. Read notices with
  the client's `Next`, on a connection of their own: a request on the same
  connection is answered in line with the notices. A project removed from the
  registry stops being read. The TUI keeps its notice connection in
  `daemon.Feed`: a change of the project in view dials a new connection that
  subscribes to that project, because a connection that waits in `Next`
  cannot take a request (S13).

  *Proposed (S403, `cli.wait-signal`, adj 451):* a write of a run record also
  sends a notice, `{"project","parts":["runs"],"runs":["r1"],"at"}`, when the
  record's state, its pending kind or key, or the number of its role rounds that
  have an end differs from before the write. A write of tokens, `updated_at` or
  any other field alone sends none. `runs` is optional and an older client
  ignores it. `ork wait` reads again at once on a notice that names a run it
  follows, or that names no run, and not on a notice that names only other runs.

  `ork wait --wake` prints a short status of one project and, when the project
  settings say so, files every open later finding (`file_later`, S809, adj 808,
  decided), then commits tracking files, then re-files a clash with origin when
  `wake_refile` is on (S1821, adj 1220; off, it only reports the clash), then
  pushes, before the wait and again after it. A blank line separates each tick
  from the wait's own lines in text output (S822, adj 865). A wake push gets
  the same CI watch as a landing push, when the push moved origin's branch and
  the pushed commits change a file outside `.slicer/`: the daemon watches the
  commit's CI runs for up to 30 minutes in the background and files each failed
  run as an item (S1900).

  `ork refile P` (the `project.refile` daemon method, under the spec lock, as
  `tracking.commit` takes it) is the refile of S1821 (adj 1158). It is
  `engine.Refile` (`internal/engine/refile.go`, `Refile`) with the slicer and adj CLIs behind
  the `RefileTools` seam (`CLIRefileTools`). The reads of the three tracking
  states go through `git archive` into temp dirs, so nothing is read from the
  working tree. A refusal comes back as `RefileResult.Refused` and changes
  nothing. A wake's refile step has the states `off`, `clash`, `refiled`,
  `refused` and `error`.

- **Restart.** On start, the daemon reconciles every non-final run record
  against live process groups and the slicer ledger. A role whose process is
  gone and that left no report is marked `lost`, and its slice waits for the
  owner. Runs with an unregistered project or a reconciliation error are
  skipped and logged to stderr (daemon.log); other runs remain available.
  Run-list errors are also logged, and readable runs remain available during
  recovery and status requests.

## Wave lifecycle

1. **Suggest.** For one project, ork shows `slicer plan-parallel` as
   parallel sets (`wave.selection`). `ork wave start PROJECT --next` selects
   the release target of the first unfinished item in slicer's list order,
   then the lowest unfinished planned wave of that target. Slicer's list
   orders by readiness before target and wave, so ork takes the lowest
   wave number among the target's items, not the first list position. A
   target with no numbered wave uses its wave-less items; items without a
   target form a group of their own. `--release-target T` and
   `--wave N` override that choice and require `--next` (adj 691-693).
   ork applies the engine rule first, keeps only the first parallel set
   containing candidates, and limits it to the smaller of the global cap
   (default 2) and a set project cap. It prints the suggestion and each
   deferred item with its plan reason, `in flight` for an item already
   started, `later parallel set`, or `cap N`.
   With none placed it starts nothing and exits 1. List failures prevent
   `--next`; ordinary suggestions keep slicer's plan if annotations cannot
   be read. Metadata is read on each use, never stored by ork.
   A launched wave gets ork's fresh `wave-` id; the planned wave stays
   slicer's owner label. The owner
   adds or removes items, and ork warns when two items' `Files` overlap.
   *Proposed (S215):* a wave may be named. The owner saves a set of items of
   one project under a name (`ork wave define`, `wave.define`; kept in
   `waves.json`, see docs/state.md) and starts it by name later (`ork wave
   start NAME`). A saved wave holds only the name and the item ids; status is
   read from slicer on each use, and a start leaves out the members that are
   done, retired or gone from slicer (`SavedWaveView.Startable`). Starting it is
   the ordinary start of the remaining items, with the name stamped on each run
   record (`wave_name`); each start still gets a fresh wave id, which `ork stop`
   takes. The name is a label, and a saved wave is not a claim on its items.
2. **Lineup.** For each item, ork runs `slicer relay-roles recommend ID
   --well-specified ... --split ...`; ork passes well specified = yes and
   split = no unless the owner overrides them with `--well-specified` or
   `--split` (*proposed*, adj 189, `launch.well-specified-default`; the
   spec check holds an item that is not Ready). `--split y` makes the run a
   split run (*proposed*, S61; see the implement state): ork then asks the
   matrix twice, with split no for the lead, the reviewer, the gate and the
   architect, and with split yes for the part rows. The plan shows the lead
   (the implementer's chain, the matrix's split no row) and the part chain, and the
   owner confirms it as any plan; a split run is never chosen by ork alone. The primary row per role becomes the
   lineup, and the alternatives, in order, become that role's fallback
   chain (`lineup.source`). The owner can edit both.
   An edit at launch applies to that run only (`lineup.override-scope`). An
   implementer chain of only local rows is kept as given, and the plan note
   then says `implementer chain has only local rows; a local failure has no
   cloud row to fall back to`: the caller passes the cloud row after a local
   one with a repeated `--implementer` (S1238, adj 963,
   `roles.local-cloud-fallback`; (`internal/daemon/runs.go`, `planRun`)).
   It may set any vendor, model and effort per role; ork refuses a vendor
   it has no adapter for (`lineup.launch-edit`). The edits travel as the
   full lineup per role plus budgets, and the plan echoes them
   (`run.launch-wire`). The Waves editor and Roadmap launch confirmation
   share the same run-only editor (`e`). Neither writes the matrix or registry.
   The daemon accepts implementer, reviewer and architect chains on
   `run.plan`, `run.start` and `wave.start`, and a part chain on a split run. An empty architect chain drops
   the architect; an omitted override keeps the recommendation. Adding an
   architect resolves its read-only permissions. A matched architect row
   with no ork adapter refuses planning, even with an override. Each entry
   needs a model, effort and a runnable vendor (`claude`, `codex` or `grok`). The gate chain is the matrix Gate rows that have an adapter, the reviewer's chain when none do, and the reviewer override when the launch sets one; a gate
   override is refused. Without an override, the plan keeps every row with
   an adapter in matrix order: matrix agent `Claude Code` maps to `claude`,
   `Codex` maps to `codex` and `Grok` maps to `grok`, matched without regard to
   case (`engine.adapter-key`, decision 155; the `Grok` key is S72, *proposed*).
   A Grok row is an alternate: nothing makes it a first choice, so it comes
   first only where the matrix recommends it. The grok accounts end on
   2026-12-09, so in this project's matrix every `Grok` row now follows a
   Claude row and its note says it is retired; the `grok-local` row stays
   (adj 380, adj 381; S374). Those `Grok` rows are pinned to `grok-4.7`, so a
   plan does not run `grok models` for them (adj 1028).
   *Proposed (S305; adj 373):* a `grok` or `grok-local` row of any role is kept,
   the implementer included, and a launch override may name either as the
   implementer. S268's skip (`skipped: ... grok has no write mode`, and the
   `bad_params` refusal of an override) is gone; the matrix view shows such a
   row as `used as grok` or `used as grok-local`.
   *Proposed (S244; owner 2026-11-02):* a matrix model `FAMILY@latest` asks for
   the newest model of a family. FAMILY is a model name with one `*` for the
   version (digits and dots), for example `gpt-*-sol@latest` or
   `grok-*@latest`. When it builds the plan, the daemon resolves the text to the
   matching name with the highest version, compared number by number (`4.10` is
   newer than `4.9`). Names that do not match the whole family
   (`grok-4.7-build-fast` against `grok-*`) are ignored. The names come from the
   vendor's list: `codex debug models --bundled` for codex (the `slug` of each
   model) and `grok models` for grok (the first word after each bullet). The
   daemon keeps each list it read until it restarts (a read that failed is not
   kept, so the next plan tries again). For claude, the
   aliases `opus@latest`, `sonnet@latest` and `haiku@latest` resolve to the
   alias with no list call, because the claude CLI resolves the alias. A model
   without `@latest` is a pinned name and is passed unchanged. The lineup entry
   holds both texts: `model` is the resolved name, which the engine, the
   adapters, the run record and the slicer ledger get, and `requested` is the
   text the row gave (left out for a pinned model). The bare model `latest` is
   refused: `model "latest" names no family; write FAMILY@latest, for example
   grok-*@latest`. A list that cannot be read refuses the plan with the
   command, its exit and the family; a list that has no match refuses it with the
   family. A launch override is resolved the
   same way, after it replaces the role's rows, so overriding the role gets the
   owner past a refused family. A resumed or retried round uses the recorded
   `model`, so a run never changes model halfway. A local row (agent
   `claude-local`, `codex-local` or `grok-local`, or a vendor column of `Local`)
   is never resolved: its model is passed as written, `@latest` on it is
   refused because local models are pinned, and no list command runs for it.
   The same resolution gives the spec check chain its model. The test fixtures
   are `testdata/vendors/codex/models-bundled.json` (the output of `codex debug
   models --bundled`, without the `model_messages` and `base_instructions` prompt
   fields of each model, which the owner removed) and
   `testdata/vendors/grok/models.txt`. *Proposed (S245):* a lineup entry with
   `requested` set prints `latest (resolves to MODEL)` in place of the model
   (`runrec.ModelLabel`) in the plan text, the launch pane and the lineup
   editor; the narrow Waves lineup column prints `MODEL (latest)` (adj 273); a
   pinned model prints its name. The editor's model field starts from the
   requested text, so an edit asks for the latest again.
   Grok runs read-only roles in plan mode and write roles in `dontAsk` mode with
   allow rules; see the Grok column below.
3. **Plan.** For each item, ork shows the worktree path, the branch, the
   check command, the budgets, and whether it runs an architect, a split or
   slivers. Then it shows the wave's place in the global queue.
4. **Check.** ork first reads `slicer deps ID --json --lean` for each
   selected item. Any `blocked_by` entry, except the open slivers of a parent
   that runs as their chain (*proposed*, S1475), refuses the whole call
   before a spec-check role runs, naming the item and its blockers. Each
   blocker shows its id and quoted title from `slicer show ID --json --lean`,
   read once per distinct blocker per call. Failed title reads fall back to
   the id alone. The refusal ends with a next step: land the blockers first,
   or untick the blocked items when a blocker is selected in this wave. A
   blocker selected in the same wave is still not done and is marked `in this
   wave`. A failed dependency read also refuses the call. The daemon repeats
   this read at `wave.start`, before admitting any member or writing a run
   record. This dependency check applies to wave start and the spec check;
   `run.start` does not repeat the dependency read.
   At launch (`l` in Waves or Roadmap, `ork wave start`, or `ork run`), before
   the owner approves, ork runs one spec check over the selected items (adj 164,
   `roles.spec-check`; *proposed* until the Wave lifecycle is reviewed). It
   comes after the lineup and the plan because the owner ticks and plans items
   first. The check is one read-only pass of the spec-check role over the
   whole batch: for each slice it answers ready, or asks the
   owner structured questions (S111 shape, with an optional decision key).
   *Proposed* (S292, S341): its read-only fingerprint uses
   `git -C PROJECT status --porcelain -- .`. It covers paths under the project
   root, but leaves out the project's own `.slicer/` (adj 476,
   `specs.readonly-tracking-change` = ignore, which narrows adj 28
   `role.readonly-fingerprint`): another session may file or edit a slice in
   the project while the role runs, and the check does not blame the role for
   that. A `.slicer/` elsewhere in the tree stays in the fingerprint. A sibling
   project in the same repository can change its tracking files without
   failing this check. The spec check takes no lock. A status change under any
   other path inside the project during the role still fails the read-only
   check at once, and the error names the paths whose status line changed
   (at most five, then `and N more`), for example
   `spec-check changed the tree, and it is a read-only role: changed src/a.py`.
   The spec draft and the carve name the changed paths the same way. The carve
   keeps `.slicer/` in its fingerprint, and so does a draft while HEAD is
   unmoved. The spec check's whole-repository HEAD check and retry rules stay in
   place. A spec draft ignores a move of HEAD whose commits touch only the
   project's tracking files when the drafted spec is unchanged; the status after
   that move then becomes its baseline, so the tracking lines the move left are
   not counted as a change. Any other move redrafts once on the new main, and a
   second move fails the draft (S1474, adj 1253). A dirty tree that does not
   change passes. *Proposed (S933):* the project's adj store folder (from
   `.adjudicate.json`) is left out of the fingerprint too, and a HEAD move whose
   new commits touch only the project's `.slicer/` and adj store files does not
   count as main moving, unless a checked item's spec changed with it.
   A ready slice's Failing tests name their assertions and its Check gives a
   sandbox-runnable command and expected result, or a `[HUMAN CHECK]` saying what
   the owner looks at and should see; criteria gaps that reading the slice, Files
   and `AGENTS.md` cannot settle get one question per slice, proposing concrete
   wording to tighten them, a human check, or acceptance as written, without a
   decision key. The owner answers them in one sitting. ork appends an
   `Owner decisions (date):`
   paragraph to the slice's Implement section with `slicer edit --append`. The
   header is the first line and each answer is its own line,
   `TITLE -> ANSWER [KEY].` (`spec.owner-decisions-format`, adj 569, S573). Ork
   also
   files a question that has a decision key in adj the way a run's answer is
   filed (`owner.questions`, S28). *Proposed (S314; owner decisions
   owner.setting-command, owner.setting-store, adj 228 to 230):* the daemon
   files as the owner it resolves in one place, `engine.ResolveOwner`: the
   caller's `ADJ_DECIDED_BY` when set, else the registry's `owner` (set with
   `ork settings set --owner NAME`). Filing is on whenever the project has adj
   and an owner resolves; `ork settings set --file-answers off` stops it. Only
   an answer that is one of the question's options (`Label: summary`) is filed;
   free text is recorded in the slice and not filed. With no owner, nothing is
   filed and one notice for the item names the keys and says `no owner set; run
   ork settings set --owner NAME`. A filed answer says `filed in adj: KEY (adj
   N)` and its `--why` names the date and the slice. The paragraph is also stored in the item's
   run record and added to every role's brief, because the run's worktree does
   not have the main checkout's edit. Before each role's brief, ork copies a
   Files section that main changed into the worktree's slice, unless the branch
   changed Files too. Roles that run at the same time share one copy, made before they start (adj 1216; `internal/engine/filesresync.go`,
   `resyncFiles`). *Proposed (S566; owner answer
   `brief.decision-key-check`):* for `[key]` markers in that Owner
   decisions paragraph, ork runs `adj check KEY` before building the brief,
   only when the project has adj turned on. Missing keys add `adj check KEY:
   not found` to its Owner decisions section; found keys add no line. A check
   that fails to run adds `adj check KEY: could not be read` and the round
   goes on. Markers with an adj id (`[key, adj N]`) are not checked.

   Decided (adj 1207, `brief.owner-answer-supersedes`): when a later line of
   the owner decisions gives a different answer for a key that an earlier line
   answers, the earlier line keeps its text and gets the mark `(superseded by
   the owner answer below: ANSWER)`, and the last line for the key gets
   `(current)`. The owner's answers to questions and findings during a run
   count the same way, in answer-time order after the owner decisions lines,
   and answers ork gave itself do not count. A cited adj record for that key
   gets the same mark, with the new answer, unless the later line cites the
   record's id, repeats the record's decision, or cites an adj record that adj
   has superseded (the record that replaced it is then the current answer and
   gets no mark). An answer with no adj id whose text differs from the record's
   decision and that predates a record decided on a later day for its key is
   not current (adj 1656): the record is not marked, and, when the current
   answer is an owner decisions text line, that line gets
   `(superseded by adj N, decided DATE)`; a current run answer gets no such
   annotation and earlier lines keep their mark without `(current)`
   (`internal/engine/brief.go`, `markSupersededOwnerAnswers`;
   `internal/engine/citeddecisions.go`, `citedDecisions`).

   *Proposed (S368):* the implementer's
   brief also has an "Apply the owner's spec answers first" section after
   it: as its first step the implementer edits the slice's own text (a Check
   line, a test name) to match any decision that changes it, with `slicer edit`,
   and lists the edits under `Spec edits:`. The reviewer's brief has a "Confirm
   the owner's spec answers were applied" section. Only ready items, or items whose
   questions are all answered, can be approved: the daemon refuses an item
   whose check, against its current spec, left questions open
   on both `wave.start` and `run.start`
   (`spec_questions`). A failed spec check blocks launch; there is no skip
   flag. The daemon keeps each verdict in memory, as an
   ephemeral job cache with a fingerprint of the slice's spec (a restart asks
   again for role verdicts; see boundaries.md), so a changed spec is checked
   again and an unchanged one is not. The clients send every ticked item each time; the
   daemon runs the role only for the stale ones. Owner answers are saved beside
   each item's check, tied to the updated spec fingerprint. They survive a
   daemon restart and are removed when the run record takes them at run start,
   or when the spec changes (owner decisions, S143, 2026-10-27).
   *Proposed (S179; `scope.spec-drafting`, `roles.spec-draft-row`,
   `roles.spec-draft-empty`, `cli.spec-draft`, owner decisions 2026-11-16):* the
   spec draft is a second read-only job of the same shape, for one slice. It is
   not a run: no run record, no worktree. The `spec-draft` role has its own
   prompt (`internal/roles/prompts/spec-draft.md`) and runs on the rows a
   `Spec draft row (rNN)` rule names, else on the spec check rows (S2229,
   adj 1484, adj 1493), in the project checkout, under the same read-only
   fingerprint (`git status --porcelain` and `HEAD` before and after; a change
   in the checkout fails the draft and keeps no proposal; a move of `HEAD` is
   handled as the spec check section sets out, for a draft too (S1474, adj
   1253)). It reports one `## Section NAME`
   block for each of Why, Files, Failing tests, Implement and Check, each the
   section's whole new text or `unchanged`, then `## Owner needed`; a report
   with an unknown or missing block, or without the Owner needed ending, is a
   shape error, and the role's session is resumed once with the error. *Proposed (S2177):* the report also has an optional `## Estimate` block with a `Size:` line (S, M or L) and an `Effort:` line (1, 2 or 3), and once the block is there both lines are required (a missing line is a shape error); an apply sets the slice's size and effort from it where each is empty, in one `slicer set` (`slicer set ID --size S --effort N`), and with wake_commit on, a spec-ahead apply commits that set with the drafted files.
   *Proposed (S576):* a report that fails its shape is kept as
   `spec-draft-failed-N.md` in `spec-checks/<project-key>/<item-key>/draft/`,
   with N counting this draft's failed reports from 1. The error ends with
   `[report kept in PATH]`. A new draft removes old failed reports, and a
   draft that passes removes its own.
   *Proposed (S720; `draft.taken-key`, adj 748, adj 749):* ork runs
   `adj check KEY` on each Decision key the Owner needed text proposes. A key
   adj holds in any state (decided, open or closed) is replaced in the shown
   text by the first free `KEY-2` to `KEY-9`, and a line after it names the
   taken key, its state and `adj N`; with no free key in that range the key
   stays and the line says so. A key adj does not know stays as written, and a
   project without adj, or a lookup that fails (one line, `adj check KEY could
   not be read`), never fails the draft. The saved `spec-draft.md` keeps the
   role's own text. ork
   checks that every path a proposed Files section names is in the checkout
   (a `(new)` mark right after the path marks a file the slice creates, not
   one after a symbol or a note) and attaches each failure to the section as a
   problem.

   *Proposed (S1931):* when the slice has no Files text, a draft whose Files
   block is `unchanged`, names no path or has a Files problem is a shape
   error, so nothing of it is applied (`internal/engine/specdraft.go`,
   `emptyFilesProblem`).

   *Proposed (S805, adj 822, `roles.spec-view-brief`):* the spec draft brief
   keeps the Slice JSON and adds a `## Cited decisions` section with the status
   of every adj key the slice cites, without the decision or the rationale.
   `ork api spec ID` prints the sections and those key lines again, with no
   line cap and no daemon. The role does not run slicer show for the slice in
   the brief, or adj check or adj show for a listed key or record.
   The daemon method `spec.draft` returns, for each
   section, the current text, the proposal and the command an approval runs, and
   remembers the proposal in memory with the fingerprint of the spec it was made
   against. It writes nothing. `spec.draft-apply` names the sections the owner
   approved and runs `slicer edit ID --section NAME --text=TEXT --render`
   (replace) for each one, in order, after it checks that the spec still has
   that fingerprint (`refused` when it changed, when there is no draft, or when
   a section is unchanged, has a problem or is already applied). Drafts, spec
   checks and approvals run one at a time. The edit is left uncommitted. Slicer
   still owns the spec; ork only writes the sections the owner approved.

   *Proposed (S730; `draft.answer-fold`, adj 759):* `spec.draft` also takes
   `Answers`, each `KEY=value` for one question of the remembered draft's Owner
   needed text (`#N` for the Nth question when it has no key; the value is an
   option's number or label, or free text, resolved as a run's `--answer` is),
   and `By`, the caller's `ADJ_DECIDED_BY`. With answers it refuses (`refused`,
   before any adj call) when there is no remembered draft, or an answer has no
   `=`, an empty or out-of-range value, an unknown key or a repeated key; an
   unknown key also lists the accepted keys in the draft's question order
   (`internal/daemon/specdraft.go`, `matchDraftAnswers`). It
   files each picked option in adj as the spec check's answers are filed
   (`adj check`, `adj ask`, `adj decide`; a key adj already holds as decided is
   left unchanged; free text is not filed; none of it when the project has no
   adj or `file_answers` is off), then runs the role again with an `Owner
   answers` section in its brief. The section lists each question, the chosen
   `Label: summary` and `[KEY, adj N]`, and says the decisions are settled, so
   the new sections cite the record and name the option and leave no "see Owner
   needed" text. The result carries the notices (`filed in adj: KEY (adj N)`).
   The new draft replaces the old one and nothing is written to the spec until
   the owner approves a section. If the role fails on the redraft, the earlier
   draft and its questions stay in memory, and the same call can be repeated: a
   key already filed is then reported as already decided. *Proposed (S1588):* a
   changed Check that opens with a command, a Files item with no backticked path
   and a Failing tests section with no backticked test are draft problems, and
   each section view also carries `current_problems`, the same code checks on
   the current text, which never block (`internal/engine/specdraft.go`,
   `CheckDraftShape`).

   *Proposed (S2227; `draft.answer-apply`, adj 1485, adj 1490):* the spec-draft role writes each open question's part as if its recommended option were chosen, and puts `{adj #N}` at each place in the sections that depends on it, N being the question's position under Owner needed. `engine.CiteDraftMarks` replaces a mark with `adj N`, or with `owner answer` when adj holds no record, and renumbers the marks of the questions still open (`engine.DraftMarks` finds them). A section with a mark that is still open is a problem, so `spec.draft-apply` refuses it. When every answer of a call takes the recommended option, the spec still has the draft's fingerprint, and each keyed decision adj already holds is the answer (`adj show`), the call files the answers as before and runs no role: it cites the records in the remembered draft and drops the answered questions (`citeEntry`). Any other answer redrafts, and the brief holds every answer the draft has had (`draftBriefSections`). The remembered draft with an open question is saved as `draft.json` in the item's spec folder (`persistDraft`), so a restart keeps it, and `loadDraft` reads it when memory has none. This narrows adj 759 and adj 1233.

   S863 (adj 972, `wave.spec-ahead-trigger` = command; adj 857,
   `wave.spec-ahead-approval` = batch-review; adj 1021,
   `wave.spec-ahead-review-list` = slicer-note): `ork wave spec-ahead PROJECT
   [--buffer N] [--batch K]` is a one-shot CLI command, not a daemon job
   (`internal/cli/wave.go`, `waveSpecAhead`). It reads `slicer plan-parallel`
   and `slicer list` once; a slice placed in a wave counts as ready; an
   unplaced one, for example with no Files, does not (S1457). Below N it
   drafts, applies and spec-checks the next K open, unheld,
   unblocked slices that plan-parallel lists as unspecified, in list order,
   and, *proposed (S2171)*, `no_files` slices that have a slice file, with the same calls as `ork spec draft --apply --check`, and notes each
   applied slice as not reviewed (`slicer note`; the note shows in `slicer show
   ID` and in the `notes` field of `slicer list --json`, and `slicer find` does
   not search notes). A draft that applies no section gets no note. Nothing
   starts it but a caller. *Proposed:* the defaults 8 and 5, the ready rule and
   the note text.

5. **Approve.** The owner approves the wave. This is checkpoint 1.
6. **Run.** Items start as slots free up under the global cap (default 2, `engine.default-cap`, adj 172)
   and the per-project cap (`wave.limits`) for frontier-primary runs. The
   first implementer row in the admitted plan fixes the cap class for the
   run's lifetime (S301, owner answer 2026-11-09, PRIMARY). A local-primary
   run instead reserves one slot in the shared local pool of two unless `local_slot_cap` sets another size (S1405, adj 1008; S2138, adj 1342), taking
   no global or project slot (adj 192). This reservation covers cloud
   fallback, review and gate rounds, and the fix rounds that follow them. An
   approval wait or a pause gives the slot back, so a queued local run can
   start. A resume takes a slot again before its next role, and waits for one
   in order when the pool is full (adj 1341 supersedes adj 242; adj 177; S2139).
   Its local roles use that reservation one at a time (RESERVED-ONE); cloud roles
   still obey their cloud vendor caps. A third local run stays queued until
   a local slot is free. Frontier-primary runs retain their cap class even
   when they fall back to a local role; that role takes an ordinary shared
   local slot. A stop or committed result releases the reservation.
   Daemon shutdown joins roles before freeing reservations. Recovery takes no
   local slot: an interrupted run comes back paused, and a resume takes one
   again before its next role (adj 1341, S2139).
   Several waves,
   each in one project, may run at once (`wave.scope`). An item over a cap
   waits as a queued run and starts, oldest first, as a slot frees.
   *Proposed (S342; owner decision 2026-11-18, adj 477
   `wave.overlap-order` = hold):* members whose Files share a path start in
   the order the owner typed. At `wave.start`, for two or more distinct items,
   the daemon reads `slicer deps --overlap ID... --json --lean` after the
   dependency and engine-slice checks and before admitting any member. For each
   pair that shares a path, the member later in the typed order is held behind
   the earlier one: its run is admitted `queued` with the earlier item in its
   record's `after` list (docs/state.md), even when a slot is free, and a freed
   slot does not start it. `startQueuedLocked` starts it only when every item in
   `after` has a run that has landed (committed with `landed_at` set, or
   committed and marked cleaned by the cleanup key). A run that ended `stopped`
   or failed does not release it; it stays queued until the owner retries the
   earlier run or stops the held one. A member whose own start failed leaves no
   run, so nothing waits on it. A held member does not resume a stopped run of
   its item at start. `ork status` shows the run as `(wait: waits on s455
   (stopped))`, naming each unlanded item and the state of its newest run. The
   reply carries `held until s455 (snapshot.py) lands` as the member's
   message, and `ork wave start` prints `order: s456 after s455 (snapshot.py);
   s451 after s455 (snapshot.py)` before the confirm; with `--json` the order
   is the `after` field of each run. Members with no shared path start as
   before. ork does not read an adj answer for an order: the typed order and
   slicer's overlap decide (adj 139 `wave.start-input`).
   Only a busy frontier run holds a frontier slot, so it holds none while
   paused and other frontier runs may start (adj 122). A busy run in its land
   step holds none either (S731; adj 760 `land.slot-cap`), because landing is
   serialized per project and runs no role; a queued run starts at once when
   a run enters that step, and a run that leaves it for a fix round takes a
   slot again. The owner's answer or
   retry of a paused frontier run then needs a slot under the project cap and the global cap
   (S274, *proposed*; adj 177, decided: wait-first), except a retry of a run paused in its
   land step, which needs none and starts at once; a red re-check then takes a slot for the
   fix round without waiting. With room, any other answer or retry starts at once. With none,
   ork stores the request in
   the run's record (`resume`), replies at once that the resume waits for a
   slot, and leaves the run `paused`; status says `resume waits for a slot under
   project cap N; next: ork stop ID` (or `under global cap N`). An answer filed in adj is filed at
   once, not when the run starts; only the engine resume waits. Other owner
   actions on the run are refused as busy while the adj calls run, and a stop
   waits for them and then stops the run; the daemon never starts a second job
   beside the filing. The run is not
   waiting for the owner: snapshots carry `resume_waiting`, and the TUI lists it
   under Running, not Needs you or Questions (`docs/tui.md`). A freed slot starts the waiting resumes
   first, oldest request first, and then the queued runs. A second answer or
   retry, of either kind, is refused while one waits; `ork stop` ends the run
   and clears the request. A restart keeps it. Approve and stop still bypass
   frontier caps. A local resume takes a local slot again (adj 1341), and an
   approval takes none unless its finish step is an implementer round, which
   takes one like any local role (S2139).
   Beside the run caps there is a vendor cap (S169, *proposed*, owner decision
   2026-10-29): one `codex` role at a time over all runs of the daemon, and
   `claude` unlimited. It is built in; the registry has no field for it. It
   is enforced per role round, not per run (see Vendors, below). A run that
   waits for the Codex slot keeps its global-cap slot, because the wait lasts
   at most one role round. Cloud spec-check rounds take no vendor slot;
   local spec checks use the same shared local pool as local reservations.
7. **Result.** Each item that reaches a passed gate waits for the owner's
   approval. This is checkpoint 2. Once approved, ork runs the finish step, then
   commits (adj #81), then lands the slice (`landing.in-ork`, adj #162; the
   **land** state below). The approval is also the confirm of the cleanup
   (`git.cleanup-key`, adj #152), and the approval card says so. An item that
   stops waits in "needs you", and the rest continue (`wave.failure`).

## Slice state machine

```
setup -> implement -> checks --red--> implement (fix)
                        | green
                        v
                     review --findings--> implement (fix round) -> checks
                     (reviewer; beside it the UI pass on a UI slice)
                        | clean, or green checks after reviewer fixes
                        v
         [architect -> implement (fix round) -> checks]  (lineup only; once)
                        | green, or no architect entry
                        v
                      gate --FAIL--> implement (fix round)      [3rd FAIL -> stopped]
                        | PASS
                        v
                awaiting-approval --approve--> finish -> commit -> land -> committed
                        | fix (owner's note)      | reject        | red re-check: one fix round,
                        v                         v               v then back to implement
                implement (fix round) -> checks -> gate      stopped  (a second red: stopped)
                        (back to awaiting-approval on PASS)
                                                  land --merge conflict--> paused (owner resolves, ork retry)
```

Any state can go to `stopped` on a stop rule (below), or to `paused` on a
budget limit or an owner question. The owner can resume or stop a paused
slice.

- **setup:**
  - Only when the worktree path is absent, commit uncommitted edits to this item's
    `.slicer/slices/ID.json`, `.slicer/render/slices/ID.md` and
    `.slicer/index.json` on main by literal path, with the message
    `Tracking edits on main before starting ID` (S330, `launch.tracking-commit`,
    owner scope: item-only). When committing the index, also call
    `slicer list --json --lean` through the slicer client and include each
    listed item's untracked slice JSON and render when `has_slice` is true
    (S347, adj 321). This keeps the committed index from listing slice files
    left uncommitted on main. When committing the index, also include the
    slice-file move and the render of each item that moved between
    `.slicer/slices/` and `.slicer/slices/retired/` or `.slicer/slices/done/`
    (both slice files dirty; an edit in place of a done file is not a move):
    the deleted `.slicer/slices/ID.json`, the new file in `retired/` or
    `done/`, and `.slicer/render/slices/ID.md`, so a retired item has no
    active copy in the new worktree (S543, `run.start-commit-tracking-moves`).
    Edits to other items' already tracked files, unlisted files, configuration
    and relay roles stay uncommitted, including staged edits. Clean main needs
    no commit. A status, prefix, list, untracked file read, add or commit error
    pauses setup with one line before creating the worktree. An existing worktree directory skips this commit, including on
    a retry after setup already created it.
  - Beside this commit, and not part of setup: *proposed (S405; adj 453, adj
    461, adj 462)* `ork tracking commit P` (the `tracking.commit` daemon method, under
    the spec lock) commits every uncommitted tracking file of the project on
    the base branch in one commit: slicer's `.slicer/` files without
    `config.json` and `relay-roles.json`, and the files in the adj store folder
    that `.adjudicate.json` names. It calls the same literal-path commit as the
    launch and landing commits (`commitLiteralPaths`), with a plain `git -C P`
    runner because no run exists. It runs `slicer render` on the main checkout
    first, so the render it commits is current (slicer renders lazily); a
    render error stops it with nothing committed (S776). The checkout must be on the base branch
    (`--base`, default `main`). Any other staged path, or no tracking file to
    commit, refuses and commits nothing. `--leave PATH` keeps a tracking path
    out. The subject is `Tracking edits on BASE: S387-S389; adj 402-405,
    410-446`, built from `.slicer/slices/ID.json` and `STORE/NNNN-*.md`, with
    each run of two or more consecutive numbers (one prefix, no leading zero)
    written as a range (adj 462, *proposed*), and plain `Tracking edits on BASE`
    when the paths hold neither. *Proposed (S932):* it waits at most 10 seconds for the spec lock; when a spec check, spec answer or spec draft still holds it, it refuses with code `refused` and commits nothing.
  - `git -C P worktree add <worktree_pattern> -b <branch_pattern>`
    (`git.worktrees`). In a worktree this setup created, ork then runs `slicer render` in the project's folder, so the renders match the committed index (`launch.tracking-renders`, adj 1306; `internal/engine/states.go`, `setup`). A render error pauses setup before the ledger run. The launch commit leaves `.slicer/log.jsonl` out (`launch.tracking-log`, adj 1307);
  - `.worktrees/` is added to `info/exclude` if it is missing;
  - `slicer relay-run begin ID --worktree W` (`ledger.write`);
  - *proposed (S295):* once the worktree and the ledger run exist, ork verifies
    the check command (and the round check command) in the directory the round
    check will use (the project's folder of the worktree, S293), before any
    role starts. The verification is static and runs nothing but `sh -n`: the
    first word of each simple command resolves, and each later word that is a
    plain path (see `projects set`) exists in that directory. A command that
    cannot run pauses the run with `check command cannot run in DIR: PROBLEM
    (command: CMD); to fix the check: ork stop ID, ork projects set PROJECT
    --check CMD, then ork retry ID` (`--round-check` in place of `--check` when
    the round command is the one that fails; error pause, `pending.state`
    `implement`, so a retry does not begin the ledger run again). DIR is named
    once: the problem calls it "the check directory". The wait line's `next:`
    is `ork stop ID`, not `ork retry ID`, because a plain retry verifies the
    same command again. A plain `ork retry ID`
    verifies again with the engine's own command, which helps only when the fix
    is a file added in the worktree; `ork projects set` is refused while the run
    is paused, so the owner stops the run first and `ork retry ID` resumes the
    stopped run (S296) with the fixed command. A wave's other runs go on. The
    full check is not run at setup (owner decision 2026-11-05). A project whose
    check was stored with `projects set --no-verify` (`no_verify_check`) is not
    verified at setup or in the implement step;
  - the implementer runs `slicer start` (the contract says the implementer
    starts the item).
- **implement:** one implementer, or a lead and parts in a split
  (`slice.options`). A sliver chain (*proposed*, S62; slice.sliver-worktree,
  slice.sliver-chain-record, slice.sliver-chain-approval) runs the parent's
  slivers one after another in the parent's worktree and branch. `ork run
  PARENT --slivers` plans that chain as one plan. Each sliver is its own run
  record, linked by a chain id, and the chain holds one slot under the project
  and global caps until its last sliver ends. A stop releases that slot, and a
  retry takes a slot again. A lone `ork run SLIVER` is the
  same record with no chain id and counts as one slot; it uses the parent's
  worktree and branch and queues behind a run that already owns that worktree, and *proposed (S1475)* the open slivers of a parent do not block the start of their own chain, but still block a whole run of the parent.
  There is no owner stop between the slivers. By default (S1590; adj 1064,
  1065, 1066) a sliver that is not the last runs implement, the round check and
  its Check rows, with no reviewer, UI pass or architect, and ork passes its
  gate in code. The last sliver's reviewer and gate judge the combined diff,
  its UI pass reads every sliver's Files section, and a gate FAIL there runs a
  fix round on the whole branch, then review and gate again
  (`internal/engine/states.go`, `checks`). `--review-each-sliver` keeps a
  review and a gate on each sliver. The default differs from slicer's relay
  contract, which gives each sliver its own review and gate (`slicer ai relay`,
  Slivers; adj 1067). A sliver that is not the last is accepted at its gate, runs its finish
  step and its commit, ends its ledger run, and does not land; the next sliver
  then starts on that commit. The owner approves once after the last sliver,
  and ork lands the parent's branch once, as the last sliver's landing. A lone
  sliver lands its own item. A sliver that stops stops the chain and keeps the
  branch and the worktree for a retry from that sliver; the later slivers stay
  queued, also after a restart, until the stopped sliver is dismissed. A
  restart between two slivers keeps the chain's slot too: the committed sliver
  is loaded again and the next one is not left to compete for a slot. The plan
  lists each sliver's own rows. The Overview and Running rows name
  the parent and the position (`2 of 4`), and the run tree nests the slivers
  under the parent.
  - **Carving for a local implementer** (*proposed*, S359; adj 337 roles.local-sliver-carver,
    adj 338 roles.local-sliver-when; owner decisions 2026-11-16
    roles.local-sliver-carver-role, roles.local-sliver-ineligible,
    roles.local-sliver-carve-timing adj 396). A local
    implementer (the admitted implementer row's vendor is `claude-local`,
    `codex-local` or `grok-local`) cannot finish a slice above size S, so the
    spec check that runs before the start slivers it first, with no owner
    confirmation of the filing. *Proposed (S1933, adj 1434):* a plan drops
    the matrix's local implementer rows for a slice that does not fit a
    local run (size S with at least one Files path), names why in its note
    and goes to the next cloud row. An owner's `--implementer` override is
    kept, so carving applies to an
    owner-chosen local implementer (`internal/daemon/localfit.go`,
    `localFitProblems`). The exception is a counted local size trial
    (S2211; adj 1458, adj 1459): while a project's `local_trial` setting
    has runs left, a well-specified slice of the trial size with effort 1
    or 2 and a Files path takes the matrix's whole-slice local implementer
    rows first, is not carved, and is marked as a trial run; once the
    count is spent, this fit and carving rule stands again. The owner approves once, on the chain plan that
    lists the filed slivers (adj 388):
    - A slice of size M or L, with no slivers, is carved. Before the spec check
      the plan shows `carve` and says so in its note, and files nothing: a plan
      is a checkpoint. The spec check then carves once the item is Ready: an
      item with open questions is not carved, because its spec may change when
      the owner answers, so the answers that make it Ready carve it
      (`spec.answer` takes the lineup for that). The carve runs on the rows a
      `Spec draft row (rNN)` rule names, else on the spec check rows (S2229,
      adj 1484, adj 1493), once, read-only,
      under the spec check's lock and fingerprint, with ork's own carve prompt
      (`internal/roles/prompts/carve.md`) in place of the spec check's. *Proposed (S2187):* the carve also gets the findings the check raised on the spec, under a `## Spec check findings` heading, and its prompt says a finding that corrects the spec wins over the spec text. The findings are saved with the owner answers until the run starts or the spec changes, so a carve that failed and runs again still has them. The role
      writes a `## Slivers` report: one `### N. Title` block for each sliver, in
      run order, with its `Effort:` (1 or 2; none means 1), `Files:` (one or two),
      `Failing tests:` and `Check:`.
      ork refuses a report that breaks that shape, or that says under `## Owner
      needed` that it cannot carve, and files nothing. Otherwise ork files each
      sliver with `slicer add --parent PARENT --size S --effort 1` and gives it
      its sections with `slicer promote`, all in one publish commit. The check reports the filed ids
      (`carved`). The carve role changes nothing in the checkout; ork's filing is
      slicer's own write. The carve is not a run record. ork saves the role's
      report in the slice's spec directory (`carve.md`) before it files. Each
      carved sliver states its effort, and ork files the slivers only when
      every one is effort 1 (rule u6; adj 1087 launch.carve-vendors). When any
      sliver is effort 2, nothing is filed and the spec check holds the slice
      with a finding that names the sliver and tells the owner to pick a cloud
      implementer; the same spec is not carved again, and an edited spec is
      (S1544; adj 1084 above-s, adj 1087 local-only, both decided).
    - The command line then plans again, shows the plan that lists the slivers
      (`slivers: N`, one `sliver I of N` block each, as for `--slivers`) and
      takes it as the plan the start compares: the owner's one approval is of
      that chain. The TUI does the same (owner decision adj 401, ui.local-sliver-carve):
      its spec check and answer calls send the lineup, it plans again after a
      carve, and the launch confirmation names the slivers (one wrapped `slivers:`
      line) while the Waves table shows `slivers: N` for the item. A start never carves: a start of a plan that still says `carve`
      is refused, naming the spec check, because the owner has not seen the
      chain.
    - A slice that already has slivers is not carved again: the plan is the chain
      of those slivers, as `--slivers` plans it. The exception is a
      filing that failed: a publish is one commit, so a failed filing files
      none of its slivers, and the next spec check carves again before the
      plan lists the whole chain. The saved-report path is only for a chain
      already partly filed. The chain never starts short, so it cannot land
      the parent with part of its work. A filing error says the slivers were not filed and to run the spec check again.
    - A slice of size S, or with no size, runs whole. A cloud implementer is not
      slivered, whatever the size.
    - An effort 3 slice is refused on a local implementer, whatever its size: rule
      u6 never slivers one. The refusal tells the owner to pick a cloud
      implementer. (A slice with no effort is not effort 3.) A split run, which
      the owner asks for with `--split y`, is not slivered.
  - **Split run** (*proposed*, S61; owner decisions 2026-10-28). A split is
    opt-in per run: `ork run ID --split y` (and the same flag on `ork wave
    start`), or the `s` key on the TUI launch confirm, which flips split and
    plans again (the confirm then shows `split: yes`, the `lead:` and `part:`
    rows, and a `part` row in the lineup editor). There is no Split? prompt
    (adj 189 removed it). ork never chooses a split, and it counts as one run
    against the project and global caps. The slicer contract puts the parts in the slice worktree
    (`slicer ai relay`, Order), so a split makes no worktree beyond the slice's.
    The lead is the implementer's slot in the state machine: its chain, its
    records, its fix rounds and its finish step are the implementer's, with the
    lead prompt (`roles/prompts/lead.md`) and the ledger role `implementer`,
    because the contract has no lead role. The lead's first round starts the
    slice and ends its report with a `## Parts` section, one line per part:
    `- ID: files PATH, PATH; tests NAME, NAME` (or `none`).
    ork checks the list: each id once, each part with at least one file and one
    test, each file a path inside the worktree and covered by the slice's Files
    section. A list that fails pauses the run with every problem named, and no
    part runs; a retry runs the lead again. ork then groups the parts into
    batches: a part joins the first batch that has room (at most 3, matrix rule
    u7) and no part whose files overlap its own (the same file, or a directory
    that holds the other). The parts of a batch run at the same time in the
    slice worktree, the batches one after another, so overlapping parts run one
    after another (`slicer ai relay`: in parallel only when the files are
    disjoint). A part has the implementer's allowlist less the slicer commands
    that write, and the part prompt (`roles/prompts/part.md`) tells it to change
    only its own files, run only its own tests and run no slicer command that
    writes. Each part is a ledger step under the lead's step (`--parent`), role
    `implementer`, and a role record with the part's id (`part` on the record's
    roles; the run record keeps the `parts` list with each part's done mark), so the run
    tree shows the parts under the lead.
    A part's own check is its report (no failed test in its `Tests:` line) and
    the tree: after a batch ork compares the changed files before and after.
    A path that is still changed and is on none of the batch's lists fails the
    part that changed it. With one part in the batch that is known. With
    several, parts that share a tree cannot be told apart by one reading, so
    ork runs the parts whose own tests passed one after another, each with the
    stray paths named, and fails the part whose own run leaves a path outside
    its own list changed; the others stay done. (A part that never touches the
    stray path again is not blamed; the path stays for the review and the
    gate's out-of-scope warning.) A path that a round put back is not a
    violation. File lists are compared as cleaned paths (`internal/a/../b.go`
    is `internal/b.go`). A part whose round ended clean is judged and marked
    done even when a sibling of its batch pauses (unless a stray path makes
    that unclear), so a retry runs only the part that paused. A part that fails
    goes back once, with the reason; a second failure pauses the run. Then the
    ordinary states follow for the whole slice: one round check on the combined
    tree, one review, the architect when the lineup has one (the matrix gives it
    to size L only; it runs once, not once per part), one gate. A part runs no
    review and no gate of its own.
    Findings go to the lead by default (owner decision, adj 385): the fix round
    is the lead's, who may change any file. The lead may instead hand a file's
    findings back to the part that owns the file, for that round only (slicer
    contract, ai.py:920: accepted findings go back to the part that owns the
    file). The fix-round brief lists the parts and their files; the lead's report
    then has a `## Hand back` section, one `- ID: findings` line per part (or
    `none`); indented lines after it, blank lines included, go on with that
    part's findings. ork checks the section (each id a part of the run, once, with
    findings), and a bad one pauses the run with no part run. After the lead's
    round ork runs the named parts, in batches as above, with a brief section of
    the handed-back findings; each is checked like any part and goes back once, a
    second failure pauses the run, and a retry runs only the parts that still owe
    the findings (the part's `hand_back` on the run record, cleared when it
    passes), never the lead's round again. Each such part is a ledger step under
    the lead's fix-round step. The round check, review and gate follow as in any
    fix round.
- **checks:** ork runs the project check command and `slicer check --json`
  in the worktree (`checks.deterministic`). A red result goes back to the
  implementer, with the failing output in the brief, without spending a
  review. The check command comes from `slicer config check_command` when
  slicer has it set, and from the registry when slicer's is empty
  (`project.check-command`, adj 32; S246).
  *Proposed (S285):* a project may also set `round_check_command`, a faster
  command. The checks after implementer rounds run it in place of the check
  command. When the round command is set and differs from the check command,
  the check command runs after a green round check, once, before review or
  the gate (a red result there sends a fix round, as a red round check does).
  The landing re-check always runs the check command. *Decided (adj 1281,
  checks.round-full-fallback):* a round command that exits 2 and whose output
  says run followed by the check command is replaced by one run of the check
  command, and that result decides the round (`internal/engine/states.go`,
  `runChecks`). The round command is not run again, and no second check
  command run follows. With the key unset, or
  equal to the check command, the check command runs everywhere and no second
  run follows a round check. `projects set` refuses the key only while the
  project would have no check command, so `--round-check` alone is valid once
  `check_command` is saved. Each run is its own check row with its own
  command, and the full run's log is `checks-full-<round>.log`, so the
  no-progress test, which reads `checks-<round>.log`, sees round checks only.
  `ork status` names the command of the newest check row (`last check:`).
  *Proposed (S239):* when the project command exits non-zero, ork runs it once
  more, with the same directory and timeout, before it spends a fix round on
  it. A pass on the rerun is a flaky pass: the project command counts as
  green (the round is still red when `slicer check` is red) and `checks[]`
  records `attempts` 2 and `flaky` true, so `flaky` true with `ok` false is
  possible. A timeout is not run
  again. The rerun is of the project command only, and a rerun that cannot run
  pauses like the first run. If the rerun is red too, the brief for the fix round starts with
  the failing test names and their assertion lines (at most 8000 bytes, from
  `go test` text output: `--- FAIL:` lines with the lines under them (with
  `go test -v`, the lines before them since the test's `=== RUN` line), package
  `FAIL` lines, a panic, a data race report and build errors), then the end
  of the log (30 KB) as before. Output that is not Go test output shows only
  the end of the log, as before. The landing re-check follows the same rule.

  *Proposed (S1812):* when the only red of a round check is stale renders (the
  project command passed and `slicer check` reports only `stale_render`), ork
  runs `slicer render` in the worktree once and checks once more before it
  spends a fix round (`internal/engine/states.go`, `renderPrefix`). The check
  after the render is saved as `checks-render-<round>.log`, and the red
  `checks-<round>.log` is kept. A green check goes on to review as any green
  round check does. A red check goes to the replay and fix-round rules as
  before. A render that fails pauses the run at checks, and no fix round starts.

  *Proposed (S701):* when both full runs failed, ork may run the failing tests
  alone once before it spends a fix round, because a test can fail the same way
  in two full runs under load and pass on its own. It does so only for a plain
  `go test` command (flags that carry their value after `=` or have none, then
  package patterns, with no shell metacharacter), and only when the second run
  shows nothing but plain test failures: every `--- FAIL:` line is followed by
  the `FAIL<TAB>package` line of its package, and the output holds no panic,
  fatal error, data race, build failure or setup failure. It reads the changed
  paths of the branch and runs `go list -test -deps -f '{{.Dir}}' PKG` for each
  failing package. If any changed path is a `go.mod`, `go.sum` or `go.work`, or
  the paths cannot be read, or a listing cannot be read or names no directory
  under the worktree, no focused rerun happens and the round is red as before.
  Otherwise each package's tests run alone with the command's flags minus `-run`,
  `-count` and `-v`, then `-count=1 -run '^(A|B)$' PKG`.

  *Decided (S746, adj 785):* the focused run happens when a changed path lies in
  a directory the listing names under the worktree (the package, a package it
  imports, or a `testdata` folder under them) too. Then, after every focused run
  passed, each failing package runs alone once as a whole, with the command's
  flags minus `-run`, `-count` and `-v`, then `-count=1 PKG`. If all of the runs
  pass, the project command counts as green and `checks[]` records `flaky` true
  and `flaky_tests`, so `flaky` now means a later run passed, or all the failing
  tests passed alone (and, where the diff reaches the package, the package
  passed alone). If one fails alone, or a reached package fails as a whole, the
  round is red as before and the fix-round brief reads the second full run, not
  the focused or package one. When no failing package is reached by the diff, no
  package run happens. ork does not run the failing tests on main to compare
  (adj 786) for the flake rerun; S865 runs a narrower base check. A timeout is
  not run again, and a focused or package run that
  cannot run pauses like the first run. The landing re-check follows the same
  rule: a pass alone lets the landing go on, with its row in `checks[]` marked
  the same way.

  *Decided (S865, adj 878):* when a round check is still red after the S701 run
  with plain test failures, ork finds each failing test's `_test.go` file: the
  package directory is the import path minus the module path that `go.mod` in
  the check directory names, and the file is the first `_test.go` file there
  with a line that starts with `func NAME(`. Tests whose file is outside the
  slice Files list run once alone, with the focused command, in a detached
  checkout of the merge base (`RUNDIR/tmp/base-rerun-ROUND`, removed after).
  Their output goes to `base-rerun-ROUND.log` in the run directory, not to the
  check log, so the fix-round brief does not change. `checks[]` records
  `base_red` (each test that failed on the base too, as `NAME in PKG`),
  `base_commit` (the merge base) and `base_log` (set whenever a base run
  happened). No `go.mod`, no declaring file, a test in Files or a timeout runs
  no base checkout. A checkout or read that fails records nothing and never
  pauses the run. The replay check and the landing re-check do not run it.

  *Proposed (S655, adj 718):* a red round check whose whole log is byte-identical
  to the previous round's, with the worktree changed, is run once more
  (`checks-replay-<round>.log`, with the S239 rerun of a red run) before the next
  implementer starts, because a real run would almost never print the same text
  twice. A green rerun lets the round go on. A red rerun with new output is the
  fix round's feedback. A red rerun that repeats the previous round's log again
  still starts the fix round, and the brief's "Checks failed" section opens with
  a notice that the output may be a replay and tells the implementer to run the
  failing test itself and say in its report what it saw. *Proposed (S1452):*
  before the round check, ork reads the branch's changes against the merge base.
  When no file outside `.slicer/`, `decisions/` and `landed-changed/` changed,
  no check, reviewer, UI pass, architect or gate runs, and the implementer gets
  the round back with a one-line log, unless the slice has the tracking-only flag
  (`slicer set ID --add-flag tracking-only`), whose round goes on to its checks
  and review (*proposed*, S1786). Two such rounds in a row pause for the
  owner as a round with no progress does. *Decided (adj 1441):* a round whose branch changes files outside the tracking paths, but none in the slice's Files section, goes back to the implementer the same way, and two such rounds in a row pause. A slice with no Files list, or a failed read, goes on to the round check (`internal/engine/filescope.go`, `touchesSliceFiles`). A refuted claim in an empty round skips
  checks and goes to the reviewer; if the reviewer agrees, ork retires the slice
  with the reviewer reason and stops the run (S1694, adj 1126). An owner answer on the round, or a `[fix]` finding in the reviewer report, keeps the slice open: the claim is dropped and the report is triaged as usual (*proposed*, S1745). *Proposed (S1561):* in a project with
  `go.mod`, the round check (and its replay, and the check after a render,
  S1812) is also red when a `TestX` name in the slice's Failing tests has no `func TestX(` in any `_test.go` file of the
  worktree, except a name followed by `(example)`, which is example data and
  is not required (adj 1610). The log ends with one `Failing tests names TestX, which no _test.go
  file in the worktree declares.` line per name, and the brief shows it. *Proposed (S1388):* in a project with `go.mod`, the round check (and its replay, and the check after a render) is also red when `gofmt -l` lists a changed Go file that still exists. The log ends with `gofmt -l lists FILE; run gofmt -w on it.` for each such file, and the brief shows it. *Proposed (S1412):* the brief's check body opens with a `Failed checks:` section that holds those `gofmt -l lists` lines and the `Failing tests names` lines, ahead of the excerpt and the log tail; the advisory section of `slicer_check_command` is written after them, so it no longer cuts them. *Proposed (S1406):* the round check, its replay and the check after a render also run `GOOS=windows go vet ./...` and `GOOS=darwin go vet ./...` when a changed Go file that still exists has a `//go:build` line or a GOOS file name. A failing vet is red only when the same vet passes on the merge base, which adj 1398 decided. A vet that also fails on the merge base is logged as advisory, and a vet of the merge base that cannot run is logged and never red. As decided (adj 1421), in a project with `go.mod`, the round check (and its replay, and the check after a render) is also red when a `./` or `../` package or file argument of a `go test`, `go vet`, `go build`, `go run` or `gofmt -l` row that expects exit 0 does not exist in the worktree. A folder before `/...` is tested too. Other arguments are not: words after `-args`, the arguments after a `go run` package, the values of flags such as `-run`, and the arguments of other commands. The log holds `Check path PATH does not exist in the worktree (COMMAND).` for each such path, and the brief shows that line under `Failed checks:` (`internal/engine/checkpaths.go`, `missingCheckPaths`). *Proposed (S1558):* the round check, its replay and the check after a render are also red when a path the Files section marks `(new)` does not exist in the worktree, with or without a `go.mod`; the log holds `Files lists PATH as (new), but it does not exist in the worktree.` for each such path, and the brief shows it under `Failed checks:` (`internal/engine/newfilesexist.go`, `missingNewFiles`). *Proposed (S1757):* the round check, its replay and the check after a render are also red, with or without a `go.mod`, when the Check section names the slice as a parent and `slicer list --parent ID --all --json --lean` shows no child under it; the log holds `Check requires child items with parent ID, but slicer list shows none; file them in the worktree with slicer add --parent ID.`, and the brief shows it under `Failed checks:` (`internal/engine/childitems.go`, `requiresChildItems`). A failed list is logged as `could not run: slicer list --parent ID: ...` and is not red. *Proposed (S1839):* in a Go worktree with node-gated tests, each checks-state log for a check that runs a project check command says whether node is on the check PATH and names those tests (`internal/engine/nodetests.go`, `nodeGatedTests`); it never turns a round red.

  *Proposed (S279, adj #178, `checks.outside-problems`):* a red `slicer check`
  does not make a round check red when the branch is behind its base branch
  (the base is not an ancestor of the worktree's HEAD) and every problem names
  a tracked item other than the run's own. A problem names an item when it
  reads `ITEM: message` or `ITEM / SECTION: message`; the item compares
  without regard to case. A problem with no item, a problem that is not a
  string, a non-empty `stale_render`, `orphan_render` or `stale_sync`, a git
  error and a branch that is up to date each keep the round red. The project
  check command is judged as before. When ork defers, it writes one
  `deferred to land (branch behind BASE): PROBLEM` line per problem to the
  check log after the slicer output, records the problems in
  `checks[].deferred`, and adds a "Deferred tracking problems" section to the
  reviewer and gate briefs that says the landing merge and its re-check decide
  them and asks the role to name them as deferred, not as findings. The finish
  step's brief carries the same list and says its `--check` may be red on
  exactly those problems, which is expected. Only the round checks defer. The
  landing re-check, which runs after the base is merged in, never does, so a
  problem that stays red there gets the landing's one implementer fix round.
  A run that stops after the commit (`StopAfterCommit`, state `committed`) has
  no landing in ork: the owner's own landing, with its merge and `slicer
  check`, decides the deferred problems then. ork writes no git during the
  rounds.
- **review:** the reviewer runs read-only, with the fingerprint applied
  (`role.readonly-fingerprint`). The architect runs after accepted findings
  have been addressed and before the gate (`slice.architect-order`, adj #123),
  exactly when the lineup has an architect entry. ork does not read the slice
  size (`slice.architect-size`, adj #151); in a split run the entry comes from
  the matrix's split no call, which gives the architect to size L only.
  - **UI pass** (`roles.ui-pass`, adj #165). When the lineup has a `ui` entry
    and the slice's Files section names a UI path, the UI pass starts with
    the reviewer, at the same time, and neither waits for the other. A UI
    path is one in backticks under `internal/tui` (its golden views too) or
    `internal/cli`, `docs/tui.md`, `docs/dashboard.md` (the web dashboard, S1101), or a `ui.*` adj key (AGENTS.md; matrix
    rule u10). On any other slice no UI round runs. Nor does one run on a
    slice whose diff, the run's tracking paths aside, changes only files
    under `internal/engine` and docs other than `docs/tui.md` and the web `docs/dashboard.md` (brief or
    prompt text; S987, adj 921), and no UI pass runs when no file outside
    `.slicer/`, `decisions/` and `landed-changed/` changed, as after a refuted
    claim or on a tracking-only slice; the reviewer still runs (S1450, adj
    1438); a diff that cannot be read keeps the UI pass. The UI pass is
    read-only with the fingerprint applied, gives no
    verdict, and reports sections (A) to (D) like the reviewer. It runs
    once, with the first review.
    The findings of the two reports go to one fix round. A sibling owner
    question is queued in `queued_questions[]` and asked after the first
    answer; other sibling pauses are still dropped. A stop overrides a pause
    and cancels the running sibling, recorded with exit `cancelled`. After a
    pause, a retry runs again only the role whose report does not stand.
    When the first pause is not a question and a sibling question is queued,
    a retry asks that question first and runs no role. The retried pause
    rides on the question as `pending.retry`; after the answer the retried
    role runs with its own context (the report shape or lost process section;
    a question or shape pause also resumes the role's session) and the sibling
    role with its answer (S159, *proposed*).
    Skills (*proposed*, S209, adj 171): `ui_pass_skills` in the project
    registry is a list of names. The engine passes the selected lineup
    vendor to the brief builder. Only a `claude` UI pass with a non-empty
    list gets a `## Skills` section just before `## UI design doc`.
    It advises the pass to load the named skills and, if one is missing,
    report that and go on. A `codex` UI pass
    never gets that line. The role prompt stays vendor-neutral and skill-free.
    An absent or empty list adds no line. ork does not check skill existence
    and never reads vendor files.
    Renders (*proposed*, S121; adj #165): the
    UI pass writes each changed view as plain text files at 80x24, 120x40 and in
    ASCII mode, in `tmp/ui-N/renders/` of the run directory, using the
    project's own tooling. ork makes that directory, empty, before each UI pass
    starts (S581), so the pass and its test files write into it without making
    it. Every UI pass after the first in a run is told in its brief that the
    directory started empty and that it must write its renders again (*proposed*,
    S1856). When the gate passes, the
    approval card keeps the files of the latest UI pass that ended well (see
    Approval card).
    Each render section appears only when the worktree has its render test
    (adj 662, adj 668). For missing tests, a generic `## Renders` section
    points to the project's `AGENTS.md` and docs and uses only its tooling.
    Views that tooling cannot render without changing the tree get no file;
    the pass says so in its report. For ork CLI views, the brief names
    `go test ./internal/cli -run TestRenderCLIViews -renders DIR`, with
    the role's renders directory (`TempDir/renders`) as DIR
    (adj 505, superseding adj 487; adj 667, superseding adj 508). The CLI
    render test has no `-render-size` or `-render-print` flag, which are the
    TUI render test's. *Proposed (S929):*
    no other test in either package has a name that contains
    `TestRenderCLIViews` or `TestRenderTUIViews`, so the unanchored `-run`
    pattern runs the render test alone; a test in each package checks this.
    The test flag writes `status.txt`, `status-summary.txt`,
    `status-summary-long.txt`, `show.txt` and `help.txt` using existing
    CLI fixtures, without editing the tree. `-render-fixture NAME[,NAME...]`
    writes only `NAME.txt` for each name: those five and `projects-set`,
    `projects-set-fields` (the `ork projects set` field flags that
    `projects-set` does not run), `projects-set-refusals`, `projects-show` (*proposed*, S1431: `ork
    projects show` with environment lines, a ref bundle, permissions and a
    masked vendor key), `wave-start`, `status-queued-held`,
    `status-engine`, `summary-real`, `projects-setup`, `fake-reply`,
    `matrix-copy-preview`, `matrix-copy-ask`, `matrix-copy-stale-preview`,
    `wave-start-finding` (a wave start with `--yes` that holds one item on a
    Check finding and starts the other), `wait-block` (`ork wait` on one run:
    the text block of a question pause with its decision key, a shape pause
    with none, and the slot-wait run that stops on a new question),
    `wait-lines` (several runs, one line each), `wait-stop` (the stage-end
    line, the timeout message and the nothing-active messages), `wait-wake`
    (one tick with both settings off and one run line, the wait's line, and a second
    tick where the run is paused),
    `status-release-target` (`ork status` with runs that carry a release
    target and planned wave, and one run that has none),
    `summary-release-target` (`ork status --summary` with `Next` rows that
    carry a release target and wave, a target only, or neither), `spec-draft`
    (`ork spec draft` with a prompt for each section and the typed answers
    echoed after each prompt, with `--answer` notices, and without a
    terminal), `spec-draft-apply` (`ork spec draft
    --apply`: applied, nothing to apply, a daemon refusal and the `--json`
    usage error; `ork spec draft --apply --check`: the applied lines and
    `S1: ready`, two slices with one held, and a question; S847),
    `stats-friction` (`ork stats --friction`: the report with
    its per-day, per-run and drafts tables, and the empty report),
    `status-rebuild-building` (S785, *proposed*; `ork status` while the daemon
    builds), `status-rebuild-queued` (S1655, *proposed*; a queued run waits for
    the rebuild), `status-rebuild-released` (S1400, *proposed*; `ork status` after
    the hold limit released role starts), `api` (`ork api outline`, `sym`,
    `files` and `spec` on one sample file and slice, then *proposed (S1375)*
    `ork api config` printing a string, a list, `--json` and a refused key,
    then `ork api refs`, `changed`, `moved`, `run-split` and `worktree`; a
    test requires every `ork api` subcommand to be shown by an `api` or
    `api-*` fixture), `api-moved` (S2000; `ork api moved` with lines out of
    order, unmatched lines and a file not read, then its `--json` form, then a
    branch with no changes),
    `api-tests` (S1011, *proposed*; `ork api tests` passing with a skipped
    count, with a failed test and a failed package, exiting with no failure
    with and without a stderr tail, and the JSON form), `feedback`
    (`ork feedback`: a filed entry with possible-duplicate and possibly-covered
    lines, an entry already filed, and an asked adj record; `ork feedback
    consolidate`: the list and the apply, S1823), and `stats-usage`
    (`ork stats --usage`: the per-role
    and model table with a known and an unknown cost, exits, rounds per run,
    fix rounds with no fix finding and findings, and the empty report)
    (adj 542, adj 629; S743, adj 763; S768, adj 781; S832; S816; S901; S858;
    S1011).
    The `stats-score` fixture (`ork stats --score`) shows the scorecard
    tables and the empty report. The `stats-trial` fixture (`ork stats
    --trial`) shows the local size trial runs beside the haiku figures for the
    trial size, and the empty report.

    *Proposed (S1033, adj 913):* the `report-html` fixture is the HTML source
    of the page `ork dashboard --project NAME --html` writes, with a target
    release, and the `report-live` fixture is the HTML source of the page
    `ork dashboard --project NAME` serves (S1103), with stuck, running, needs-you and vendors-out
    rows from a fixed daemon snapshot, a title over 80 runes and a wait
    reason over 140 runes.

    *Proposed (S1100; adj 924, 925, 926):* the `dashboard-html` and
    `dashboard-live` fixtures are the HTML source of the static and the
    served all-projects dashboard page (the web dashboard, docs/dashboard.md),
    built from two active projects and one idle one at a fixed clock.
    *Proposed (S1101):* both now go through `ork dashboard`: `dashboard-html`
    is the page `ork dashboard --html --out DIR` writes from a fixed daemon
    status and registry, and `dashboard-live` is one build of the page
    `ork dashboard` serves. The `dashboard-help` fixture is
    `ork dashboard --help`. The `dashboard-text` fixture (S1284, adj 977) is the `dashboard-html` page as text for the UI pass: no markup or script, hidden sections dropped, each chart one `[chart: LABEL]` line. *Decided (S1496; adj 1033: static flag):* the `dashboard-static` fixture is the page `ork dashboard --html --static` writes from the same status and registry. For a phone width, adj 1057 chose a text render at a width. *Proposed (S1539):* the `dashboard-text-400` and `report-text-400` fixtures are the static dashboard page and the relay report page as text at 400 px, with the hidden phone columns dropped, a line of estimated column widths above each table, a `[breaks: ...]` or `[overflows: ...]` line for each cell wider than its column and a final count; it is an estimate, not a layout (`internal/cli/pagetext_test.go`, `pageTextAt`). *Proposed (S1594):* the `auto-status` fixture is `ork auto status` over a fixed daemon reply, with one project on and one off. *Proposed (S1617):* the project on has a started slice and a skipped one. *Proposed (S1646):* the `auto-pass` fixture is `ork auto pass ork` over a fixed daemon reply, with one project off that has a pass that started a slice and one on with no pass. *Proposed (S1695):* the view also shows stderr in the order a terminal does, and a second, refused `ork auto pass` that ends with `no pass ran`. *Proposed (S1620):* the `handoff-resume` fixture is `ork handoff resume` on a saved snapshot with a two-line question on its paused run and a vendor out, and the `handoff-note` fixture is `ork handoff note` add, list and done over fixed daemon replies. *Proposed (S1606):* the `handoff-save` fixture is `ork handoff save --scratch DIR` over a fixed daemon reply with the JSON, markdown and scratch paths. *Proposed (S1641):* the `status-daemon-path` fixture is `ork status` over a daemon reply with `daemon_path`, and the `projects-show-check-tools` fixture is `ork projects show` over a reply with a PATH and one check tool that is not found. *Proposed (S1672):* the `projects-show-no-daemon-path` fixture is `ork projects show` over a reply with no daemon PATH, which prints `PATH not reported (restart the daemon)` and no `check_command` row. *Proposed (S1352):* the `dashboard-run-detail` fixture is the dashboard run detail panel of one landed run as text (`internal/relayreport/rundetail.go`, `RunDetailText`), its Steps table and its Timeline of steps and waits. *Proposed (S1188):* the `dashboard-partial-text` fixture is the dashboard page written with no daemon, as text, with its `Not known` cells, and `dashboard-empty-text` is the page for two projects with no runs. *Proposed (S1830):* the `settings` fixture is `ork settings show`, `show KEY` and a refused decrease; `daemon-status` is `ork daemon status` with roles idle and with roles running and main behind; `api-pyinspect` is `ork api pyinspect` over a fake python3 (a result, a cut result, a python3 failure and a bad NAME); `api-spec-no-decision-log` is `ork api spec` in a project with no decision log. *Proposed (S1857):* the `dismiss` fixture is `ork dismiss` with an unmerged branch, which the daemon keeps, and with `--force`, which deletes it; `retry-local-chain` is `ork retry --implementer` with an all-local chain (the local-rows warning) and with a cloud row (no warning). *Proposed (S1859):* the `api-color` fixture is `ork api color` with a hue and a gray color, with --against, and with a bad HEX. *Proposed (S1821):* the `refile` fixture is `ork refile prism` over a fixed daemon reply that re-files one slice and one ask, and prints the backup branch, the new IDs and the commit. *Proposed (S1771):* the `ai-tick-skill` fixture is `ork ai tick`, then `ork ai skill --install` writing the skills, finding them unchanged, and refusing a file that holds other text. *Proposed (S1942):* the `api-refs-guards` fixture is `ork api refs slot --guards` and its `--json` form on a sample file with a range loop, an if, an else, a case and a use under no condition.

    A relative `-renders` path
    is resolved against the module root (the worktree), not the package
    directory, and an absolute path is used as given (S770).
    With no flag it writes nothing.
    Files contain the command output as printed; no width is imposed
    (adj 509). The commands write straight into `renders/`; ork's approval
    card lists every `.txt` file there. The UI brief and prompt tell the role
    to keep at most 24 files in `renders/`, counting the CLI and TUI files
    together, because the card keeps 24 (`maxRenders`). `VIEW-` names are for
    views the brief's render sections do not cover. *Proposed (S936):* the brief takes the extra fixture names from `renderFixtureNames` in the worktree's `internal/cli/render_test.go`, so they match what `-render-fixture` accepts there, and falls back to ork's built-in list when that line cannot be read.
    `TestRenderFixtureDocsListEveryFixture` checks that this document and the
    guide include every additional render fixture by its exact name in their
    `-render-fixture` lists, ignoring mentions elsewhere in the documents.
    No renders expected (*proposed*, S584; adj 600): ork skips the run's own
    tracking paths under `.slicer/` and `landed-changed/` in the branch's diff.
    When at least one path is left and every path left is a `_test.go` file
    under `internal/tui`, no view changed. The UI
    round's brief then gets a "No renders expected" section, and its Done-when
    item for renders says that no renders are expected and none are to be
    written. A diff whose remaining paths are all `_test.go` files under
    `internal/cli` or `docs/*.md` directly under `docs/` gets a
    "No renders expected for CLI tests and docs" section and the matching
    Done-when item (adj 643). A diff whose remaining paths are all `_test.go`
    files under `internal/cli` or `internal/tui` or `docs/*.md` directly under
    `docs/`, and that matches neither shape above, gets a "No renders expected
    for tests and docs" section and the matching Done-when item (S774,
    adj 643). The UI pass still runs. When the diff changes only `internal/cli`
    output and docs, with at least one non-test CLI path, the brief adds
    "Renders are identical at every size": the 80x24, 120x40 and ascii
    renders are identical, so the role keeps the `NAME.txt` files the CLI
    render command writes and writes one `VIEW-80x24.txt` only for a changed
    view no fixture prints, or, with no CLI render command, one
    `VIEW-80x24.txt` per view (*proposed*, S825). The role says in its report
    that the sizes are identical. The renders
    Done-when item stays. A diff of only `internal/relayreport` and direct `docs/*.md` other than `docs/tui.md` (`internal/engine/states.go`, `webDashboardOnly`) gets a "Web dashboard only: no TUI renders" section that says no TUI renders are expected and names the `dashboard-html` fixture, and the "TUI views unchanged" section is not added for it (*proposed*, S1300). The render request stays as it is (adj 1290). The reviewer's brief gets none of these sections.
    The TUI views note (S1172, *proposed*; adj 1290 decided that comments are ignored by token and that the render request stays as it is): a diff that changes no TUI render code under `internal/tui` (comments and tests aside, each Go source compared token by token with `sameGoTokens`) and no file under `internal/tui/testdata/golden` adds a "TUI views unchanged" section, which says the TUI renders should show unchanged views and that the render request stays as it is. The section is not added when the worktree has no `TestRenderTUIViews`, for a diff with one of the test-and-doc shapes above, for any other change under `internal/tui`, or when a source cannot be read. A diff that cannot be read adds none and does not pause the review, and
    any other diff leaves the brief as it is, apart from that note.

    CLI render fixtures for the changed output (*proposed*, S678; adj 714,
    adj 729, `ui.cli-fixture-lookup`, declared table): when the slice's Files
    section names a non-test `.go` path under `internal/cli` (not under
    `internal/cli/testdata`) and the worktree has `TestRenderCLIViews`, the UI
    brief gets a "CLI render fixtures for the changed output" section, whether
    or not the diff could be read. One sentence says that the fixtures below
    print each changed file's output, that the pass names them with
    `-render-fixture NAME[,NAME...]`, and that it checks whether a render shows
    each changed output line. Then one line per path gives the path and the
    names of the fixtures that print it, joined with a comma and no space so
    the list can be pasted into `-render-fixture`, or `none`; a `none` line says that
    the pass names the changed lines no render shows in its report and writes
    no render for them. The fixtures come from a table of each fixture's
    non-test `internal/cli` files in `internal/engine/clifixtures.go`,
    *proposed (S1047):* read from the worktree's copy of that file, so a
    fixture the slice maps is named for its files, with ork's built-in table
    when the file cannot be read. `TestCLIRenderFixtureFilesCoverEveryFixture`
    keeps the table in step with `renderViews`. The table lists fixtures per
    file, not per changed line, so
    the pass still checks that a render shows the changed lines. The renders
    Done-when item stays and the reviewer's brief gets no such section. *Proposed
    (S1831):* at the gate, ork searches the UI pass's renders for each output
    string the diff adds and lists the ones no render shows in the gate brief and
    on the approval card (`internal/engine/clifixtures.go`,
    `unrenderedFragments`; `internal/runrec/record.go`, `ApprovalCard`, field
    `Unrendered`); the warning is advisory.

    The section also reads the worktree diff (*proposed*, S737, merging S749
    and S752; adj 729): ork runs `git diff -U0` against the merge base for each
    changed path and for `internal/cli/render_test.go`; for an untracked new
    file it reads the file and counts every line as added. From the added lines
    of a CLI source path that call a print or error function it takes up to six
    literal output fragments (at least 8 bytes, split at format verbs and
    newlines). A path that adds fragments, when the diff adds no fixture to
    `renderViews` and does not change `render_test.go`, gets a `none` line that
    quotes the fragments, says the diff adds no render fixture, and names the
    fixtures the table maps to the file only as "mapped by file" and not known
    to print them, and names a candidate fixture case (*proposed*, S1372): a new
    row in `renderViews` that prints the quoted fragments, beside the mapped
    fixtures when there are any, which the pass reports as a `[later]` finding,
    and the section suggests a name for the row (*proposed*, S1772), from the
    file name, that no fixture in the table has.
    When the diff adds fixtures to `renderViews`, the section
    names them, says the table does not list them (or, *proposed (S1047)*,
    that the worktree's table maps them, when it lists every one), and tells
    the pass to render them with `-render-fixture`; the mapped lines stay as
    they were. The flag
    is advisory and static: ork does not run the render test, "none" means no
    fixture is known to print the strings, and the pass still renders the
    fixtures and searches each text for each string. A diff that cannot be read
    leaves the section as described above. The TUI has the same flag, from the
    adj 1392 decision: `internal/engine/tuifixtures.go`, `tuiFixturesSection`,
    names the output strings a changed `internal/tui` source adds when
    `internal/tui/render_views_test.go` is unchanged, and lists the fixtures in
    its `renderViews`.

    The UI brief also tells the pass that a `go test -run` pattern holds no
    unquoted pipe, because that makes a compound command that the permission
    check denies, and gives the one-test-per-command form (S565); a listed
    Check line with a quoted pattern runs as listed (S1071, adj 1027).
    TUI views and the pass's commands (*proposed*, S538; adj 644, adj 649,
    adj 650, adj 651, superseding adj 507 and the overlay recipe of S416):
    the UI brief's `## TUI renders` section gives
    `go test ./internal/tui -run TestRenderTUIViews -renders DIR`, with the
    role's renders directory as DIR. Add `-v` to see go test's output. For each
    fixture the flag writes `NAME-80x24.txt`, `NAME-120x40.txt` and
    `NAME-ascii.txt` (the mono theme and ASCII option, at 80x24) as plain text
    from the TUI test harnesses, without changing the tree.
    `-render-fixture NAME[,NAME...]` writes only the named fixtures; with no
    `-render-fixture` the five defaults are written: `overview`, `roadmap`,
    `launch-confirm` (the launch plan and its confirm bar), `approval-card`
    (a run's approval card with three human checks) and `approval-render` (the
    card's render viewer on its first render). Name `waves-target` (the Waves
    screen with release targets and planned waves), `pane-last-check` (S325,
    *proposed*; a run pane with its last check line), `pane-last-check-long`
    (S676, *proposed*; the same pane with a command too long for 80x24, cut in
    the middle), `decisions-no-adj`
    (S270; the Decisions tab of a project without adj) or `bell-muted` (S234,
    *proposed*; the sidebar cue of a project with bell off),
    `needs-you-muted` (S1204, adj 1162; the aggregate Needs you with a muted
    project), `bell-muted-no-slicer` (S688, *proposed*; a narrow sidebar with muted
    no-slicer and removed rows) or
    `waves-spec-check` (S674, *proposed*; the Waves screen with three ticked
    items showing ready, no-spec and Check-finding notes) or `spec-draft-advisory` (S1312, adj 1375, *proposed*; the spec draft with a Check advisory shown as a `Note:` line) or
    `pane-landing-conflict` (S685, *proposed*; a run pane paused on a landing
    conflict, with the wrapped reason) or
    `rebuild-building` (S785, *proposed*; the status line with the build running) or
    `rebuild-draining` (S785, *proposed*; the status line while the daemon
    drains) or `rebuild-released` (S1400, *proposed*; the status line after
    the hold limit; *proposed* (S1418, adj 1006): the three rebuild fixtures also write `NAME-WxH.txt` at the widest width, at height 24, where the notice is cut to `rebuild pending`) or
    `running-landing-wait` (S784, *proposed*; a Running landing row whose line 2
    says it waits for the daemon's build) or
    `running-daemon-wait` (S792, *proposed*; two Running rows whose long titles
    share line 2 with a daemon wait) or
    `lineup-editor` (S829, *proposed*; the Waves lineup editor with its run-only line) or
    `settings` (S843, *proposed*; the project settings pane at its top) or
    `settings-end` (S843, *proposed*; the same pane after G, at its end) or
    `approval-card-gate-in-code` (S1552, *proposed*; the card of a gate ork passed in code) or `approval-card-unrendered` (S1831, *proposed*; the card with the unrendered output warning) or `approval-card-unrendered-long-id` (S1947, *proposed*; the same card with a full-length run ID) or `approval-card-renders` (S1943, *proposed*; the card with its renders line and no warning) or `pane-batched-sliver` (S1601, *proposed*; the open pane of a batched mid sliver, with no reviewer and the gate in code) or
    `stop-refusal-stopped` (S1754, *proposed*; the status line after stop on a stopped run, with a full-length run id)
    to render a non-default fixture. An unknown name fails with
    `no render fixture` and the list. `-render-size WxH[,WxH...]` adds
    `NAME-WxH.txt` for each size beside the three. `-render-print` prints each
    file's text to stdout under a `## NAME-SIZE` header line, with or without
    `-renders`. No file is written without `-renders`. When the `-renders`
    directory is missing, the test creates it, with its parents. A relative
    `-renders` path is resolved against the module root (the worktree), not
    the package directory, and an absolute path is used as given (S770).
    The slice that changes a TUI view adds its fixture to
    `internal/tui/render_views_test.go`; a view with no fixture is reported, not
    rendered. `TestRenderTUIFixtureDocsListEveryFixture` checks that this
    document and the guide name every TUI fixture in backticks in that list.
    The prompt tells the pass to run one plain command per shell call (no `&&`,
    `;`, pipe, redirect or env prefix). A cloud Claude UI pass's brief adds an
    "Allowed forms" Done-when item that lists the allowlist the runner sends
    (the fixed read-only list plus Skill, `engine.CloudUIAllowlist()`), the Edit
    and Write rule under the temp directory, and says any other command is
    denied. No permission is added.

    A UI pass on `claude` and `claude-local` may write its run temp directory,
    where the renders directory lives (S667, adj 679, 687). A cloud `claude`
    pass may also write its process TMPDIR, as before. A `claude-local` pass
    may write nothing else: the runner keeps the Edit and Write tools, passes
    the run temp directory as `--add-dir`, and adds the same rule to
    `--allowedTools` and to the approval hook's allowlist, but not a TMPDIR
    rule, so the command line grants no more than the hook, which decides
    there. Their briefs say the renders directory is an exception to the
    workspace limit. A `codex` or `codex-local` UI pass runs with
    `-s workspace-write -C TempDir/renders --add-dir TempDir`
    (S670; adj 685, 851, 852; `internal/daemon/runner.go`, `Run`). A read-only
    `codex` or `codex-local` reviewer or gate with a temp directory runs with
    `-s workspace-write -C TempDir --add-dir TempDir`, so its `go test` runs in
    the temp directory against the worktree, and the round adds
    `--skip-git-repo-check`, because the temp directory is no Git repository
    (S2170, adj 1406; `internal/daemon/runner.go`, `Run`).
    Probe 13 saved a clean worktree status and a successful `go -C WORKTREE test`
    command writing renders. The separate B run reports the worktree write
    refused with `Read-only file system`; Codex emits no command event for it
    (`testdata/vendors/codex/13-ui-renders-root-B.stdout`). Its UI brief offers
    the renders exception and names the render commands with `go -C WORKTREE`
    (`internal/engine/brief.go`, `BuildBrief`). A resumed Codex UI pass uses
    the same fields for writable roots; that shape is *unverified* (no probe).
    *Proposed (S964):* its Helpers text says the run starts in the renders
    directory, so the ork api commands cannot read the worktree there. `grok`
    and `grok-local` are deferred and do not get it (adj 686).

- **architect:** one read-only review with the fingerprint applied. The report
  needs only the shared `## Owner needed` section. The whole report goes to an
  implementer fix round, even when it has no findings; ork adds no parser
  (`slice.architect-report`, adj #150). Green checks after that fix lead to the
  gate. An answer to the architect's question that picks a `[change]` option
  starts the implementer fix round first, and the architect resumes after the
  green checks (adj 1169, adj 150, adj 1673). The architect is not repeated
  after a gate FAIL.
- **fix round:** the implementer is resumed with the confirmed findings. A
  small fix round is reviewed and gated in one pass (contract v7).
- **finding kinds** (adj #163, `review.finding-kinds`): the reviewer, the UI
  pass and the gate tag each finding `[fix]`, `[owner]`, `[owner blocker]` or
  `[later]`. A finding is a list item or paragraph that opens with the tag;
  lines indented under it belong to it. A finding without a tag is a fix, so a
  report without tags behaves as before. In a section whose only tags are
  `[owner]` or `[later]`, an untagged paragraph is evidence (adj 1496) and
  only untagged list items are fix findings. `Triage` and `TriageGate`
  (`internal/engine/report.go`, `Triage`; `internal/engine/report.go`, `TriageGate`) sort a report:
  - *fix*: the only findings the fix round reads. A tagged report goes to the
    fix round as its fix findings, without the others; an untagged one goes
    whole. A `claude-local` or `codex-local` implementer's fix round takes
    every fix finding of the reviewer and the UI pass, as a cloud one does.
    When there are more than one, the findings file ends with a note that the
    reviewer reviews the whole diff again (S1226; S2191; adj 1435, which
    replaces adj 1085 and adj 1088; `internal/engine/states.go`,
    `localFixVendor`). A report with `[fix]` findings counts only those, so an
    intro line beside them is not one; a report without any counts its untagged
    fix items. Green checks after such a round go back to review, not to the
    architect or the gate (adj 1098; `internal/engine/states.go`,
    `localFixSinceReview`).
  - *owner*: the finding is an owner question in the shape of S111: a title,
    `Options:` with 2 to 4 numbered labels, `Recommend: N - reason` (the dash
    may be a hyphen, an en dash or an em dash; S132, *proposed*), and an
    optional `Decision key:`. The prompts say the body holds only those lines,
    with no list marker before `Options:`, `Recommend:` or `Decision key:`.
    The parser is lenient (S288, *proposed*): it strips one leading `- `, `* `
    or `+ ` marker from `Options:`, the option lines and `Recommend:`, and
    every other body line stays in the finding's `text` as context. A
    non-blocking finding keeps that context in the run record only; a
    blocker's question carries the context lines above its block. A body
    line between two numbered options, a numbered line that is not a valid
    option, an option or numbered line after `Recommend:`, a repeated
    `Options:` or `Recommend:`, a `Recommend:` before `Options:`, a
    `Decision key:` line behind a list marker, and a body without `Options:`
    or `Recommend:` are still refused. The `## Owner needed` block and the
    spec check's question blocks are read the same way (owner decision
    2026-11-07). ork keeps the finding in `findings[]` of the run record and
    shows it in the pane. It does not block. `[owner blocker]`
    makes ork pause the round with a `question` pending, as an `## Owner needed`
    section does (`questions[]`, the answer reaches the same role, and
    `reviewDone` runs that role again). A malformed owner or later finding is
    a report shape error. Proposed (S137): every blocker is asked, with
    remaining questions persisted in `queued_questions`; the role reruns
    after all answers. Repeating an answered blocker pauses with an error
    instead of asking again. The resumed role receives all its recorded answers.
    A non-blocking finding can be answered from the pane without pausing or,
    unless the answer picks a change option (S1881, adj 1169), advancing the
    run; its answer and timestamp stay on the finding, and a
    decision key also records the answer in adj when the project has adj.
    *Proposed (S223):* a non-blocking owner finding is also asked in the
    relay ledger at once, with `slicer relay-run ask` and no `--blocker`, so
    the orchestrator step keeps running; the finding keeps the question's id
    (`ledger_question`). The owner's answer in ork is written to that question
    (`relay-run answer RUN QID --text ... --by ...`); an answer given while the
    ask was still in flight is written as soon as the id is stored. ork reads the question
    (`relay-run answer RUN QID --get`) before it builds the approval card and
    again before the finish step; an answer given in the ledger is recorded on
    the finding (`answer`, `answered_at`), as an answer given in ork is, and
    `ork show` prints it. The approval card keeps an owner question only while
    it is open, so an answered finding, whichever way it was answered, leaves
    the card. It is not filed in adj (`process.owner-answers`, adj 170),
    and an answer the owner gave in ork is never replaced. An answer that
    picks a `[change]` option, and that ork has by the time it builds the
    card, starts a fix round (S1881, adj 1169), and the gate of that round
    gets an Owner change answers section with the chosen option and the
    answer as written, and fails a diff that does not make it (S1901, Jon
    2026-12-15); any other change the owner wants reaches the implementer
    through the owner's fix action on the card.
    A question still open stays an
    open finding. These ledger calls are advisory: a failed ask, write or read
    leaves the finding as it was and the run goes on. None is made once the run
    has a commit.
  - *later*: ork keeps it in `findings[]` as an offer. A later finding whose
    title is similar to an earlier later finding in the same run (word-set
    similarity 0.5, adj 493) is merged into it: ork keeps the first and adds
    the line "Also reported by the ROLE in round N." to its text (*proposed*,
    S732). Nothing is filed until
    the owner confirms in the pane (`run.file`), or, when `file_later` is on
    (S809, adj 808, decided), a wake files every open later finding through
    `run.file`. With the setting off, the owner files them with `ork file RUN N`
    or the run pane. Decided (adj 1320, adj 1324): ork files through the publish step (`internal/engine/publishfeedback.go`, `publishWrite`): in a temporary worktree of the upstream main, ork runs `slicer add TITLE --discovered-from ITEM --key RUN-later-N --render` and `slicer promote ID --file later-N.md` with a Why section made from the finding, both as `writes[]` entries, then commits and pushes one commit and fast-forwards the main checkout. A checkout that is dirty, off `main`, without an upstream, or ahead of it files nothing and shows the reason; a fast-forward warning after a push is kept as the run record's `filing_warning` (the wake's file step has `warning`). The
    key makes a retry return the slice the first call filed; when that slice
    already has its spec, ork skips `promote`. slicer owns the
    record (`docs/boundaries.md`). Proposed (S137): a role supplies
    `Importance: N`, `Urgency: N` and `Effort: N` on indented lines, each
    from 1 to 3. Non-numeric lines with these labels remain prose and do not
    count as proposed scores. ork applies a complete proposal with `slicer set`
    after promotion. A missing proposal leaves the slice unscored. Failed scoring
    keeps the finding retryable.
  The same finding raised again in a later round under the same title is kept
  once. A gate FAIL sends back the gate's report without its owner and later
  findings.
- **gate:** the first line of the report must be exactly `VERDICT: PASS` or
  `VERDICT: FAIL`. On S and M items the gate is the resumed reviewer
  ("lite"). A FAIL is recorded with `slicer note ID --text "Review FAIL:
  ..."` (contract v6). *Proposed* (S204): from v11 the gate's ledger step closes
  with the report's verdict only when the engine accepts the round (owner
  decision 2026-11-07). A round that pauses (a shape problem, an owner
  question, a blocker finding) closes without a verdict, and its rerun is a
  new ledger step that carries the verdict. *Proposed* (S1552; owner approval
  2026-12-07): a clean first round passes the gate in code with no model call
  (`internal/engine/gateincode.go`, `cleanFirstRound`;
  `internal/engine/gateincode.go`, `passGateInCode`), under the
  conditions of S1552, and only when the vendor `claude` reviewed it (adj
  1476); any other vendor, `claude-local` included, gets the model gate. The
  in-code pass is recorded as a gate round of vendor `ork` and model
  `in-code` with `gate_in_code` on the card. A fix-round gate stays a model
  call. It runs first on the rows that `Fix-round gate row (rNN)` rules name,
  then on the Gate rows (adj 1052, adj 1062)
  (`internal/engine/round.go`, `gateEntries`). A named row is in no other
  reviewer or gate chain. A fix-round gate picks its row from the gate records
  of fix rounds only, and a launch override of the reviewer removes the named
  rows (adj 1075). *Proposed:* the rule's wording and the lineup key `gate-fix`.
  *Proposed* (S332; adj 404, `gate.changelog-entry`, under adj 280): ork, not
  the gate role, checks the slice's changelog entry. After the slice checks
  are green and before the gate role runs, ork reads the worktree's
  `slicer config --json` (`Engine.changelogEntry`). The project uses entry
  files when `changelog_path` is non-empty; the entry is then
  `changelog_entries_dir/ITEM.md` (`landed-changed/ITEM.md` when the key is
  absent). A missing key reads as off, so a slicer older than 1.22 skips the
  check. With the project on and no regular file at that path, ork writes
  `changelog-entry-ROUND.md` (`VERDICT: FAIL`, the missing path and the
  `slicer changelog add ITEM --text '...'` command, with the reminder to
  single-quote the text, because a backtick inside double quotes is command
  substitution and the command is denied) and sends it to the
  implementer as `fail` feedback (`## Gate FAIL`). No gate role runs, no
  `slicer note` is written and `fails` is not counted. The round limit applies
  as for any red round. A failed config read pauses the run in `gate` (pending
  kind `error`) with a reason that starts `changelog entry check: `. The
  item's own entry file is added to the Files list for the `Out of scope
  files` section, so it is never flagged there. In a project in a repository subfolder, the Files paths and the entry are joined to the project prefix first, because git status paths are relative to the repository (`internal/engine/filescope.go`, `scopeSection`). *Proposed* (S1975): the project's own `.slicer/` folder under that prefix is exempt there too. *Proposed* (S1553): while the
  entry is missing, each implementer brief of a first or fix round has a
  Changelog entry section that names the path and the `slicer changelog add`
  command (`internal/engine/changelog.go`, `changelogSection`). A failed config
  read leaves the section out.
  *Proposed* (S331; owner decision 2026-11-11, adj 281,
  `landing.auto-approve`): a gate PASS does not wait for `ork approve` when
  the run qualifies. After the card is built (`engine.autoLandReady`), the
  engine approves the run itself when the project has not opted out
  (`auto_land` false; absent means on), the run's `stop_after` is not
  `commit`, the card read the slice's human checks, the latest check in
  `checks[]` is green and no owner finding in `findings[]` is open (an
  answered one is not, unless it picked a change option that no fix round has
  taken, S1881). It marks each open human check `later`, then runs the
  same step as `Engine.Approve` (`accept`: the checks note, the approval
  record, state `finish`), and the state machine goes on to the finish step,
  the commit and the landing in the same call. Any other run rests in
  `awaiting-approval` as before. A failed approval step (the slicer note, say)
  leaves the run in `awaiting-approval` with the reason
  `automatic approval failed: ...`; `ork approve` then works as before. An
  approval by `ork approve` and an automatic one are the same record
  (`approvals[]`, `what` `slice`). adj 162 (`landing.in-ork`) is unchanged:
  ork still lands; only who approves differs.
  *Proposed* (S50): the gate brief warns about changed paths from `git status`
  in the worktree that fall outside the item's Files paths from
  `slicer show --json` `paths` (slicer s395). An entry covers itself and
  paths under it; `.slicer/` is exempt. An empty Files paths list or a failed
  read adds no section. The gate decides whether each file is needed; this
  warning alone does not fail the gate (`engine.files-scope`, adj 119).

  *Proposed* (S696): a listed path whose content equals the same path at the
  tip of the main checkout's branch is marked `(identical to BASE)`, with BASE
  that branch's name. It stays listed, and an unreadable comparison leaves it
  plain.

  *Proposed:* the check reads `git status`, so after the slice commit (a
  landing fix round, S119) it sees only that round's uncommitted edits
  (adj 438).
  Nothing from this check is recorded in `run.json`.
- **commit:** ork commits in the worktree with the first double-quoted title
  from the slice's Git section. With no quoted title, including an empty or
  missing Git section, it falls back to `ID: slice title` from `slicer show`
  (S139; adj 485, `git.commit-title`). An explicit empty quoted title pauses
  at the commit step.
  There is no AI attribution, and roles never commit
  (`git.commit`). The finish step precedes this commit (adj #81).
  The per-run `stop_after` input (*proposed*, S177) is `land` by default or
  `commit`. With `commit`, this step ends in `committed`, clears `pending`,
  leaves `landed_at` unset and keeps the worktree and branch. The ledger has
  already ended with outcome `pass`. No landing, push or cleanup follows;
  the owner uses the Ready row's slicer land commands. The finish step still
  follows slicer's `implement_finish`; there is no separate handoff stop point.
- **Finish step:** run per the project's `implement_finish` setting (`done`
  or `handoff`), after PASS and owner approval, before the commit.
- **land** (S119, adj #162 `landing.in-ork`, which supersedes `landing.v1`):
  the step after the commit when `stop_after` is `land` or absent, all through
  git and slicer, each step logged in
  `writes[]`. One landing per project runs at a time: the engines of a project
  share a lock (`engine.Landings`), and the next landing waits, then reads the
  base branch the first one moved. Landings also share a per-repository file
  lock with the run-start tracking commit: `ork-main.lock` in the git common
  directory (`git rev-parse --git-common-dir`). The lock covers all of landing
  and the run-start tracking commit; a run waits for it. `ork tracking commit`
  does not take it. A fast-forward or run-start tracking commit that fails
  because main moved is retried once, then pauses if it fails again (adj 601,
  605, 606). The base branch is the branch the main checkout is on. Each step
  reads git first, so a retry after a pause continues where the landing
  stopped.
  *Proposed (S217):* before approval, the run pane asks `run.landcheck` on
  open and each refresh. This separate read opens the stored record without
  taking a run lock or running git inside a snapshot. Other states and a
  `stop_after` of `commit` return an empty result without git. Unknown runs
  are `not_found`. The check uses the landing's main-status parser and
  tracking-file exclusions below, but the slice changed set includes its
  uncommitted work: `merge-base BASE HEAD`, then
  `diff --name-only -z --no-renames --no-relative MERGE_BASE` plus untracked
  worktree paths from `ls-files --others --exclude-standard -z --full-name`.
  Blockers are sorted unique exact path overlaps, excluding this project's
  tracking files (including for a project below the repository root).
  Both names of a main-checkout rename count; directory-versus-file clashes
  are not detected. `reason` carries the landing's detached-main or
  main-on-slice-branch reason. Other git read failures set `error` and no
  warning; the TUI hides them. Every git call uses the usual 30-second read
  timeout. Nothing is persisted or written by the check. It is advisory:
  approval and the landing's own checks remain unchanged.
  *Proposed (S254):* before step 1, ork looks at the main checkout. It
  takes the paths that are uncommitted there (tracked or staged changes,
  untracked files, both sides of a rename) and the paths the slice branch
  changes since it left the base branch (`git diff --name-only
  BASE...BRANCH`), and keeps the paths in both: those are the paths the
  fast-forward would write, and the only ones git refuses on. Uncommitted
  files the slice does not change are left alone (the `ID done` commit after
  `slicer land`, step 3, still commits any `.slicer` change). The project's tracking
  files are the paths under the project's folder in the repository
  (`git rev-parse --show-prefix`; a project can be a subdirectory) that are
  in `.slicer/`, except `.slicer/config.json` and `.slicer/relay-roles.json`,
  because a matrix or config edit can be a deliberate uncommitted owner
  edit. A sibling project's `.slicer` is not this landing's.
  - If any overlapping path is not a tracking file, the run pauses
    (`paused`, pending kind `error`, state `land`) before the merge-in and the
    re-check, with one line: `landing stopped: uncommitted changes in P to
    files the slice changes: F1, F2 +N more; commit or stash them` (at most
    five names). ork commits nothing, and never stashes, checks out or resets
    in the main checkout. `ork retry` goes on after the owner commits or
    removes the files.
  - If an overlapping tracking path is another item's slice JSON
    (`.slicer/slices/ID.json` or `.slicer/slices/done/ID.json`) or render
    (`.slicer/render/slices/ID.md`), the landing pauses and commits nothing
    (adj 483, `landing.tracking-commit-scope`, narrows adj 193). Its one-line
    reason names at most five such files, then `+N more`, and says to commit
    them with `ork tracking commit` or discard them, then `ork retry`.
    The same rule applies to edits made during the re-check. *Proposed
    (S717, adj 746, adj 747):* before this pause the landing releases the
    main lock `ork-main.lock`, waits 5 seconds and reads the main checkout
    again, up to 3 times (each of the two checks has its own budget), and
    pauses only if another item's files are still dirty. ork still commits
    none of them (adj 483). *Proposed (S806):* for those waits it releases
    its in-process slot as well as `ork-main.lock`, so the other item's
    landing can commit its own tracking files, and this landing takes the
    slot back before it reads again. A canceled wait ends the landing
    without a pause. A dirty file that is not a tracking file pauses at once.
  - If every overlapping path is the item's own or a shared tracking file,
    ork commits them on the
    base branch as `Tracking edits on main before landing ID`, by name
    (`git add -A -- PATHS`, `git commit -m MSG -- PATHS`, never a pathspec of
    `.`, so staged files stay staged). *Proposed (S454):* when the commit
    includes `.slicer/index.json`, it also includes each listed item's
    untracked slice JSON and render when `has_slice` is true, using the same
    selection as the start-time tracking commit. *Proposed (S911):* when the
    commit includes `.slicer/index.json`, it also includes the slice-file
    move and the render of each item that moved between `.slicer/slices/`
    and `retired/` or `done/` (both slice files dirty), with the same rule as
    the start commit (S543), so the committed index never lists a retired or
    done item whose file is still in the active folder. Unlisted untracked files
    stay untracked. A list or untracked-file read error pauses before staging.
    The base moved, so step 1 merges it in
    with slicer's merge drivers and re-checks. The commit is silent: it shows
    in `git log` and the run's `writes[]`. Pathspecs are literal
    (`:(literal)PATH`), so a name with a glob character takes no other file
    along; only paths that still exist are added (a deletion the owner staged
    is recorded by the commit alone). A failed add or commit pauses with one
    line that starts `git add: ` or `git commit: `; a failed commit after a
    good add ends `; ork staged PATHS` (at most five names), because the files
    stay staged. File names in these reasons have control characters and
    terminal escape sequences dropped. The diff is read with `--no-relative`,
    so a `diff.relative` setting cannot switch the check off.
  The same check runs again right before the fast-forward, for an edit made
  during the merge-in or the re-check. A tracking-only overlap there is
  committed and the landing goes back to step 1 once; any other overlap, or a
  second one, pauses as above. *Proposed (S377):* the base can also move by a
  commit while the checkout is clean: another writer during the landing, or
  ork's own tracking commit on a retry that still has the earlier merge open
  (that commit runs before the open merge is settled, so the settlement does
  not contain it). When the base tip is not in the slice branch after the
  merge-in, the landing merges it in once more and then fast-forwards. A base
  that moves again is not merged a third time; the fast-forward runs and a
  failure pauses with the same one line as any other failed fast-forward,
  `git merge --ff-only BRANCH: `. A failed read (`git status: `, `git diff: `,
  `git rev-parse: `) pauses with one line. When the slice branch is already
  in the base branch (a retry after the fast-forward), none of this runs.
  1. If the base branch moved (its tip is not in the slice branch), `git -C W
     merge -m "Merge BASE into BRANCH" BASE` in the worktree, then `slicer
     render`, a commit of what render rewrote, and a re-run of the project
     check command (never `round_check_command`, S285) and `slicer check`.
     With no move, none of this runs. *Proposed (S1647):* a clean merge that
     is not a fast-forward runs with `--no-commit`, ork runs `slicer render`
     and commits both as `Merge BASE into BRANCH`, so no separate render
     commit follows. A fast-forward and a conflicted merge keep the separate
     `Render after merging` commit. The
     run record's `land_recheck` is set before the merge and cleared by a
     green re-check (or by the hand-off to the fix round). A retry with it set
     merges the base if it is not in yet (a crash between marker and merge),
     then renders and re-checks, and never fast-forwards a tree that was not
     checked. S910 (adj 890): when the re-check has slicer check problems,
     with no stale or orphan renders or stale sync, ork runs slicer check
     once more in a throwaway detached checkout of the merged base commit
     (under the run directory's `tmp/`, removed after). Problems slicer
     reports there too are base-red: ork logs them and records them in
     `checks[].base_red_problems` and `base_red_commit`. When nothing else
     is red, ork pauses with `land paused: base-red:` instead of the fix
     round. ork does not edit tracking files; the owner fixes the base and
     runs `ork retry`. A base check that cannot run changes nothing.
     *Proposed (S332, adj 403):* the changelog resolver that follows
     is the fallback for a project whose slicer config has `changelog_path`
     empty; a project that keeps entries in `landed-changed/` has no shared
     bullet list to conflict on. *Proposed (S180):* if the root `CHANGELOG.md` conflicts (even
     when other files do) and all three index stages exist, ork merges
     complete Unreleased entries in Go. The prefix and release suffix must
     stay unchanged; both sides must retain the original entries unchanged and
     in order. The result puts branch additions first, then base-branch
     additions, then the original entries. *Proposed (S327):* a `- ` line
     always starts an entry, with or without a blank line before it, so a
     compact body (no blank lines between entries, as at the top of ork's own
     `CHANGELOG.md`) is accepted as well as a blank-separated one or a mix. The
     original entries keep their separators and the text after the last entry
     byte for byte, and the body must end the same way on every side. The new
     entries are joined to each other and to the first original entry with the
     first separator at the top of the base's Unreleased (a blank line when no
     body has two entries; a side's separator is used only when the base has
     none). Identical additions appear once; every entry must survive
     exactly once. ork stages the result (`git add -- CHANGELOG.md`); the
     merge commit follows below. This resolution is silent.
     *Proposed (S238):* ork, not a role, settles a conflicted merge. After the
     changelog step it commits the merge as `Merge BASE into BRANCH` when no
     unmerged file is left. Otherwise it pauses the run (`paused`, pending
     kind `error`, state `land`) with a one-line reason that names up to five
     files and `+N more`, the worktree and "then retry; ork commits the
     merge". The reason does not name the command or the run: `ork status`
     and `ork show` add `next: ork retry RUN` (S252). The generic reason also
     says that a file resolved by deleting it needs `git rm FILE`, since a
     deleted but still unmerged file stays unmerged. `ork retry` and `t`
     work. The files are the owner's, as the relay contract says
     (`slicer ai relay`, Land). When every remaining conflict is under this
     project's `.slicer/slices/` (including its repository prefix for a
     project in a subdirectory), the reason names them as slicer tracking
     files changed on both sides (S289, adj 292). It gives shell-quoted
     `git -C WORKTREE show :2:FILE` (branch) and `:3:FILE` (base) commands
     for each named file, says to keep both changes and remove the markers,
     then retry; no `git add` is needed. Mixed conflicts retain
     the generic reason. ork does not pick a side.
     *Proposed (S334, adj 303 and 304):* when the only unmerged path is the
     item's own `.slicer/slices/ID.json`, deleted by the branch (git's stage 2
     is missing: the branch ran `slicer done`, which moves the file to
     `.slicer/slices/done/ID.json`) and edited on the base, ork three-way
     merges the base's change into the branch's `done/` copy
     (`git merge-file`, the merge base as ancestor). A clean merge stages the
     copy and removes the old path, and the landing goes on to render with no
     pause. A conflict leaves markers in the `done/` copy and pauses with the
     tracking reason above, naming the `done/` file, with `git show
     HEAD:DONE_FILE` for the branch and `git show :3:OLD_FILE` for the base.
     On a conflict ork also removes the old path's working file, so a retry
     sees it absent. On `ork retry`, the item's unmerged old path that is
     absent from the worktree is staged as deleted (`git rm --cached`) only
     when git marks it deleted on one side (deleted by us: stages 1 and 3;
     deleted by them: stages 1 and 2) and the item's `done/` copy exists and
     holds no markers, so no `git rm` is needed. A path both sides modified
     (stages 1, 2 and 3) is no deletion; any other absent unmerged path stays
     unmerged. *Proposed (S1640):* the base side is handled the same way. The
     landing's tracking commit takes the item's `done/` copy with its deleted
     slice JSON when the owner moved the file by hand in the main checkout. A
     slice JSON deleted by the base (git's stage 3 is missing), with the
     `done/` copy merged in from the base, gets the branch's edit merged into
     that copy (`git merge-file`, the merge base as ancestor). A conflict
     pauses naming the `done/` file, with `git show :2:OLD_FILE` for the
     branch and `git show MERGE_HEAD:DONE_FILE` for the base; on `ork retry`
     the copy is staged with the deletion. A modify/delete of any other file,
     or of the item's slice JSON with no `done/` copy in the worktree, has no
     markers: its pause says how to keep either side (`git rm -q --cached
     FILE` or `git add FILE`; for the slice JSON `git rm -q FILE`, since a
     file left in the worktree is staged again by the landing) and adds no
     merge driver note.

     S716 (adj 853): on a fresh landing merge, before pausing, ork runs
     `git merge-file --diff3` on the three index stages of each unmerged file
     with all three stages, except `CHANGELOG.md` and files under the
     project's `.slicer/` or `decisions/`. When every conflict hunk has an
     empty merge-base section (both sides only inserted), ork writes the
     branch's lines then the base branch's lines in each hunk, stages the
     file and records its path in the run record (`kept_insertions`). The
     merge commit message adds `ork kept both insertions (branch first) in
     FILES`. Any hunk that changes a base line leaves the whole file to the
     owner as above. For a `.go` file ork first parses the joined text,
     and when it does not parse it leaves the whole file to the owner as
     above. A retry after the owner worked on the tree does not
     run this resolver. The post-merge render and checks catch a result
     that does not build.

     When a conflicted path is under `.slicer/`
     and a slicer driver named in `.slicer/.gitattributes` is missing from git
     config,
     the reason adds: "slicer merge drivers are not configured in this clone;
     run slicer setup-git and the lines it prints, then git -C WORKTREE merge
     --abort and retry" (S328, adj 288; S252). WORKTREE is the shell-quoted
     worktree path.
     The check is advisory and does not block starting runs.
     No role resolves them: roles do not commit
     (`git.commit`) and the default implementer allowlist has no `git add` or
     `git commit`. The conflict is left in the worktree; ork never runs `git
     merge --abort` or `git reset`. On `ork retry` with the merge still open
     (`MERGE_HEAD` set), ork does not merge again: it tries the
     changelog step again if `CHANGELOG.md` still has markers, stages each
     unmerged file that exists and holds no conflict markers (`     `>>>>>>> ` lines), by name and never with `git add -A`, pauses again if
     any file is left, and otherwise commits the merge, renders, commits what render
     rewrote and re-checks as above. A file that git left unmerged without
     markers (a binary file, a modify/delete) is staged only on a retry, never
     right after `git merge` stops. If the owner committed the merge, ork
     skips the merge and goes on to render and re-check; if the owner aborted
     it, ork merges again and pauses again. A failed merge commit pauses with
     git's message.
  2. When `contract_probe` is set (S353; adj 484, `land.contract-bump-guard`),
     run it in the worktree after the merge-in re-check and before the
     fast-forward. Use the check runner and `check_minutes` limit (10 minutes
     when unset). The first output line must be `Contract: relay vN` accepted
     by `roles.CheckContractLine`. A refused version pauses with the version,
     accepted set and advice to land after an ork that accepts that version.
     A command error, failed exit, timeout or missing contract line also
     pauses with `PendingError` in land. No fast-forward occurs and no
     `LandFixes` is spent; `ork retry` runs the probe again. With no probe,
     landing proceeds as before. The command must only read the worktree.
     Then `git -C P merge --ff-only BRANCH` in the main checkout. A failure (a
     file written in the main checkout after the second check, say) pauses
     the slice with the git message folded onto one line (*proposed*,
     S254); `t` retries.
  3. `slicer land ID --branch BRANCH --note "Landed BRANCH"` in the main
     checkout (it needs the branch merged, so it follows the fast-forward). In
     `handoff` mode it marks the item done there, and ork commits the `.slicer`
     change as `ID done` (`git commit -- .slicer`, so files the owner staged
     stay out of it); in `done` mode there is nothing to commit.
     *Proposed (S331, adj 281):* the same step adds the run's human checks to
     `human-checks-todo.md` at the project root: the checks of the approval
     card that are marked `later` (a ticked or an open one is left out), each
     as `- [ ] TEXT` under `## ID (run RUN, DATE)`, with a leading
     `deferred to land: ` written as `[AFTER LAND] `. DATE is the landing's
     date. A missing file is created with its header; an existing file keeps
     its text byte for byte and only gets the section appended (after a
     newline when its last line has none). A run that already has its section
     there adds nothing, so a retried landing appends once. The file is
     committed with the `.slicer` change in one commit by path
     (`git commit -m "ID done" -- .slicer human-checks-todo.md`), or alone as
     `ID human checks` when `.slicer` has nothing to commit. A run with no
     check marked `later` touches no file. A failure writing or committing the
     file pauses the landing like the other steps.
  4. `git -C P push` when the project's `push` setting is on (off by default;
     ork writes it only when the owner runs
     `ork projects set NAME --push on|off`). A failed push pauses the slice; the branch is on the
     base branch already, and a retry pushes again. *Proposed (S1989):* when
     origin refused the push because its base moved, ork runs `git -C P fetch`,
     reads the upstream of the base branch and, when that upstream is not in the
     base yet, merges it into the slice branch in the worktree and renders and
     re-checks the merge the way step 1 does for a moved base, fast-forwards the
     base branch and pushes again, once per landing attempt. It pauses only on a
     merge conflict in that merge, a red re-check (the owner fixes it in the
     worktree, commits and runs `ork retry`; no fix round starts), or another
     failed step. A refusal with no new upstream, or a failed fetch, pauses with
     `git push: ` as before. After a push ork made, the
     daemon watches the commit's CI runs with `gh run list` for up to 30 minutes
     in the background, and files each failed run as an item keyed `ci-RUNID` in
     the pushed project, with the failing lines of `gh run view RUNID --log-failed`
     in a note (S1900, Jon 2026-12-15). Without `gh` on PATH it files nothing.
     A push starts a watch only when it moved origin's branch and the pushed
     commits change a file outside `.slicer/`, so an autopilot wake with nothing
     new to push starts none. A commit gets one watch per project.
  5. Cleanup, as the owner's approval confirmed it: `git -C P worktree remove
     W`, then `git -C P branch -d BRANCH`. Never `--force` or `-D`. A cleanup
     that fails leaves the run `committed` with the reason; the merged-branch
     cleanup key (`git.cleanup-key`) then works as before.
  *Proposed (S180, S238):* an unavailable changelog stage, a failed
  changelog resolution, an edited or ambiguous entry or a changed prefix or
  suffix leaves `CHANGELOG.md` conflicted like any other file: the run pauses
  as in step 1 and the reason adds why ork could not merge it. A failed stat,
  file write or stage-add makes a best-effort attempt to restore the conflict
  markers. A red re-check after the merge (for example goldens another slice
  changed on the base branch) goes to one implementer fix round
  (`feedback.kind` `land`) with the red output as the brief. S910 (adj 890):
  problems that are base-red are named first in that brief as not the slice's.
  For a red project
  check, the brief (and `land-N.md`) first names the files the slice changes
  against the merge base, up to 30 and then a count of the rest, and says what
  to do with a failing test in a package those files do not reach, directly or
  by import: say so in the report and leave it alone when it passes alone
  (S778). The line is advice; ork does not judge package reach there, and an
  unreadable diff leaves the brief as it was. A red slice check gets no such
  line, and *proposed* (S1516) its brief puts the failing test lines first.
  The reruns of S239, S701 and S746 are unchanged. The role does not
  commit: ork commits its change at the next approval. Then the checks, the
  gate and a new approval follow. `land_fixes` counts that round only, and
  `ork status` says the approval is a repeat (`again: the landing was blocked
  and its fix round is done`). If the second re-check is red, the slice stops
  with `land blocked: checks red after merging BASE; ork retry RUN re-lands with one more fix round`,
  in Needs you, with the worktree and the branch kept.
  `ork retry RUN` on that stopped run re-enters landing and sets `land_fixes`
  back to 0, so the next red re-check gets one implementer fix round again
  (land.retry-relands, adj 458). `ork retry RUN --rounds N` is refused: landing
  gets one fix round. A committed run that stopped in any other state, or whose
  worktree or branch is gone, stays refused (land.retry-scope, adj 459).
  `ork run` and `ork wave start` do not resume it.

*Proposed (S263):* merge detection (`docs/state.md`) prints a given run's
error once, not on every HEAD change. A committed run whose worktree path and
branch are gone and whose work is not in HEAD is marked cleaned with a
`cleaned_reason`, and is then no longer checked; git is only read for it.

### Engine (S04)

`internal/engine` runs one slice through these states against a `Runner`
(`plan.s04-cut`). The real Claude adapter is S16 and the owner surface is
S17; S04 is tested with a fake runner, fake `slicer`, `adj` and `git`
(`internal/clitest`) and a fake clock.

- **Runner.** One call runs one role round to its end. The request carries
  role, round, vendor, model, effort, brief, worktree, report path, the
  allowlist or the read-only flag, the session to resume, and an `OnStart`
  callback that gives the process group id. The Claude adapter
  calls `Spec.OnStart` after a successful `cmd.Start` and before `cmd.Wait`
  (adj #85, `engine.adapter-start`); S17 glue forwards `Request.OnStart`.
  The optional vendor-neutral `OnEvent func()` callback counts each stream
  event. Claude and Codex adapters forward their event callbacks to it.
  The result carries the exit
  class (`ok`, `rate_limited`, `auth`, `error`, `connection`, `unclassified`), the session, the final
  text, tokens, cost and the permission denials. A runner error counts as an
  exit of class `error`. Auth and unclassified exits stop the slice with
  the reason even when a next lineup entry exists.
- **Role activity (S07).** The engine keeps a ring of ten 30-second buckets
  for each current role attempt, with its own mutex because `Run` holds the
  engine mutex. Every role attempt starts empty. The daemon reads the series
  against its own clock at snapshot time, oldest first, on wall-clock bucket
  boundaries. The proposed optional `engine_runs[].activity` display field
  carries ten counts summed across active roles and is omitted otherwise. Live
  token counts are summed too; non-empty live text is joined with a newline
  between roles, in role-name order. Ending one parallel role leaves the
  sibling's activity intact. Restarts and
  source-less ledger runs have no series. Activity stays in daemon memory;
  it is not in `run.json` and adds no state-file field.
- **States.** `queued` (waits for a slot; `Dequeue` moves it to `setup`), `setup`, `implement`, `checks`, `review`, `architect`, `gate`,
  `awaiting-approval`, `finish`, `commit`, `land`, `committed`, plus the two rests
  `paused` and `stopped`. The owner moves a slice with `Approve`, `Reject`,
  `Fix`, `Answer`, `Retry` and `Stop`.
- **Setup order.** Add `.worktrees/` to `info/exclude` if missing, then
  `git -C P worktree add <worktree> -b <branch>` with the registry's
  patterns (default `.worktrees/{id}` and `{id}`), then, for a new worktree, `slicer render` in the project's folder (S2077), then `slicer relay-run
  begin`, then the orchestrator step. An interrupted setup can reuse an existing worktree
  when its checkout root, branch and common Git repository match the run.

  *Proposed (S1021):* when the worktree existed before setup ran (a run that
  was stopped and dismissed left it), setup fast-forwards its branch to the
  base branch with `git merge --ff-only` before the ledger run begins, as
  `ork retry --merge-main` does (adj 738), so roles read the current spec.
  If git refuses, setup pauses with git's text and says to merge by hand or
  remove the worktree, then `ork retry`; *proposed (S1239):* when uncommitted
  changes in the worktree touch files the base's newer commits change, the
  pause instead names those files and says to stash them with `git stash push`
  or discard them with `git restore`, then `ork retry` (*proposed (S1361):*
  never to commit them, since a commit on the branch stops the fast-forward).
  It never merges, stashes or resets for the owner (adj 739). A worktree that
  setup itself creates is not checked, and neither is one of a chain's second
  or later sliver, whose branch holds the chain's own commits and which
  landing merges main into.

  All slicer calls use the worktree as
  `--root`. The ledger is advisory: a failed `relay-run` call is in
  `writes[]` and the relay goes on. *Proposed (S295):* the check command is
  verified after the orchestrator step (see **setup** above); `implement`
  verifies it again before round 1 when no implementer round has run and setup
  did not just do it, that is, when it is entered from a retry of the setup
  pause or from a resume of a stopped run.
- **Ledger.** The orchestrator step is ork's own (agent `ork`, no vendor or
  model). Each role round is a step with `--parent` on it, labelled `ID
  role`, `ID implementer fix round N` or `ID implementer finish step`, and
  its phase is set to `done` or `fail` when the round ends. A stop ends the
  run with outcome `stopped` and `--close-steps fail`; the finish step ends
  it with `pass` and `--close-steps done`. ork's own finish step of a plain v13
  run is no role round and has no step of its own (S384).
- **Checks.** The project's check command runs with `sh -c` in the
  worktree, then `slicer check --json`. Either red sends the implementer
  back, resumed, with the output (last 30 KB) in the brief, and spends no
  review. The output is saved as `checks-<round>.log`. With `slicer_check_command` set (S1197, adj 979), that command also runs in the worktree after `slicer check --json`, and its output is logged beside it for the reviewer and left out of a fix brief; the installed slicer check stays the gate. *Proposed (S285):* with
  `round_check_command` set, the round check runs it, and when it differs from
  the check command a green result is followed by the check command, saved as
  `checks-full-<round>.log`; the landing re-check runs the check command only. *Proposed (S239):* an
  exit failure of the project command is run once more first, and the brief
  starts with the failing tests (see the checks bullet above). *Proposed (S279):*
  `slicer check` problems on other items defer to the landing merge when the
  branch is behind its base (see the checks bullet above). *Proposed (S293,
  adj 211, 212, 213):* the project command runs in the project's own folder
  of the worktree, not at its root. The worktree is a checkout of the whole
  repository, so a project that lives in a subfolder of it (a monorepo, for
  example `libraries/prism-ui`) would otherwise run its command one level too
  high. ork asks git for the folder (`git rev-parse --show-prefix` in the
  project path; empty at the repository root) and joins it to the worktree. This
  holds for the round check, the S239 rerun and the landing re-check
  (`land-checks-<round>.log`). A project at the repository root is unchanged.
  When the folder is not at the root, the check log names it on a line
  `(in libraries/p)` after each `$ COMMAND` line. A folder that is missing in
  the worktree, or a git error, pauses the slice with kind `error` and a
  reason that starts `check directory:`; ork does not fall back to the root.
  `slicer check` still runs at the worktree root. S295 reuses the helper
  (`Engine.CheckDir`). A role's brief names this folder when it is inside the worktree, and the role's session stays at the worktree root, except a Codex reviewer or gate with a temp directory, whose session starts in that directory and whose brief has it begin each worktree command with `cd WORKTREE &&` (S2170, adj 1406; `internal/engine/brief.go`, `BuildBrief`).
- **Review and gate.** The reviewer runs once, fresh and read-only. Findings
  start a fix round. After green checks, or a clean review, the optional
  architect runs before the gate. Its whole report starts another fix round,
  followed by checks. The gate is the resumed reviewer (role `gate`), which
  reviews and gates the fix in one pass (*proposed*, S204: this is relay v11's
  small-fix rule, met; see `slicer ai relay-orchestrator`, Gate, and the table
  in `orchestrator-parity.md`). Without an architect entry, a clean
  review goes straight to the gate. The gate brief includes the latest
  architect report and the latest UI pass report even when the gate resumes a
  session. A gate FAIL is recorded
  with `slicer note ID --text "Review FAIL: ..." --render` and sends the
  implementer back. *Proposed (S1530; adj 1058, adj 1059):* two FAILs on one
  implementer row move the next round to the next cloud row of the lineup
  (`internal/engine/engine.go`, `currentEntry`)
  (`internal/engine/ledger.go`, `nextCloudEntry`), and the second FAIL on the
  last row stops
  the slice. *Proposed:* review findings are the text of sections (A), (B)
  and (D) of the reviewer's report when they are not "nothing". A section is
  "nothing" when its heading line ends in the word or its first non-blank line
  is the word on its own (`nothing`, `Nothing.`, `**none**`) or opens with the
  sentence "nothing." or "none."; prose after it is evidence, and only a
  tagged finding after it counts (adj 406, `review.nothing-section`). A
  sentence that only starts with the word is a finding, and an untagged
  section that does not open with it is a fix finding. In a section whose
  only tags are `[owner]` or `[later]`, an untagged paragraph is evidence
  (adj 1496) and only untagged list items are fix findings. (C) holds
  notes for later, and starts a fix round only through a finding tagged
  `[fix]`. Only fix findings count (finding kinds above). A report without
  sections (A) and (B) is a shape error.
- **Rounds.** `round` counts implementer rounds and names the report
  files (`implementer-2.md`). A repeat of the same role and round uses a
  new path (`implementer-2-attempt-2.md`), preserving the earlier report.
  *Proposed (S294):* after round 3 ends red (checks, review or architect
  findings, or a gate FAIL), the run pauses with pending kind `rounds` and
  preserved feedback. It also pauses immediately when adjacent red checks
  have byte-identical logs and the implementer left the same tracked content
  and untracked names. Missing fingerprints in old records do not prove no
  progress. The reason names the round, failed step and last meaningful line
  from the failing check's output. A failed project command takes precedence
  over slicer output; slicer supplies the line only when it alone fails.
  Blank lines and standalone closing JSON braces/brackets are skipped.
  The reason offers more rounds (2 by default), changing the check, or
  stopping in words. CLI commands appear only in status's trailing
  "; next:" hint, which the TUI pane removes.
  `ork retry RUN [--rounds N]` grants two more implementer rounds by default;
  the durable `round_limit` is the current round plus N. A red result at that
  limit pauses again. Rounds never silently stop a run; the second gate FAIL
  on the last implementer row still stops it (S1530). There is no project or run round-limit setting. The test
  hook `Deps.MaxRounds` overrides only the first pause threshold.
  To change the check, stop the run, set the check (`ork projects set P
  --check CMD`; a stopped run does not block it), then resume the stopped
  run with `ork retry RUN` (S296, below). A committed run that stopped in
  land is not this resume: `ork retry RUN` re-lands it (adj 458, adj 459; see
  the landing steps above) and does not grant implementer rounds. When the
  run is already at the round cap, the retry sets `round_limit` to `round` + 1
  and leaves `round` unchanged, so that one land fix can start. Under the
  cap it does not change `round_limit`.
- **A grant on retry** (S346, *proposed*; adj 479, `run.retry-allow`).
  `ork retry RUN --allow PATTERN` (repeatable) sends `allow` on `run.retry`.
  The CLI and the daemon check each pattern with the registry's rule
  (`registry.ValidatePatterns`: not blank, no NUL byte or newline), and the
  engine checks it again with `RetryOptions.Allow`, before anything changes.
  The engine appends the patterns to `Record.Grants` (deduplicated, in order)
  in the same update that leaves the pause, or that resumes a stopped run
  (including a re-landing), so a refused retry stores nothing. A retry that
  waits for a slot carries `allow` in `resume` and stores it when it starts.
  A project whose implementer is `read-only` refuses the retry with a line
  that says so. `rolePermission` adds the run's grants to the permission of
  the implementer, a lead and a part (a part keeps no slicer write entry,
  a grant included); a read-only role keeps its permission. Each round
  reads the grants from the record, so a started engine needs no new
  registry project, and the registry is never written. This is the path
  past `projects set --allow` while another run is unfinished (adj 279 keeps
  the allowlist in the busy set). `ork show RUN` lists the grants on one line
  (`granted: ...`); `run.show` carries them as `grants`.
- **Resume a stopped run** (S296, *proposed*). `ork retry RUN [--rounds N]`
  also accepts a stopped run that has no commit, did not stop in setup or
  while queued (`stopped_from`), and whose worktree path exists and passes
  the same check as `ensureWorktree` (path, branch and git dir; ork never
  creates the worktree on a resume). Anything else is refused in one line
  of the form `run ID <fact>; <action>`: a committed run that did not stop
  in land, a run stopped during setup, a missing or foreign worktree (the line
  adds `ork dismiss ID to start a new run`), a role still running, another unfinished run of the
  item, or a newer run of the item that uses the same worktree (the older run
  is superseded: its status hint and `run.show` name no retry). A retry note
  is refused for a stopped run. `Engine.CanResume` makes these checks
  without changing anything. The daemon opens the run from the
  store when it holds none (after a restart) and builds the engine again
  from the registry entry as it is at the resume, so a fixed check command
  takes effect. The
  resume clears `dismissed_at`, `reason` and `stopped_from`, grants N
  implementer rounds (2 by default) and begins a new ledger run
  (`relay-run begin`); the stopped run's ledger run stays ended as stopped.
  It re-enters `checks` in the next round number (the earlier check log is
  kept), or `implement` in the same round when no implementer round has run
  (a run stopped from S295's setup pause): implementer round 1 runs first
  with the first-round brief. A stopped run whose `feedback` is set and is
  not of kind `checks` (a reviewer, architect or gate FAIL file, or the
  owner's fix note: S349, owner decision 2026-11-18, adj 481) enters
  `implement` in the next round number with that `feedback` kept, so the
  implementer's fix round carries those findings; the checks run after it.
  A stopped run whose `feedback` is of kind `checks`, or unset, re-enters
  `checks` as before. The resume resets the gate FAIL count (`fails`) to 0
  (adj 482), so a run stopped by its gate FAILs restarts its chain at row 0
  and gets a fix round after the next FAIL. N rounds mean N implementer rounds: entering
  the checks, `round_limit` is the entered round plus N (the entered round is
  not an implementer round); entering implement, round 1 is the first of the
  N, and so is the fix round of a run that holds findings, so `round_limit`
  is N (the first-pause floor of 3 rounds still applies) or the entered
  round plus N minus 1. The start message of `ork run` names the path:
  "re-enters the checks", "starts with an implementer fix round carrying the
  gate's findings" (or the reviewer's, architect's or owner's), or "starts at
  implementer round 1".
  A red result at the limit pauses with kind `rounds` as above. `stop`
  records `stopped_from`: the state the run left, and for a paused run its
  pending step. Resuming bypasses the project and global caps, like every
  owner action (adj 122), and the resumed run counts as unfinished again,
  so `ork projects set` refuses the fields a run reads until it rests.
  *Start on an item with a stopped run (owner decision 2026-11-07, S296
  Q1, option b):* `ork run` and `ork wave start` look at the newest run of
  the item. When it is stopped, not dismissed, resumable by the rules above
  and its worktree is the planned one, ork compares the worktree with the
  last implementer round: the fingerprint of the tracked diff against HEAD
  and the untracked names (the one `roles[].tree_sha256` holds) must equal
  that round's `tree_sha256`. Equal: the start resumes that run with the
  default grant, in the wave of this start (a run started alone gets a wave
  of one), and the reply's `message` says so. The resumed run keeps the
  stopped run's lineup, budgets and stop-after; the confirmed plan's are not
  applied, and the message says so; a start that passes a lineup flag (`--implementer`, `--reviewer`, `--architect`) is refused instead, naming `ork retry RUN --implementer` (for an implementer override alone) and `ork dismiss RUN` (S1922, owner decision 2026-12-15). Different, a role still running, a
  worktree that is not the run's, or no fingerprint to compare (no
  implementer round, or an old record): the start creates a new run at round
  1 in the same worktree, and the `message` says why. A dismissed run is
  never resumed by a start; dismissing is the owner's word that the run is
  done, and `ork retry RUN` still resumes it. With no free slot the start is
  refused, naming the stopped run (`ork retry RUN` gets past the caps, as
  every owner action does), so its work is not restarted behind the owner's
  back. The start fingerprints the tree before it takes the manager lock; under
  the lock it checks that the run it probed is still the newest and has the
  same `updated_at`, and that no finding action holds the run's record, or
  refuses the start with "start again". The reply is not sent until the
  engine applied the resume; a resume the engine refuses after all is
  answered as `refused`, never as resumed.
- **Resume.** A fix round resumes the implementer's latest session and the
  gate resumes the latest gate or reviewer session from the same vendor and
  model. The gate chain is the matrix Gate rows that have an adapter, or the
  reviewer's chain when none do or the launch overrides the reviewer. A gate
  after a fix round can have rows of its own first (see **gate**). An equal
  copy counts as following the reviewer, as does an empty gate lineup. With no gate
  records, the gate starts on the reviewer's current row. Its own records
  take precedence for later attempts. Without a matching session the role
  starts fresh and its brief carries the earlier reports
  (`role.resume`). *Proposed (S256):* a resumed round's brief also has a
  fixed `## Resumed session` section after `## Your files` (see Brief). A
  resumed role keeps its memory of the tree; the section tells it that the
  worktree may have changed and to read it again before it judges. A
  claude-local or codex-local role never resumes (S1244, adj 960; S1634, adj
  1095; narrowing adj 26): see the **Resume.** bullet under Roles.
- **Report checks.** `CheckReport` refuses a gate report whose first line is
  not exactly `VERDICT: PASS` or `VERDICT: FAIL`, an implementer or gate
  report with no `Tests: N passed, M failed` line (the finish step needs
  none), though a Tests line may end in a parenthesized note after the counts;
  the reliance and `Intended red` lines may not. A gate report may instead carry
  `Tests: relied on ork round results` when it ran no tests and relied on
  ork's round check (adj 635, 638). Any report with no `## Owner needed`
  section is refused. All problems are listed. A gate PASS with a nonzero
  failed-test count is also refused. The gate alone may add a line
  `Intended red: N failed` for a run that fails by design: a base-overlay revert,
  a Mutation command or another probe the gate ran on purpose (S868).
  `CheckReport` reads it into `Report.IntendedRed`, adds nothing to the Tests
  counts so a PASS is not refused for it, and ignores the line in any other
  role's report (adj 658).

  A gate whose only test runs are base-overlay runs reports
  `Tests: relied on ork round results` and puts the overlay failures on
  `Intended red: N failed`, never a zero-count Tests line; `CheckReport` is
  unchanged (S740, S755; adj 658).

  A plain relay v13 implementer report also needs exactly one non-empty
  `Outcome:` line with the verified outcome. Split leads, sliver chains,
  lone slivers, v12 runs and finish reports keep their existing shape
  (S384; adj 500, `engine.finish-scope`).
  *Proposed (S275, S287):* a shape error automatically
  retries the same reporting role once in the same round and session. Its brief
  names the shape problems. When the refused report also asks the owner (an
  `## Owner needed` body that does not say none, as S955 reads it, or a line that
  opens an `[owner]` or `[owner blocker]` finding), the brief adds
  one sentence: keep the owner question as it was and fix only the shape. The
  owner then sees one well-formed question after the retry, or a shape pause
  if the retry is also malformed. Implementer (including finish), reviewer, gate,
  architect and UI pass all follow this rule; spec check keeps its own
  retry (S266, below).
  The retry uses no additional implementer round. The run record preserves
  both attempts and the refused report. Status and role rows say "shape retry";
  the first refusal sends no owner notice. A second malformed report pauses
  (kind `shape`) with the automatic marker cleared; `Retry` resumes the role.
  A refused report's question is not recorded; only the retry's is. Normal
  budgets still apply before the automatic attempt. A restart between attempts pauses
  the run (kind `shape`, marker cleared) because nothing relaunches it; `Retry`
  resumes the role with the shape brief. A local vendor's shape retry also gets a
  "Report skeleton" section (*proposed*, S1733), a fill-in report. A lost running process follows normal recovery.
  *Proposed (S298; owner decisions 2026-11-05):* the shape error names what is
  wrong with an `[owner]` finding: a missing `Options:` line, a count of
  options other than 2 to 4, an option numbered out of turn, an option line
  with no `: summary`, a missing `Recommend:` line, a `Recommend:` number out of
  range, or a line in the wrong place, each with the offending line cut to 120
  characters. A finding that has `Options:` and `Recommend:` is never told that
  they are missing. The pause keeps the lines of each finding that failed
  (cut to 2 KiB), and the shape retry's brief carries the error and those
  lines under "Report shape", so a role that cannot resume its session still
  sees them. The run counts the consecutive shape pauses of one role and
  round (`pending.shape_pauses`; the automatic retry is not a pause; a
  round that ends clean, another role or another round starts again at 1).
  The second one is capped: its reason names the refused report file, `ork
  show RUN`, and the ways past, and a plain `ork retry RUN` is refused with one
  line that names `ork show RUN`, `ork retry RUN --accept-shape`, `ork retry RUN
  --again` and `ork stop RUN`. `--again` runs the role once more on purpose; a
  further shape failure pauses capped again. `--accept-shape` is chosen by the
  owner after the cap, never by default: it reads the refused report again,
  keeps each `[owner]` finding that failed on its options as an owner finding
  with its text and no `ask` (an `[owner blocker]` becomes a free-text
  question), runs no role and spends no round, and the run goes on as if
  the role had given that report. Any other shape problem (no `## Owner
  needed` section, no verdict, no Tests line, a malformed Owner needed block, a
  bad Decision key, a finding without a title) is refused with one line
  saying that only an owner finding's missing options can be accepted. A
  reviewer, UI pass or architect round that is accepted opens no ledger step
  (its refused attempt's step already closed). A gate round that is
  accepted opens a new gate step on the lineup row of the refused attempt and
  closes it with the verdict from the report, as any accepted gate round does
  (S204); the refused attempt's step stays closed without one. The reviewer and
  the UI pass share the single pending slot, so each role that does not hold
  it keeps its own count in its newest role record (`shape_retry`), and a pause
  with a higher count takes the slot from a lower one: a capped role always
  holds the slot, and a plain retry is refused while it does.
  *Proposed (S256):* inside `## Owner
  needed`, lines that hold only a code fence (three or more backticks, then
  at most one word such as `text`) are ignored before the strict question
  check, because the role prompt shows its example in a fence.
  Any other extra line inside the question block is still refused, and a
  fence around a whole report is not unwrapped. *Proposed (S955):* every
  `## Owner needed` section is read, to the next `## ` heading, and a trailing
  colon or trailing spaces on the heading are allowed (`internal/engine/report.go`, `ownerBody`).
  From each body ork drops Tests, reliance, Intended red and Outcome lines
  (still read from the whole report), fence-only lines and tool feedback lines,
  including a numbered continuation such as `2. implementer | tool: ...` right
  after a tool feedback line. A body that is then one line saying none (`none`,
  `nothing`, `n/a`, `no owner decision needed` and the like, with list markers,
  emphasis, backticks or a closing period, or `none` then a dash or colon and
  text with no `?`) counts as none. The non-none sections are joined, so no
  question is dropped. S956 (adj 905, `report.owner-free-text`, decided:
  retry-first): an unstructured body that is still not none (no `Question:`,
  `Options:` or `Recommend:` line) is a shape error on the first attempt of a
  role and round, and the automatic retry's brief asks for a `Question:` block
  or none (`internal/engine/round.go`, `judgeReport`). The automatic retry,
  or any attempt after a shape pause, may still give free text: ork then pauses
  with it as a free-text owner question. `--accept-shape` and `CheckReport`
  keep free text as a question.
- **Decision keys.** An Owner needed section may include one line
  `Decision key: area.topic` anywhere in the section. The key must be lowercase
  and dotted; a malformed or repeated key is a `role.report-shape` error.
  The full section and its optional key are stored with the question. A key
  lets the daemon file the owner's answer in adj (S355, below).
- **Tool feedback** (relay v12, `relay.tool-feedback`, adj 325). Any role may
  end its report with up to 3 lines `tool feedback: N. ROLE | tool: slicer|ork|NAME
  | kind: friction|feature|deterministic-check | proposal: TEXT | evidence: TEXT`.
  `evidence` is last and takes the rest of the line. ork removes every line
  that starts with `tool feedback:` from the report before any other check, so
  a line anywhere in the report, a malformed line, a surplus line and `tool
  feedback: none` are never a shape error, a finding or an owner question. The
  well-formed lines (at most 3 per report) go into `tool_feedback` of the run
  record with the reporting role, and the record keeps the first 3 of a run, in
  report order. They are advisory: the gate never decides on them, a fix round
  and the next brief do not carry them, and nothing runs `slicer feedback` for
  them. A spec check has no run, so it keeps none (see **Spec check** below).
  The TUI does not show them; `ork show` does (see **In `ork show`** below).

  *Proposed* (S722; adj 767 `feedback.entry-home`, adj 768
  `feedback.entry-kinds`): `ork ai feedback` prints the one entry that ork,
  slicer and adj share (fields, the three kinds, the key rule and this report
  line), from text embedded in the binary and with no daemon. Every read-only
  Claude role may run that exact command (S2003, adj 1260). The other docs and
  the other tools refer to that command and do not copy its text. The line
  form above does not change.

  *S2098, decided by adj 1315 to 1325:* ork stages each entry in a feedback
  inbox instead of filing it. `engine.StageToolFeedback` (`internal/engine/toolfeedback.go`)
  writes the entry to `feedback-inbox.json` in ork's state directory
  (`internal/feedbackinbox`), under the key and target rules below, and writes
  no slicer item, adj record or repository file. An entry whose title is similar
  to a staged entry of its tool and target project becomes an alias of it, and a dropped entry stays
  dropped when it is staged again. The owner publishes one with `ork feedback
  accept KEY`, which runs `engine.PublishFeedback` (`internal/engine/publishfeedback.go`):
  it needs a clean main checkout on main with an upstream, adds the item in a
  temporary worktree of the upstream main, with the slicer run in the project's
  folder of that worktree, commits `Tool feedback: ID TITLE`
  with no trailer, pushes, and fast-forwards the main checkout. A rejected push
  is tried again, up to 3 times. The key, target and source rules below still
  hold. The filing and ask steps of S387 below are superseded: an arriving entry
  is staged, not filed or asked, and the owner accepts it. A decided record that
  says file is still published on the next fetch (S388, below), through the same
  publish.

  *Proposed (S723; adj 768, 771):* an owner or an orchestrator stages an entry
  outside a run with `ork feedback` (`feedback.file`). The daemon runs the same
  `engine.StageToolFeedback` as for a role: the key, the dedupe, the target, the
  near-duplicate notes and the adj question for a `feature` entry are the ones
  described below. The entry's source (`Role`) is `--by NAME`, which is required
  and has no default (adj 771 `feedback.source`). The source is "a session
  outside a run" and no run record is written; `--item` is the entry's item and
  `--run` only names an ork run in the filed text. Dedupe outside a run comes from
  slicer: `slicer add --key` returns the item that the key already names.

  *Proposed* (S766): an entry filed with `ork feedback` says `NAME filed this
  with ork feedback` in its Why. Its adj question says `Filed by: NAME` and
  `Filed with ork feedback by NAME; code cannot judge its cost.` A slice filed
  on that record's decision also names the filer. A slice filed from a slicer
  feedback log decision names the log; entries from roles keep their wording.

  A repeat of an open tool feedback slice, in other words, is caught before a
  filing or a question (adj 1159, `feedback.dedupe-similar`). Before it files
  or asks, ork lists the target project's slices with `slicer list --all`. An
  open slice of the entry's tool, whose key is that tool's filing key, with a
  title similar by word-set Jaccard 0.5 or more (adj 1224, `feedback.match-bar`),
  takes the entry: ork adds one note on that slice with the kind, role, source,
  project, item, proposal and evidence, and files and asks nothing. The first
  such slice in list order gets the note. A `feature` entry is noted the same
  way and gets no adj question (adj 1225, `feedback.match-feature`). An item
  holding the entry's exact key is no match, so the key of adj 414 still
  decides a repeat in the same words. If the list fails, the entry goes on as
  before S2098 (`internal/engine/toolfeedback.go`, `fileToolFeedback`).

  *Superseded by S2098* (S387, owner decisions of 2026-11-17: adj 410 `feedback.auto-file`,
  411 `feedback.safe-kinds`, 412 `feedback.target`, 413 `feedback.when`, 414
  `feedback.dedupe`; adj 1315 to 1323 supersede adj 410 to 414, per the owner's
  answer of 2026-12-20): before S2098 ork filed
  the entries of a report as it routed the report, with no confirmation. The
  steps below that file or ask are history; the rules they name for the key,
  target and source still hold. The decided-record publish (S388, below) is current.
  - **Key.** Each entry gets `key`, `tool-feedback-SLUG-HASH`: SLUG is the tool
    in lower case with every rune outside `[a-z0-9-]` made `-` and trimmed of `-`
    (`tool` when nothing is left), HASH the first 8 hex digits of the sha256 of the
    slug, the kind and the proposal (lower case, white space folded), joined by NUL.
    The run keeps no second entry with a key it holds, and a skipped repeat does
    not count against the 3.
  - **Safe kinds.** An entry of kind `friction` or `deterministic-check` is
    filed. A `feature` entry is never filed by the run: it is asked in adj
    (see **Ask a feature entry** below).
  - **Target.** The registered project that the tool's slug names, else the run's
    own project. In the run's own project the title is `SLUG: PROPOSAL` unless the
    tool is that project, and `--discovered-from ITEM` is passed; in another
    project no `--discovered-from` is passed (`Client.Add` leaves the flag out
    when it is empty). S1331 (adj 1016, `feedback.unregistered-tool`, which refines
    adj 412 for harness tools): an entry whose tool slug is `bash`, `read`,
    `edit`, `write`, `grep`, `glob`, `adj`, `sandbox` or `allowlist` (a role
    harness tool) is filed in the registered ork project, with the title `SLUG:
    PROPOSAL` and no `--discovered-from`; when ork is the run's own project or is
    not registered, the rule above applies.
  - **Filing.** `slicer add TITLE --key KEY` then `slicer promote` with a Why
    section that names the role, the run, the project, the item and the
    evidence; no scores. A key that slicer already knows, with its spec, returns
    that item and promotes nothing, so the same proposal in a later run files
    nothing new. The entry gets `filed` (the item id) and `filed_at`. The
    writes are logged in `writes[]` like any other slicer write
    (before S2098, `internal/engine/toolfeedback.go`, `fileToolFeedback`). *History (S1644, adj 1110, superseded by adj 1320):* ork first pulled the target project's main checkout fast-forward only and filed anyway when the pull failed; the publish step (S2098) replaced that pull, and a publish that cannot run files nothing.
  - **Possible duplicates** (adj 493 `feedback.near-duplicates`, alongside
    adj 414's exact-key rule). After a safe-kind entry files a new slice, ork
    lists the target project's items and adds one note on the new
    slice: `possible duplicate of ID, ID`. Matches are stored in the entry's
    `near` ids. Titles use word-set Jaccard similarity at or above 0.5:
    lower-case ASCII letters and digits, split at all other runes, dropping
    one-letter words and a fixed short stop-word list. Self, done and retired
    items are excluded; matches keep list order. Exact-key repeats add no
    duplicate note. Wording alone cannot detect every duplicate. A failed list
    or note leaves the slice filed, records `file_error`, and never stops the
    run (adj 413); ork does not retire matches. Done items with a similar title
    get a separate note: `possibly covered by done ID, ID` (adj 647). This uses
    the same Jaccard 0.5 rule and list order, without a landing date. Only done
    items qualify for this note; self and retired items are excluded. These
    matches are not stored in `near`. *Proposed (S765):* done-title matches stay out of `near` and out of the run record (adj 647), and `feedback.file` returns them as `covered`. Both notes are attempted independently;
    a failed note records `file_error`, keeping the first error. Exact-key
    repeats add neither note.
  - **Failure.** Filing is advisory. A failed call is written on the entry as
    `file_error`; it never pauses, fails or stops the run, and a failed entry is
    not filed again by a later repeat in the same run.
  - **Ask a feature entry** (*proposed*, S388; owner decisions of 2026-11-17:
    adj 415 `feedback.question-shape`, 416 `feedback.who-answers`). The target
    is the one above. When it has adj, ork runs `AskRecord` there (`adj check`
    on the key, then `adj ask`) with the key `tool-feedback.SLUG-HASH` (the
    filing key with its first `-` after `tool-feedback` as `.`), the title `Tool
    feedback (feature, SLUG): PROPOSAL` cut to 120 characters, a context whose
    first line is `Proposal: PROPOSAL` followed by the role, run, project, item
    and evidence, the options `file` ("ork files it as a slice in TARGET") and
    `drop` ("not acted on"), `file` recommended ("A role proposed it; code
    cannot judge its cost."), and the item as `--ref` when the target is the
    run's own project. The entry gets `asked`, the adj id. An open record is a
    row in Needs you like any other; no UI changes. A target without adj, or a
    key adj already holds, asks nothing and leaves `file_error` (it names the
    existing record); this never stops the run.
  - **Filing on a decision** (*proposed*, S388; S2175 runs it in the background).
    The daemon's fetcher wrapper, on each fetched `decided` part, starts a
    background job for the project. The job takes the records whose key starts
    with `tool-feedback.` and whose decision is `file`, and that it has not handled
    since it started, and publishes each in that project (S2098): the title is
    the `Proposal:` line, the key `tool-feedback-SLUG-HASH`, and `--discovered-from`
    the first ref when there is one. It goes through `engine.PublishFeedback`, so
    it adds the item and its Why in a temporary worktree of the upstream main and
    pushes one commit, as an accept does (`internal/engine/toolfeedback.go`,
    `FileDecidedToolFeedback`; `internal/daemon/toolfeedback.go`,
    `startToolFeedbackFiling` and `fileDecidedToolFeedback`). The fetch does not
    wait for the job, so `ork status` does not either. A fetch that finds a job
    running for the project starts none, and the next fetch tries again. `drop`
    publishes nothing. A restart sees the record again and publishes nothing new,
    as the key already names its item. A failed publish, such as a failed push, is
    printed and tried again on the next fetch. A checkout that cannot take a write
    (uncommitted changes, not on main, no upstream, a failed fetch, or local commits
    the upstream lacks) ends the job at its first record, with one line, because
    every later record would fail the same way. The daemon's stop cancels the job
    and waits for it. The TUI and `ork
    adj answer` refresh the decided part after they decide; the relay-session
    orchestrator's direct `adj decide` (`--by` the owner, `--why` citing the
    session) is seen on the next scheduled refresh. ork itself never runs `adj
    decide` for these records.

  - **Stage each entry of slicer's feedback log** (*proposed*, S726; adj 778
    `feedback.triage-state`, 779 `feedback.log-scope`, 780
    `feedback.log-triage`; S2098 stages the entries instead of asking them). In
    the same background job of the decided part (S2175), after the filing above,
    the daemon reads the log of the registered project that the slug
    `slicer` names, when it has adj, with `slicer feedback --json --lean`
    (`internal/daemon/feedbacklog.go`, `askSlicerFeedbackLog`); it never reads
    the log file, and other projects' logs are not read (slicer only). An
    entry's proposal is the first non-empty line of its text and the evidence
    is the rest; kind `bug` is `friction`, and `friction`, `feature` and
    `deterministic-check` keep their kind; any other kind, or an empty text, is
    printed and skipped. The filing key is the entry's stored `key` when slicer gives
    one, with the stored `tool` as its tool (S1122, *proposed*); else it is
    `ToolFeedbackKey("slicer", KIND, PROPOSAL)`. The daemon lists the project's
    adj records once and stages, in the feedback inbox, each entry whose ask key
    no record holds (`internal/engine/toolfeedback.go`, `StageFeedbackLog`). An
    open, decided or closed adj record holds the key, and such an entry is not
    staged; its result names the record. Two entries with the same key in one
    pass are staged once, and a mutex makes overlapping passes run one at a
    time. A failed read is printed and the next fetch tries again. Staging asks
    adj nothing and decides nothing. ork never decides these records.

  - **In `ork show`** (*proposed*, S389; owner decision of 2026-11-17: adj 417
    `feedback.scope-extras`, `both`). `run.show` carries `tool_feedback`, a
    list of `{n, role, tool, kind, proposal, staged, filed, asked, error}` (`asked` is
    the adj id, `error` the entry's `file_error`; evidence and key stay in the
    record). `ork show RUN` prints, after the findings, `tool feedback:` and one
    line per entry, `  N ROLE KIND TOOL  PROPOSAL`, then `    staged in the
    feedback inbox` (S2098), `    filed as ID`, `    asked as adj #ID` or `    not
    filed: ERROR` when there is one. A run
    with no entries prints no section and `--json` has no `tool_feedback` key.
  - **Spec check** (*proposed*, S389; adj 417). A spec check has no run record,
    so it keeps no entries. When its report is accepted, ork stages the entries
    through the same `StageToolFeedback` (S2098), with the check's project, no run id,
    and as the item the check's one item (none for a batch of several, so no
    `--discovered-from`). The Why section says `spec check of ITEMS`. The
    results are not stored. A failure changes no verdict and is no error of the
    check. The key is the run's key, so a repeated or retried check files
    nothing new (`internal/engine/speccheck.go`, `runSpecCheckOnce`;
    `TestSpecCheckStagesItsToolFeedback`).

  - **Consolidate** (*proposed*, S1823; owner decisions of 2026-12-12 and
    2026-12-15: adj 1159 `feedback.dedupe-similar`, 1226
    `feedback.consolidate-confirm`, 1227 `feedback.consolidate-match`, 1228
    `feedback.consolidate-keeper`, 1230 `feedback.consolidate-group`).
    `feedback.consolidate` lists the likely duplicate open tool-feedback slices
    of a project, one group per proposed keeper, and writes nothing. Two open
    slices of one tool are likely duplicates when their keys are tool-feedback
    keys of that tool and their titles pass the word-set Jaccard index of 0.5
    or more, or the near-title rule of adj 920. The keeper is the slice with the
    most notes, then the lowest number. Slices are taken in keeper order, and
    each one still ungrouped takes the ungrouped slices that match it directly,
    with no chaining (`internal/engine/toolfeedback.go`, `ConsolidateGroups`).
    With `apply` set to a keeper, the daemon retires that group's duplicates
    through slicer, one at a time, each with the reason `duplicate of KEEPER
    (ork feedback consolidate)`, then writes one note on the keeper that lists
    each retired ID and title. It stops at the first failed retire and notes the
    keeper for the duplicates already retired
    (`internal/engine/toolfeedback.go`, `ApplyFeedbackGroup`).

- **Structured questions** (`ui.structured-questions`, adj #168). Roles write
  this block under `## Owner needed`, with 2 to 4 options, distinct labels,
  consecutive numbers starting at 1, and a recommendation naming an option:

  ```text
  Question: ONE LINE TITLE
  Options:
  1. [change] LABEL: summary
  2. [keep] LABEL: summary
  Recommend: 1 - one-line reasoning
  Decision key: area.topic
  ```

  The tag after an option's number says whether picking it asks for a change in
  the slice (S1881, adj 1169). The label and summary leave the tag out, an
  untagged option is a keep option, and any other bracketed word there is a
  shape error. An owner finding answered with a change option (its number, or
  its label with or without the summary) starts a fix round before the run
  lands, with the answer as its note (`internal/engine/approval.go`,
  `changeAnswer`). While no fix round has taken such an answer the run does not
  auto-land, and at the round limit it stays at approval with
  `owner change answer not applied: round limit reached`.

  A role marks a question routine by writing `Routine: yes` alone on a line in
  the block (adj 1270). ork takes that line out of the block and sets `routine`
  on the question. With the project's `auto_answer` setting on, ork answers a
  marked question whose recommended option is a keep option, and that has no
  decision key, with that option as `N - LABEL`. The answer is recorded with
  `answered_by` `ork`, and a pausing question resumes its role at once. A marked
  finding answered this way starts no fix round. A marked question with a change
  recommendation or a decision key goes to the owner, and so does a second marked
  question from the same role in the same round. While a role runs, `ork answer`
  refuses an answer to such a routine question, because ork answers it when that
  role ends, and `ork status` and `run.show` say ork answers it then, in place of an
  answer command; an answer queued while a role runs is applied only while the
  question it was given for still pauses the run.

  With the project's `auto_answer_routine` setting on (S2142; adj 1410), ork
  answers a marked question with any recommended option, keyed or not, when its
  decision key is not in a major area: stack, release, scope, boundary, vendor or
  launch (`internal/engine/routine.go`, `routineMajorAreas`; adj 1460). A keyed answer is asked and decided in
  adj as `ork-autopilot`, and its rationale cites the owner's standing delegation
  (adj 1456). A keyless answer is kept in the run record only. When adj does not
  take a keyed answer (`file_answers` off, or the key already decided, open or
  closed, or the adj call fails), ork clears the mark on the pause, so the
  question waits for the owner and `ork status` shows it as the owner's. A finding
  answered with a change option gets a fix round, and a keyed finding that adj does
  not take stays unanswered for the owner. While the setting is on, every role brief
  and the spec-draft brief carry a Routine questions section, which tells the role to
  mark each non-major question (`internal/engine/routine.go`, `routineSection`).

  The dash in `Recommend: N - reason` may be an ASCII hyphen, an en dash or an
  em dash (S132, *proposed*); a role that writes `Recommend: 2 – reason` is not
  a shape error. The prompts keep teaching the hyphen, and `Recommend: 1 -- r`
  and `Recommend: 1 r` stay shape errors.

  Free context lines may precede `Question:`. They stay in the raw question
  text and the pane shows them above the options. From `Question:` onward,
  the block is read as an owner finding's body is (S288, owner decision
  2026-11-07, *proposed*): one leading `- `, `* ` or `+ ` marker is stripped
  from `Options:`, the option lines and `Recommend:`, and any other line
  inside or after the block is context. The question text of the pause (and
  of `questions[]`) then holds the leading context, that context, and the
  block, in that order, so the pane shows the context above the options.
  A `Decision key:` line behind a list marker and an option line after
  `Recommend:` are also shape errors. A line between two numbered options, a numbered line that is not a valid
  option, a repeated or misplaced `Options:` or `Recommend:`, and a missing
  or malformed `Options:` or `Recommend:` are a shape error. This leniency
  never applies to the `VERDICT:` first line. The optional decision key line
  remains allowed anywhere in the section.

  The decision key is optional. Title, labels, summaries and reasoning must
  be non-empty and each fits on one line. A malformed structured block is a
  report shape error. Free text still pauses for an answer after one shape
  retry (S956). The raw section stays in `Question`; the parsed `Ask`
  accompanies it in pending state and question history. Adj uses the structured
  title when filing.
- **Owner questions.** A non-empty `## Owner needed` pauses the slice (kind
  `question`) and is recorded in `questions[]`. `Answer` resumes the same
  role with the question and the answer. The pending answer stays in the
  run record until the resumed role ends, so recovery can put it in the
  next brief after a crash. Answer filing is S28; when it
  files, `adj ask` runs in the project's main checkout (`Engine.AdjRoot`),
  never in a worktree. *Proposed (S355; owner decisions owner.run-answers-scope
  = daemon-noadj, adj 524, and owner.run-answers-off-switch = per-pane, adj
  525; builds on adj 327):* `run.answer` files the answer in adj by default for
  every caller (`ork answer`, the TUI). It files when the pending question has a
  decision key, the project has adj, the registry's `file_answers` is not off
  and an owner resolves with `engine.ResolveOwner`: the caller's `by`, else the
  registry's `owner`. The TUI and `ork answer` both send their
  `ADJ_DECIDED_BY` as `by`, so the owner setting applies only when the caller
  has none. The wire field
  `no_adj` opts one call out; the run pane's ctrl+a sets it for that pane only.
  A caller that sends `adj` explicitly is still refused when no owner is known;
  a default call with no owner files nothing and its reply says `no owner set;
  run ork settings set --owner NAME (answer not filed in adj)`. With
  `file_answers` off, a call that would have been filed (not `no_adj`, a key,
  a project with adj) files nothing and says `file_answers is off; answer not
  filed in adj (ork settings set --file-answers on)`. Ledger answers
  (`relay.answer`) and finding answers are unchanged and still need
  `ADJ_DECIDED_BY`. *Proposed (S568; owner decisions brief.owner-note-adj-key,
  adj 592, and adj 597):* when the pending question has a decision key, the
  rerun brief's `Owner answer` section names it in its title, as `Owner answer
  (adj 42, storage.engine)`, so the role and the reviewer need no `adj check`.
  The id is the record the answer decided, or the record already decided for
  the key; it is kept in `pending.adj_id`. An answer that was not filed names
  the key alone, `Owner answer (storage.engine)`. A question with no key keeps
  the title `Owner answer`. A retry's `Owner note` is unchanged.

  *Proposed (S1016):* every role brief also gets an `Answers the owner gave
  other roles` section listing each answered question of another role in the
  run (role, round, question and answer), so a reviewer or gate can check work
  the owner approved in an earlier round. The role's own answers stay in its
  `Owner answer` section.

- **Stops.** `rate_limited` and `error` exits fall back while a next row
  remains (adj 156); otherwise they stop with the reason. Auth and
  unclassified exits, unsuccessful rounds with permission denials, and a
  read-only role that changed the tree (`git status --porcelain` before
  and after) stop the slice with the reason. A successful round with
  permission denials proceeds. The role record
  keeps the denied tool names and each denied command or file path, capped at
  200 characters (`engine.denied-command`); status and the TUI show them as
  warnings (`engine.denials`, `ui.denials-display`). An unsuccessful round with
  denials stops with the denied tools and commands in its reason. A failed commit stops the
  slice (adj #81). Other tool failures the engine
  cannot go on from (a check run, `git status`) pause it (kind `error`); `Retry` runs the
  state again. A vendor whose helper binary is neither on PATH nor beside the
  resolved vendor binary pauses the same way before its process starts
  (`internal/engine/helpers.go`, `vendorHelperBins`; `internal/daemon/runs.go`,
  `helperLookPath`; adj 1202; S1964), and `Retry` runs that check again (adj 1203).
- **Restart.** `Recover` loads every unfinished run. A role with no end
  whose process group is alive is killed; only after a successful kill
  (or when the group is gone) is that role marked `lost`,
  its ledger step is marked `fail`, and the slice pauses (kind `lost`). A
  run between roles pauses (kind `interrupted`). Awaiting-approval runs
  keep their state even if a stale role has no end. A failed kill leaves
  the role running in the record and blocks Retry until reconciliation
  succeeds. `Retry` runs the role again
  (resumed if it had a session) and `Stop` ends the slice. Only process
  groups named by the run records of unfinished runs are killed, never group
  0, 1 or ork's own. When the role's leader process is still alive, ork also
  kills the processes below it that left the group, found from a `ps` snapshot
  taken before the kill (S236, *proposed*); a process already reparented to
  pid 1 is not found, and a dead leader leaves only the group kill. The same
  tree kill runs when a role's or a check's context ends (timeout, owner stop
  or the hung watchdog). *Residual risk:* a recycled process group id is not
  told from ork's; the record has no start time to compare.
- **Approval card (*proposed*, S118).** When the gate passes, the engine
  builds the card in the run record (`state.md`): the verdict, the gate's test
  counts, the diff stat against `HEAD`, and the slice's `[HUMAN CHECK]` items.
  *Proposed* (S204): each bullet or numbered line of the slice's Check section
  marked `[AFTER LAND]` (with or without `[HUMAN CHECK]`) is also a card item.
  Both markers are removed and the text starts `deferred to land: `. The item
  starts in state `later`, because the owner runs the line after landing
  (`slicer ai relay-orchestrator`, Every brief); ork never runs a slice's Check
  line (owner decision 2026-11-10, `relay.after-land-check`). An `[AFTER LAND]`
  line outside the Check section adds nothing. A mark the owner made, or took
  back, is kept as for any check.
  `MarkCheck(n, state)` ticks a check, marks it `later`, or reopens it.
  `Approve` refuses while any check is open, then records the marks as one
  `slicer note` on the slice (`Human checks at approval (ID):` and one
  `- ticked: TEXT` or `- later: TEXT` line per check) and goes on to the finish
  step. This note replaces the human-check adj records. A note that fails
  refuses the approval, so no mark is lost; the owner approves again. A
  second approval, after a landing fix round (S119), does not write the note
  again (S148); nor does one after the first approval's record could not be
  saved once the note was written (S141). When the card could not read the
  slice's human checks (`checks_error`), `Approve` does not wait on marks: it
  writes a note that says they could not be read (`Human checks at approval
  (ID): the slice's human checks could not be read, so none were marked:
  WHY`) and goes on (S141, owner decision 2026-10-26).
  An owner action the engine refuses before it changes anything (a wrong
  state, an open check, an empty note, the round limit) returns a refusal
  (`engine.IsRefusal`). The daemon returns its text to the caller and does not
  keep it as the run's `error`, so the run row shows no `error:` marker for it
  (S141); a failure that is not a refusal still does. *Proposed (S141):* the
  daemon sends a refusal with its own wire error code `refused` (a failure keeps
  `internal`). `ork` prints the text alone (`ork: TEXT`, and `{"error":
  {"code":"refused","message":"TEXT"}}` with `--json`), and the TUI's status line
  reads `approve: TEXT`, without the code.
  `Fix(note)` is the owner's third action beside `Approve` and `Reject`: it
  starts an implementer fix round with the note as `owner` feedback, resumed
  as any fix round is, then the checks and the gate, with no review in
  between, and returns to `awaiting-approval` on PASS. A gate FAIL goes back to
  the implementer as usual. It counts as an implementer round, so it is
  refused (not stopped) at the current round limit (the first threshold or
  an earlier retry grant). Within that limit, Fix itself is owner approval
  to run the next round immediately; no separate retry is needed.
  The gate's brief carries the
  owner's note as `Owner fix request` in every gate round until a gate passes
  the change: a red check or a gate FAIL after the fix sends the slice to a
  later round, and the note goes with it (S141).
  The card also holds the UI pass's renders (*proposed*, S121): of the latest
  UI pass that ended well, the `.txt` files of its `tmp/ui-N/renders/`
  directory, each view's 80x24, 120x40 and ascii file in that order, the views
  by name, then other files by name. ork keeps only regular files (neither a
  linked file nor a linked directory is followed, and a file must be the one
  the listing named), at most 24 of them and 64 KiB of each, as plain text
  (escape sequences and other control characters dropped, so none can reach the
  owner's terminal). The card lists each render by name and size and holds no
  text; the text is read on demand (`run.render`, wire section). A renders
  directory, or a listed file, that exists and cannot be read is named in the
  card's `renders_error` (S147), so the owner does not read it as "wrote
  none". A directory reads as its cause (`permission denied`) and a file as
  `NAME (WHY)`. The directory is cleared when the UI pass starts, so a rerun keeps
  no file of an earlier attempt. After an owner fix round the card is built again with the
  same renders; its `ui_round` says which round they come from.
- **Commit and finish.** On `Approve`, the finish step runs first: the closing
  note, then `slicer done` or `slicer handoff` per `slicer config
  implement_finish`. On relay v13, a plain run's finish step is ork's own, with
  no role round (S384; adj 407, `engine.finish-runner`): ork runs `slicer note`
  with the `Outcome:` line of the last accepted implementer report, then
  `slicer done --note` (that line again) or `slicer handoff`, each with
  `--render --check` where slicer takes it, in the worktree, under the item's
  claim owner. A failed call pauses the run on the finish step with slicer's
  message; `ork retry` runs it again and does not write a closing note that the
  item already has. `slicer done` exits 1 when it landed but the tracking check
  failed, so a retry that finds the item already done (review, for handoff)
  runs `slicer check` instead of the finish call again, and commits when it
  passes. Every other run keeps the finish step as an implementer
  round, resumed: a split run, a sliver (chain or lone), a run on v12 (adj
  500, `engine.finish-scope`), and a plain v13 run whose accepted implementer
  reports hold no `Outcome:` line (it began on an ork build from before S384). Then ork commits in the worktree with
  `git add -A` and `git commit -m "<title>"`, the title being the quoted text
  of the slice's Git section. With no double-quoted title, including an empty
  or missing Git section, it uses `ID: slice title` from `slicer show`
  (S139; adj 485). An explicit empty quoted title pauses at commit.
  There is nothing else in the message (no attribution), so one
  commit carries the code and the tracking change. A rejected slice runs no
  finish step. A failed commit stops the slice in needs-you with git's error
  and does not undo the finish step or close its passed ledger run again
  (adj #81, `engine.finish-order`). Retrying a commit pause resumes at commit
  without repeating the finish step.

## Stop rules

From slicer's contract:
- the same slice fails its gate three times (*proposed*, S1530, adj 1058: ork
  stops instead at the second FAIL on the last implementer row);
- the spec turns out to be ambiguous or wrong;
- an owner decision is needed;
- a permission denial on a slicer step.

Outside the finish step, ork follows decision 93 (`engine.denials`): a denial
stops only an unsuccessful round. A successful round with denials proceeds and
shows them as warnings. In the finish step, a denied `slicer note`, `done` or
`handoff` pauses for the owner. The implementer reports it under `## Owner needed`.
See `slicer ai relay` for the contract.

ork adds:
- an auth or unclassified role exit;
- an unsuccessful round with permission denials;
- a `rate_limited` or `error` exit with no next row (otherwise it falls back,
  adj 156);
- a read-only role that changed the tree;
- a lost process.

An orchestrator waiting for an owner answer records `--phase wait --waiting-on
owner`; awaiting approval records `--waiting-on approval`. A waiting step
never goes stale. Structured blocker questions are mirrored with `relay-run
ask`, and the owner's answer with `relay-run answer`. Legacy unstructured
questions retain ork's owner wait but cannot be filed as a structured ledger
question. Answer, approve, fix and retry record `--phase start` to continue.
*Proposed (S223):* a non-blocking owner finding is asked with `relay-run ask`
without `--blocker`, which records the question and leaves the step running;
it records no wait.

## Roles

*Proposed (S317):* before the gate, after review and the architect, ork reads
the slice's Check section through `slicer show --json` and runs its backticked
plain commands in the worktree. Leading `VAR=value` words become environment
entries. Quoted literal arguments are supported; shell operators, expansions
and paths outside the worktree are left as "not run by ork: orchestrator", except
for a `go run` row that takes a cited path (*Decided (adj 1309)*, below).
Relative arguments are resolved against the worktree and cleaned before this
containment check.

*Proposed (S666, `checks.dir-placeholder`, adj 724):* before it parses a line,
ork replaces an unquoted word that is exactly `DIR` with the absolute worktree
path, and an unquoted word that starts with `DIR/` with the path followed by
the rest of the word. A word ends at whitespace, `&` or `|` outside quotes.
Any other word stays as written (`DIRECT`, a quoted `"DIR"`, `NAME=DIR`). The
row, its log and its check record hold the substituted command; the Check
section's fingerprint still hashes the text as stored, and the briefs show the
section as stored.

*Proposed (S406, `checks.three-way-split`, adj 454):* a line that is a chain of
plain commands joined only by `&&` outside quotes is run as its parts, in
order: each part has its own row, log and check record, and a failed part
(nonzero exit or timeout) leaves the later parts recorded as "not run by ork:
an earlier part of the chain failed". A `&` that is not part of `&&`, a
`;` or any part ork would not run keeps the whole line as one "not run by ork:
orchestrator" row. A line's "prints nothing" or "must print nothing" binds every
part.

*Proposed (S524, adj 677, `checks.read-only-pipes`):* a pipeline joined by `|`
outside quotes runs when every stage is `ls` or `rg`, with no environment
assignment prefix, outside-worktree path, other shell syntax, or `rg --pre`
or `--hostname-bin` (including their `=` forms). Each stage runs without a
shell in the worktree, feeding stdout to the next stage, even when empty.
A pipeline is one row with the whole command, one log and one timeout shared
by all stages. Exit and ok come from the last stage (adj 684); a timeout in
any stage fails the row. Its judged and logged output is every stage's stderr
in order, followed by the last stage's stdout. A part of an `&&` chain may
be a pipeline. Unsupported pipelines stay orchestrator-run.

*Proposed (S1315, `checks.expected-exit`, adj 980):* when the words right
after a command's closing backtick are "exits N" or "exits nonzero" (or "exits
non-zero", any case), the row is ok only when the command exits N, or with any
code but 0. A timeout is never ok. The words elsewhere in the entry do not
count. A line worded "prints nothing" is judged by that rule, and each part of
an `&&` chain must exit 0, as before. The log of such a red row ends with
"check expects exit N" or "check expects a nonzero exit".

*Proposed (S1758, `checks.child-items-trigger`, adj 1553):* when the Check section holds
"parent ID" for the run item, in prose or as the `--parent` flag
(case-insensitive, ID as a whole word, any white space between the words), plain
`slicer list` rows expecting exit 0, with no empty-output requirement and no
`--parent` flag naming another item, are judged on children as well as on
exit. After a green exit, ork asks slicer for the item's children
(done ones included); with none, the row is red and its log ends with "check
expects an item with parent ID; slicer list shows none", its exit unchanged.
A batch that holds such a row is not reused whole, and such a row never reuses
a project check by tree key, so filing a child clears the row on a later run.

*Proposed (S1481):* a plain `go test` row that ork runs, that expects exit 0
and has a `-run` pattern (not `^$`, and no `-json`), runs with `-v` added after
`test` when the line lacks it; the row keeps the command as written. After exit
0 the row is red unless one `=== RUN` line names a test that matches every
slash-separated level of the pattern, as go test matches it, so a pattern that
selects no top-level test or no subtest does not pass. The log of such a red
row ends with "check ran no test that matches -run PATTERN".

*Proposed (S419, `checks.prints-nothing-exit`, adj 468):* a line worded "prints
nothing" or "must print nothing" (any case) is an empty-output check. Its row is
ok when the output is empty and the exit is 0, or 1 from `rg`, `grep` or
`git grep`, whose exit 1 means "no match". Any output, an exit of 2 or more, a
timeout, or exit 1 from another command is red. The log of a row that printed
something ends with "check must print nothing"; the log of any other red row
names the exit code. *Proposed (S524, adj 677, `checks.read-only-pipes`):*
supported pipelines use the last stage's exit and include every stage's
stderr in the empty-output check. Unsupported pipelines stay orchestrator-run
and are judged by their last command, by the same rule.
*Proposed (S368):* a backticked entry whose first word starts with `-` (a
flag such as `--yes`, left in the Check after a spec answer dropped it) is not
a command: ork records it as "not run by ork: not a command (starts with -)"
with the entry named, does not run it, and does not pause the run.
*Proposed (S407, `checks.acceptance-criteria`):* entries after a line
`Acceptance criteria:` in the Check section, up to a line `Commands:` or the end
of the section, are prose. ork neither runs them nor lists them as Check
commands in a brief. A Check section without that line is read as before.
HUMAN CHECK and `[AFTER LAND]` entries keep their existing workflow.

*Proposed (S1642):* a row runs, and the run-start check validates its paths,
in the project folder inside the worktree (the same folder as the project
check; the worktree root when the project is the repository root), not the
worktree root; `DIR` stays the worktree root (adj 724). A relative path in a
row is read from the project folder and must stay inside the worktree (S1685).

*Proposed (S1775):* a line `test -z "$(gofmt -l DIRS)"` runs as `gofmt -l DIRS`,
an empty-output check that passes when gofmt lists no file (`internal/engine/brief.go`,
`checkRows`). DIR and a `DIR/` prefix in DIRS are replaced by the worktree
(S1788, adj 1566). Shell syntax in DIRS, a path outside the worktree or an
empty DIRS keeps the line "not run by ork: orchestrator".

*Decided (adj 1309):* a row that runs `go run PKG ARGS...` or
`go -C DIR run PKG ARGS...` may take a path outside the worktree when every such
word is one of ARGS and is, or holds after its `=`, an absolute path that the
slice cites or the owner granted read access to (`internal/engine/brief.go`,
`checkStage`). PKG must be `.`, a `./` or `../` path, or absolute; it must not
end in `.go` or hold `@`; and it must resolve inside the worktree from DIR. The
paths are read from the slice in the project root, and the row runs for every
vendor with no change to any role allowlist. A `../` argument, an env word, a
pipeline or any other command keeps the line "not run by ork: orchestrator". A
row that takes such a path never reuses a project check by tree key, and a
batch that holds one is not reused whole (*Decided (adj 1339)*, key
`checks.cited-batch-reuse`), so its rows run again on an unchanged product. A
`Test run:` request for it runs.

Each command has the project's check timeout (ten minutes when unset), an exit
status and its own log and check row. An exit other than the one the line
expects (0 unless it says otherwise, S1315), timeout or output on a line saying
"prints nothing" or "must print nothing" (judged as above) sends the row's log
to a fix round. All rows
run even when one fails, except the parts of a chain after a failed part. Cancellation returns the context error without a row
or a spent round. A command that cannot start, or returns an unexpected
execution error, pauses at the current state instead of becoming a red row.
A later fix reruns rows after a change outside `docs/` and `.slicer/`;
product Markdown and `decisions/` changes count. Unchanged red evidence remains
red until `ork retry` (*proposed*, S545, `checks.red-evidence-retry`): a retry
reruns a red batch once, so a flake cannot pin a run, and a green batch stays
cached. The cache also includes the Check section so changed commands are checked. The landing
re-check runs the same rows after merging the moved base. At landing, a red row that did not time out is run once more before it blocks the landing (*proposed*, S1734; `internal/engine/states.go`, `runSliceChecks`), and gate rows are not. *Proposed* (S1555):
a plain row whose command is a green, not flaky project check of the same
round, or one part of its `&&` chain, on the same HEAD and tree content, is
not run again; its row names the reused log (`reused_log`) and its log says
so. The tree is read again after a row ran, since a row can write files.
A row with an env prefix, a pipe, a print-nothing or expected-exit rule
or a `-run` pattern always runs. So does every row after a check that ran in a
project subfolder, and a chain with another operator, a subshell, a comment,
a part such as `cd` or `export`, or a command word that is not written plainly
is only matched whole
(`internal/engine/checkreuse.go`, `chainParts`). The gate receives
every row's command, result and log alongside the project check evidence.
The run pane does not add a list of check rows.

*Proposed (S1642, replaces S1008):* in a Check entry, only a backticked span
that starts the entry (after an optional list bullet) is a command. A later span
is prose, and so is any span in an entry that starts with words, so a backticked
word in the expected output, such as --proposal after the word names, is not run
or sorted as a command. The spec check warns on a later span that looks like a
command (`internal/engine/brief.go`, `checkCommandWarnings`), so put each
command in its own entry. A fenced block still does not run.

*Proposed (S309, S406):* spec-check and gate briefs split slice Check commands
three ways, in code (`checks.three-way-split`, adj 454, which supersedes adj
280): implementer-runnable (the implementer's resolved allowlist), "Check
commands ork runs" (a plain command or `&&` chain that the paragraphs
above have ork run, such as an environment assignment prefix, a quoted
argument or a command outside the allowlist) and orchestrator-run (shell
syntax ork does not run, or an absolute path outside the worktree). The
ork-run group can also contain a pipeline of `ls` and `rg`
(*Proposed (S524, adj 677, `checks.read-only-pipes`)*).
A line goes to the first group that fits. *Proposed (S996):* in a claude or
claude-local reviewer or gate brief, an implementer-runnable command that the
read-only allowlist does not admit is marked as denied in the role's sandbox;
since S1041 (adj 919), a claude or claude-local reviewer or gate also gets
read-only `git check-ignore`, plain and in the worktree-pinned `git -C` form,
and `python3 -m unittest` (S1098, adj 917), and each project script that `reviewer_scripts` names, as `python3 -I -B WORKTREE/SCRIPT` alone or with any arguments (*proposed*, S1123, adj 1266), and the other read-only roles do
not. The script is worktree code the implementer can edit, and the grant takes any arguments, so the reviewer can run whatever the script does (residual risk, adj 1266). On claude-local the approval hook still denies a token that is absolute or has `..` and names a path outside the worktree and its permitted directories, so such an argument is refused.
A `;`, `|`, `&`, `<` or `>` inside quotes
is an argument, so `go test -run 'A|B'` stays runnable; unquoted, it makes the
command compound and not implementer-runnable unless an allowlist form names
the whole command (S409). Spec-check raises no finding and asks no question
for an implementer-runnable or ork-run line, and lists the orchestrator-run
lines in its report without a question; it raises a finding for one only when
the command looks wrong or risky.
*Proposed (S526, adj 659, adj 661):* the reviewer brief lists the same three
command groups as the gate's. Before a line is listed and judged against the
allowlist, ork wraps an unquoted `-run` pattern that contains `|` in single quotes (`-run A|B`
becomes `-run 'A|B'`; the `-run=A|B` form too), because a read-only role that
runs the unquoted form is denied for a second operation. A pattern with a
`|` that starts, ends or doubles, or with a quote, backslash, `$`, backtick,
`;`, `&`, `<` or `>`, is left as written. Spec-check, gate and reviewer briefs
and the implementer's "Run or report blocked" Done-when items show the quoted
form. The `## Slice` JSON and the spec's own Check lines stay as stored, and
ork's check rows run the stored text, so the "Check commands ork runs" group is
judged on the stored text too: a line ork does not run stays orchestrator-run.
The brief and the gate and spec-draft prompts tell the roles to write one
`go -C DIR test -run NAME PKG` command per test, never a `-run` pattern that
joins names (S571); the classifier text above describes what runs, not what
ork writes. The denial rule that the briefs and the gate prompt state covers
only an unquoted pipe, and a Check line listed with a quoted pattern runs as
listed (S1071, adj 1027).

*Decided (S754, adj 790, `launch.check-line-go-run`, brief-marks):* no
allowlist gains a `go run` entry. The implementer's Done-when marks a Check
entry that only ork runs, such as `go -C DIR run ./cmd/ork ai feedback`, with
"Ork runs this line after the round; do not run it". ork judges the entry after
it replaces `DIR` by the worktree: the allowlist is set, the entry has a
command, no command is implementer-runnable and every command is run by ork.
Any other entry, such as a `go -C DIR test` line, an orchestrator-run line or a
mixed entry, keeps "Run or report blocked". The reviewer brief tells the
reviewer to run only the "Implementer-runnable Check commands" that its allowed
forms permit and to leave "Check commands ork runs" and "Orchestrator-run
Check commands" to ork's rows; a denial of such a line is not a finding. The
gate prompt already says this.

*Proposed (S1977):* a Claude implementer's "Run or report blocked" Done-when
item for a `bash` or `sh` script Check line that the allowlist admits and ork
also runs after the round carries the marker "If this is refused as needing
approval, do not retry it another way: report it as sandbox-limited. ork runs
this line after the round." Other Check lines keep their existing labels,
including scripts run by their own path and lines ork does not run, and no
allowlist changes (`internal/engine/brief.go`, `doneWhen`).

*Proposed (S887):* in the reviewer and gate briefs, a relative -renders DIR in
a listed Check command is replaced by the role's process temp directory plus
/renders (`TMPDir` when set, otherwise `TempDir`), so a read-only role's render
writes nothing in the tree. Classification uses the stored command. The Slice
JSON, the implementer's brief and the spec check classification keep the stored
text.

*Proposed (S718):* the spec-draft prompt also tells the role to write each
**Check** entry in the shape the Check lint accepts: one plain-prose acceptance
line, one runnable command in backticks per entry, worktree-relative paths and
the project's closing commands.

*Decided (S1358, adj 1372):* the spec-draft prompt also tells the role that a Check which greps for a removed or renamed symbol (a function, type, field or string) must search the whole tree, not only the package the slice edits, and must not pick a package path as the search scope (`internal/roles/prompts/spec-draft.md`).

*Proposed (S2232):* the spec-draft prompt asks for concrete input and expected output cases in Failing tests when a slice changes behaviour that has both, and tells the role how to write a path in an example (`internal/roles/prompts/spec-draft.md`).

The spec draft and spec check prompts ask for an external-checkout Check (one that reads or compares against a checkout outside the worktree) to print the line `touches N of M files`, where N is how many of the checkout's files the test reads and M is how many files of the compared kind the checkout holds, in all its folders, counted apart from the test's own glob (`review.checkout-coverage`, adj 1283). ork itself counts nothing: the test prints the line and the reviewer reports it, or writes `touches unknown` when neither its brief nor its own run shows it (`internal/roles/prompts/reviewer.md`).

*Proposed (S1650):* the spec check prompt flags a step that parses text its writer cuts first, when the input is over the cut (`internal/roles/prompts/spec-check.md`).

Only backtick spans identify commands; prose bullets without backticks are
absent from the command lists. *Proposed (S1936):* spec-check, reviewer and gate briefs list, under "Check list items ork did not parse", each list item that starts with a span and gave no command, except a span that duplicates a command parsed from another item in the same Check body and except lines holding `HUMAN CHECK` or `[AFTER LAND]` (`internal/engine/brief.go`, `unparsedCheckItems`).
The gate names ork-run commands from ork's recorded rows, and names the
commands it ran and those it left to the orchestrator.
Per the owner answer for `gate.tests-green-evidence` (2026-11-08), the read-only
gate accepts ork's latest round check result as tests-green evidence and must
not run the suite itself. The Gate section repeats this rule. The brief
carries the round, command, log name, success status and captured log, including
failing lines. The existing report reader sanitizes the log and marks truncation
above 64 KiB. A missing or failed result does not establish tests green. The
split grants no command permissions, and inability to run tests or an
orchestrator-only line alone does not fail tests-green. Test counts in the gate
report remain counts of tests the gate itself ran; ork's evidence is cited
separately.

The reviewer receives the same `Ork round check result` section as the gate
(S629, adj 646): round, command, log name, success status and captured log,
including failing lines. *Proposed (S1516):* the section leaves out the
`slicer check --json` warnings array and gives its count, and cuts what is
left to 64 KiB at a line end.
The reviewer is not told to run the suite. *Proposed (S921):* when the check
passed, the section also says that ork ran it outside every role's sandbox,
and that this result replaces an earlier report's count of sandbox-limited
failures. *Decided (S1692, adj 1129, `runs.filter-slicer-check`):* a reviewer
or gate brief also gets a `slicer check for ITEM` section. It is ork's own
`slicer check --json` result from the run's newest round check log: `ok`, the
problems and warnings that name the item, and a count of the others left out.
A `slicer check` Check line is then listed under "Check commands ork runs" with
a note that ork ran it, so the role does not run it again
(`internal/engine/brief.go`, `addSlicerCheckForItem`). That section reads the check log up to 8 MiB (`internal/engine/report.go`, `readCheckLog`), not the 64 KiB cap of the report reader, because the `slicer check --json` block is at the end of the log (S1742).

*Decided (S1809, adj 1205, adj 1206):* a reviewer or gate brief for a round with a base round also gets a `Check log lines also in round N` section after the round check result (`internal/engine/checklogcompare.go`, `checkLogCompareSection`). The base is the newest earlier non-slice check of the same command. The section lists, at most 40 lines, the lines that both check logs share once ISO timestamps, clock times and durations are removed. *Proposed (S1516):* it leaves out the slicer check warnings array from both logs before comparing, so shared warning lines are not listed. It does not decide whether a shared line matters; the reviewer judges that.

*Decided (S865, adj 878):* the reviewer and the gate also get a
`Base already red` section after the round check result when the latest round
check passed and an earlier check row of the run recorded `base_red`. It lists
each such test once, with the round, the merge base (9 characters) and the base
log, and says a change outside Files that makes them pass repairs a base that
was already red. *Proposed (S1824):* the reviewer brief copies the implementer report's Deviations part, when it is not none, into a `## Implementer deviations` section (`internal/engine/deviations.go`, `deviationsSection`). The part starts at a Deviations heading, a numbered item such as `2. Deviations:`, or a bold label such as `**Deviations**` (S1880).

- **Prompts.** Embedded in ork and canonical (`roles.prompts`). They are
  seeded from slicer's v11 contract and now written against v13, with anything
  else written fresh (`roles.prompt-seed`). They carry no Claude Code-only mechanics (Agent
  tool, SendMessage, nesting), because roles here never spawn agents.
  `ork roles print [ROLE]` prints them.
- **Brief.** It contains:
  - the role prompt;
  - the slice from `slicer show ID --json --lean`;
  - the tracking rule and the workspace limit; *Proposed (S1054):* when
    the slice text names .scratch/ paths, the implementer and part briefs
    add a Scratch paths section that says to write those files under the
    role's temp directory instead. S1223 (adj 959): when the run's refs dir
    (`refs` under the run's role temp root, `internal/runrec/store.go`,
    `RunRefsDir`; ork copies the project's `ref_bundle` files there read-only at launch (S1420, adj 1014), and the orchestrator may stage more by hand) holds files, the implementer,
    reviewer and architect briefs name its absolute path and files in a
    Reference copies section, and the workspace limit lets them read it. S1221 (adj 1310, adj 1314): the same briefs also get a Port modules not staged section, a warning only, that lists each Python module a cited Python file outside the project root imports from its own folder (one level deep, or as `folder.module`, not a subpackage, a parent-relative import or a dunder name) and each sibling in that folder that imports the cited file, when the cited or staged files do not already hold it; a hand-staged copy with no cited original gets only the modules it imports, and a top-level bundle copy is not searched but counts as staged; the section grants no read and stages nothing;
    Claude roles get it as a read-only `--add-dir`, and Codex and Grok roles
    get no grant. *Decided (S1487, adj 1029):* this narrows the rule that the
    originals stay unread: ork also grants a Claude role read-only access to
    each existing path outside the worktree that the slice cites in backticks,
    in a Check line env value, or in the Why outside backticks
    (`internal/engine/citedpaths.go`,
    `citedPaths`), read from the slice on the main checkout, never the home
    dir, its ancestors, a dot entry under it or ork's run store (nor a dir
    that holds the store, nor a file whose parent does), names them in the
    workspace limit, admits the slice's own env-prefixed Check lines verbatim
    (`admittedCheckLines`), and fails the launch when a cited path does not
    exist (*Decided (adj 1030):* the project root and its ancestors get no
    grant, nor does a file whose parent is the home dir, the project root or
    an ancestor of either). *Decided (S1329, adj 1358):* a denied command that names a cited path and is not a verbatim admitted Check line gets a reason that says to run the Check line word for word. *Decided (adj 1243):* for a cited file, the hook's Read, Grep and Glob reach the file's directory, the same one `--add-dir` adds (`internal/agent/claude/pretool.go`, `inCitedFileDir`). A missing path inside a double-quoted Go string literal in a code span is skipped; an existing one is still granted (S1787, adj 1148). A missing cited path is also skipped, neither granted nor reported, when it is a word that starts with a slash whose first element is absent at the filesystem root (a root-anchored pattern such as /.tools/) or when a Files line marked (new) names it (S1904); a `../` word is also skipped when the first name it gives outside the project does not exist, as in an example such as `"../x"`; a missing file in an existing sibling repository still fails the launch (*Decided (S2231, adj 1498)*). *Decided (adj 1036):* nothing in `/etc`, `/dev`,
    `/proc`, `/sys`, `/usr`, `/bin`, `/sbin`, `/run`, `/boot`, `/root`,
    `/System` or `/Library`, or in `/var` or `/private` outside the temp dir,
    is granted or reported missing. A sliver chain checks the cited paths of
    every sliver before it creates its first run. *Decided (S1593, adj 1079):*
    before each round ork copies each regular file in that cited set, and each regular file under a cited directory (a link inside one is not followed), into the
    role's process temp dir under `cited/` and the brief names each copy in a
    Cited reference copies section, for every vendor, with a directory's copy on one line (S1423, adj 1402); this adds no sandbox
    grant (`internal/engine/citedcopies.go`, `stageCitedCopies`). A path the
    Why names in prose is copied too, and a missing one is ignored. *Decided (adj 1240):* the spec check, spec draft and carve briefs name the paths their slice cites in the same way, and a path the slice does not cite stays unnamed. A Claude row gets the read-only grant, named in its workspace limit, and any other vendor gets the copies; a missing path does not stop any of these three roles, and a path granted with an owner answer's `--read` (adj 1274, `ownerReadPaths`) joins the grant on every later round until the run ends;
  - the environment lines from the project's AGENTS.md (a project names in the Environment section of its own AGENTS.md any tool environment its checks need, such as an existing venv or "needs a network install"; ork adds no tool-environment note of its own, `brief.tool-environment`, adj 1215);
  - the role's own temp directory;
  - the report path. *Proposed (S256):* for a read-only role (reviewer,
    gate, architect, UI pass, spec check, spec draft, or an implementer under
    the read-only preset) the line says that ork saves the
    final message there and the role cannot write it, and another line asks
    for the whole report as the final message in plain text, with no code
    fence. The role's permission mode does not let it write the report on any
    vendor (the fixed read-only allowlist with `--permission-prompts none`
    and no permission mode flag for cloud Claude, adj 489;
    `--permission-mode plan` for Grok, the fixed read-only allowlist with
    manual mode for claude-local, `-s read-only` for Codex (a Codex reviewer or
    gate with a temp directory runs with `-s workspace-write` there, S2170, and
    the report path is still outside that directory); a cloud
    Claude UI pass has no mode flag but an allowlist with a write rule for its
    temp directory (S369, adj 372), and the report path is not under it),
    so the final message is the only route (`role.report-io`, adj 27).
    *Proposed (S423):* before filling placeholders, the brief replaces the
    prompt's write-report sentence with the final-message rule. Its Report
    section carries that one report rule and names the saved report path
    once. A missing sentence fails brief construction with the role's name.
    Write roles keep the prompt's write-report rule,
    *proposed (S928):* except a Codex write role (codex or codex-local): its
    workspace-write sandbox has no writable root for the run directory, so
    its brief carries the same final-message rule and report-path line as a
    read-only role (adj 27 fallback);
  - *proposed (S256):* for a resumed round, a `## Resumed session` section
    right after `## Your files`. It says that ork resumed the earlier
    session, that the worktree may have changed, and to run `git status` and
    `git diff` again, read again every file it cites and not repeat an earlier
    finding, verdict or answer without checking it. It then shows ork's own
    `git status --porcelain` from when the round started, in a fence, or says
    that the tree had no uncommitted changes. The listing uses the same call as
    the read-only fingerprint.
    *Proposed (S424):* reviewer, gate and architect rounds also save a start
    fingerprint of the tracked binary diff against HEAD and untracked names
    and contents. Other untracked entries, including nested repositories,
    contribute only their name and mode; ork does not traverse them.
    On resume, if the previous row of that role belongs to the
    resumed session and has the same fingerprint, the section says
    "The tree is unchanged since round N, when you last reported."
    *Proposed (S455, adj 645):* that section then also says "The slice is
    marked done." when the slice's tracking status is done (the top-level
    `status` of the `slicer show --json --lean` ork already reads), and one of
    two sentences: "No fix round has run since then." or, when an implementer
    round ran after that report, "A fix round ran after that report and left
    the tree unchanged." The gate round still runs; the lines only say what
    happened since the role's last report.
    It drops the git status and git diff re-run instructions, including in
    Done when, but keeps re-reading every cited file (adj 490).
    Missing fingerprints in older records and changed contents keep the
    original instructions. The implementer's existing tree hash is unchanged;

  - *Proposed (S895):* the implementer's first-round `## Round` section says
    the slice is not started and to run `slicer start`, unless the worktree
    already holds uncommitted changes outside `.slicer/`. Ork reads `git status`
    before the round and lists those paths (at most 20). It says the slice is
    already started when slicer's status is `started`, not started when it is
    `open`, or to check `slicer show` otherwise. It asks the implementer to read
    the diff and finish the slice. *Proposed (S1385):* when the slice branch already commits product changes against the merge base, the first round also gets a `## Committed work` section that names those paths (at most 20) and says some failing tests may already pass. *Proposed (S1336):* a later attempt of the same first round (a fallback row, a retry or a resume) whose slice is `started` is told an earlier attempt started it;

  - for the implementer, the project check command (when configured) and
    `slicer check`, which ork runs after the round (not the finish step)
    outside the role's sandbox;
  - *proposed (S277):* a `## Done when` checklist after the check instructions
    and before the round and owner sections. It repeats on resumed rounds after
    `## Resumed session`. Each role gets its own acceptance criteria and exact
    report lines, read-only limits or resolved allowlist forms, and blocked-check
    reporting instructions. The implementer gets the slice's `Failing tests` and
    non-HUMAN `Check` items, or "the slice lists none", and one proving-test item
    per explicit `[fix]` finding in Review findings, Gate FAIL, or Architect
    findings feedback. The reviewer and the gate get one row per bullet of the
    slice's optional `Not covered` section (S1403, adj 1005
    `brief.deny-probe-rows`): "Probe: BULLET; it is judged as the spec says (a
    test or a stated reason)." A spec lists there one write form per bullet with
    its expected decision, for example a shell write form a deny rule must judge;
    a slice without the section gets no such row. Slice bullets retain indented
    continuations; unindented
    prose ends the current item and is not appended to it. Finish rounds list the
    closing note and configured finish command in order, with no test-count
    requirement. A denied finish command goes under `## Owner needed` and is
    not retried. Other denied checks go in implementer report item 6 with actual
    test counts; ork runs its checks outside the sandbox. The checklist stays
    below 40 lines, grouping overflow items without dropping their text. It
    supplements the prompts' report parts and changes no report parser;
    *proposed (S243):* the `claude` implementer also gets checklist items to
    change files with Edit and Write only, avoiding `sed -i`, scripts,
    heredocs and file redirects, and to run one plain shell command per call
    without pipes, `&&`, `;`, command substitution or `cd`. A denied command
    calls for an allowed form. These items also appear in finish briefs. *proposed (S1908):* a `claude` or `claude-local` implementer or part with no wildcard `rg` entry gets an item that names the Grep tool for regex line checks and says an ungranted shell `rg` call is denied (`internal/engine/brief.go`, `grepWriteLine`).
    The existing resolved allowlist appears once and prompts stay vendor-neutral;
    *proposed (S650, S662, S677, S692):* the checklist of a read-only `claude` or
    `claude-local` role adds one item, right after the denied-forms item, that
    names the Grep tool as the way to search file contents and says that
    `git grep`, `rg` and `grep` are denied in the shell. adj 594
    (`roles.reviewer-git-grep`) decided no allowlist change, because
    `git grep -O` can run a program, so no allowlist entry was added.
    The item after the Grep tool item names `.slicer/` and `decisions/` as
    searched by a Grep over the whole worktree and gives the glob
    `!**/{.slicer,decisions}/**` that leaves them out, or a `path` inside the code
    being searched. It goes to the same roles as the Grep tool item. *proposed (S1896):*
    a `claude` or `claude-local` spec check also gets the item about the installed `slicer`,
    after the Grep scope item.
    `codex` and `grok` roles do not get either item, because their search tools
    are not established here;
  - *proposed (S383):* for the reviewer and the architect, a `## Direction`
    section. Before each such round ork reads `slicer goals --json --lean`, the
    open list (`slicer list --json --lean`, with done and retired items and the
    slice itself left out), each specified item's Files (`slicer show ID --json
    --lean`, up to 8 at a time) and the slice's changed paths (`git diff
    --name-only` from the merge base with the main checkout's branch, plus
    untracked files). The section holds the active goals and non-goals by
    title; *proposed (S557):* likely duplicates whose unique title content words
    are at least 60% present in the current slice's Why text, read with
    `slicer show`. Matching uses the existing ASCII title-word normalization
    (lowercase, punctuation split, common stop words and words shorter than two
    characters removed). Extra Why words do not lower the share. Likely
    duplicates also include open items whose title has word-set Jaccard
    similarity at or above 0.5 with the current slice's title, using the same
    normalization (adj 653). Since S1026 (adj 920, which supersedes adj 653),
    an open item is also a likely duplicate when at least 80% of the content
    words of the shorter of the two titles appear in the other and at least 3
    are shared. Self, done and retired items are excluded. Likely duplicates
    appear once, before the
    file-overlap and other groups, within the same byte budget and omission
    count; the open items whose Files hold a changed path or a directory of one
    (id, title, status, dependencies); and the other open items by id and
    title, in slicer's order. It is at most 8,000 bytes: past the budget ork
    stops listing and says how many open items it left out. An item whose
    own `slicer show` failed is not matched against changed paths, and the
    section says how many. Its title can still match the current Why or title.
    If a read for the digest fails, the section says ork could not build it and tells the
    role to run `slicer goals --json --lean` and `slicer list --json --lean`
    itself; the run does not pause. The prompts tell the role to read the
    section and to run `slicer show ID --json --lean` for an item that needs
    detail. The gate and the implementer get no such section;
  - before the reviewer starts, a `## Decision changelog paths` section when
    an owner decision names a `landed-changed/<ID>.md` path absent from the
    branch diff against the base (`relay.landed-changed-path-check`, S560).
    Ork scans the run's spec answers, answered run questions, owner decision
    paragraphs in the slice, and decided adj records cited by number
    (`adj N` or `decision N`) or a key in brackets or backticks. For owner
    decision paragraphs (the run's spec answers and the slice's), only the
    text after `->` on each line is scanned, so a path named only in a
    question's title is not flagged; a line without `->` is scanned whole
    (`spec.owner-decisions-format`, adj 569, S573). Adj records
    are read through the CLI in the project's main checkout; only their
    decision and rationale are scanned, not unchosen options. The path
    comparison uses the same merge-base diff and untracked paths as Direction.
    Each missing path appears once as a flagged finding for the reviewer.
    Failed reads add an incomplete-check notice. The check is advisory and
    never blocks the run;

  - *Proposed* (S684, adj 777, `roles.worktree-adj-records`): in every role
    round that has a worktree, a `## Cited decisions` section holds the adj
    records the slice or the owner decisions cite. A role runs `adj` in its
    worktree, whose own `decisions/` copy lacks a record decided on main after
    the branch was cut, so ork reads the records for it. Ork scans the slice's
    lead, boundary and section bodies and the run's owner decision text, whole
    (not only the text after `->`), and (*proposed*, S925) the earlier role
    reports that ork gives the role, for records cited by number (`adj N` or
    `decision N`) or by a key in brackets or backticks. It reads each record
    once through the CLI in the project's main checkout, lists each record id
    once in id order as `adj N (key KEY, STATUS): TITLE`, and adds the
    decision and rationale of a decided record only. A failed read adds an
    incomplete-check notice. A number that adj reports as not_found is not a failed read: this section and the spec section list it as not found, and the Decision changelog paths and proposed-text checks leave it out (S1937, adj 1639). The section is advisory and never blocks the run. S1061 (adj 989, `spec.cited-fixture-ids`): in this section and the spec draft and spec check section, an `adj N` or `decision N` that appears only inside backticked spans or fenced code of the slice is not read; keys are found as before. Decided (S1651, adj 1112, `roles.superseded-citations`): the implementer and reviewer briefs also get a `## Superseded citations` section, built at brief time (`internal/engine/citeddecisions.go`, `supersededCitationsSection`). For each cited record whose status is superseded, it lists every line of the `.md` files under `docs/` that cites `adj N` or a slice in the record's refs, other than the run's own item, as `PATH:LINE: TEXT` in path and line order (whole-word match, text cut at 160 characters), up to 40 lines and then a count line. It is left out when no cited record is superseded or no line matches. The role judges whether a listed line is stale. Decided (S1799, adj 1189, 1190, 1191, 1192): the implementer and reviewer briefs also get a `## Removed phrases` section when the slice is doc-only, meaning every path in its Files section ends in `.md`, not counting changelog fragments under `landed-changed/`. Its Implement section names the removed phrases on one line, `Removed phrases: "PHRASE", "PHRASE"`, which the spec draft writes. The spec draft also writes that line for a step that renames or rewrites a string (adj 1289), but this section stays limited to doc-only slices. The section lists every line of `AGENTS.md` and `CLAUDE.md` at any depth, and of the `.md` files under `docs/`, that holds a named phrase, case-insensitively, as `PATH:LINE: TEXT` in path and line order, with the same 40-line cap and count line (`internal/engine/removedphrases.go`, `removedPhrasesSection`).

    (S781, adj 868, `review.proposed-decided-implementer`): in an implementer
    or part brief whose section lists a decided record, the section ends with
    one line telling the role not to mark text citing a listed decided record
    as proposed, before any incomplete-check notices and the advisory line.
    The reviewer's `Proposed text cites a decided record` check is unchanged.

    *Proposed (S805, adj 822, `roles.spec-view-brief`):* the spec draft and
    spec check briefs use a separate `## Cited decisions` section that lists
    the status line of each cited key. A decided key's line also names its
    decision's first line, cut at 200 runes (S1390, adj 1002). The section
    does not include the rationale. The worktree section above still includes
    both for a decided record. Carve does not get the new section.

    *Proposed (S1106):* when the project's registry entry has adj off, the spec draft and spec check briefs get a `## No decision log` section instead, which tells the role that adj commands fail there, not to run them, and to leave out a question's Decision key line.

    *Proposed (S881):* the spec draft and spec check Cited decisions section,
    and ork api spec, also list each Implement line that says proposed and
    cites a record the section lists as decided, as Proposed text cites
    decided adj N (key K) in ID Implement: LINE. ork reads no record for it
    beyond those already listed. *Proposed (S982):* a line with a hold
    marker (Held:, held on, for, until or pending before a citation, a
    slice or step that is held, waits on, or blocked on) that cites a
    decided record is listed the same way, as Held text cites decided adj
    N (key K) in ID Implement: LINE. The word held alone is not a marker
    (S1524).

    *Decided (S1184, adj 1298):* the spec draft and spec check Cited decisions section, and ork api spec, also list each uncited decided adj record that refs a direct dependency of the slice and was decided on or after the day of the slice's newest Implement write. The newest write is the last edit of the Implement section, and a promote counts. A line names the slice, the record's id, key, decision date, the dependencies it refs and its title. The brief line also names the decision's first line, which ork api spec leaves out; `--json` lists the same lines in `dependency_decisions`. The brief and the ork api spec text view put one advisory sentence before these lines; `--json` leaves it out. ork reads the decided adj records once, and the Implement write of each slice that has depends_on. A failed read adds one Check incomplete line and stops nothing.

    (S838, adj 861, `spec.cited-key-shape`): a number after `adj` or
    `decision` that is followed by a hyphen and a digit is a date, not a
    record; a dotted name whose first part is one letter or whose last part is
    a file extension (go, md, txt, sh, py, html, js, css (adj 1011), yml,
    yaml, toml, mod, sum, jsonl) is not a key; a daemon wire method name that
    adj does not find is not listed as not found. (S927, *proposed*): a
    dotted name in square brackets right after a name or a closing bracket is
    a Go index, not a key; and the proposed-text check ignores a record cited
    only inside the backticked text a step replaces or adds after or before.
    *Proposed (S1381):* it also ignores a double-quoted span after starts,
    ends, replace, change, after, before, remove, drop or delete (such as the
    paragraph that starts and a quoted opening), a backticked span after
    starts, ends, remove, drop or delete, a double-quoted example after such as, for example, for instance or e.g. (with an optional comma or colon), and a proposed word right after no,
    not or without, and a step that removes the Proposed marker (remove, drop or delete) does not say proposed; a whole step's citations are read without its quoted anchors (S1360); since S1219 (*proposed*) also a parenthesized marker that names a slice and says proposed but cites no record, such as (S1101, *proposed*). (S993): a cited name adj does not find is also left out
    when its last part is a symbol `ork api sym` finds in the project, such as
    `watch.touch`, which is the Go method `(*roleWatch).touch`. (S1294, adj 1333, `spec.cited-js-name`): a cited name adj does not find is also left out when a `.js` file in the project holds the whole dotted name as a complete member access, such as `state.from`. (S1518, adj 1495): a cited name adj does not find is also left out when `slicer config` knows it as a config key, such as `id.prefix`. (S1852, adj 1590, `spec.cited-unknown-area`): a cited name adj does not find is also left out when no recorded adj key starts with its first dot-separated part, such as `json.dumps`; if `adj list` fails or no record has a key, the name stays listed.

    (S850, adj 871, `spec.vendor-command-step`): the spec check and spec
    draft briefs list each Implement line that names a backticked vendor CLI
    command under `## Vendor CLI steps`; the role marks the slice not ready
    when a step must run one, and the orchestrator runs it outside the role
    and saves the output (adj 851). The implementer allowlist is unchanged.

    (S1796, *proposed*): for an item whose planned implementer is local, the
    spec check brief lists under `## Resume wording` each lead or Implement
    line that says resume or same session (`internal/engine/resumewording.go`,
    `resumeWordingLines`); the list is advisory, and local roles never resume
    (adj 960).

    (S867, *proposed*): the spec check brief lists under `## Citation anchors`
    each Implement step that replaces or changes a backticked text at a
    backticked `path:N` or `path:N-M` anchor whose lines do not hold that text,
    with the line where the text is, or whose anchor is past the end of the
    file. The list is advisory; the role names the corrected anchor in its report.
    A reversed range is checked as its starting line.
    (S891, *proposed*): the step may also write the anchor after the path as
    `(... at N-M)` or `(line N)`, use `add after` or `add before`, or name the
    text as `the SNNN sentence` or `the adj NNN paragraph`; a Files line with
    the same stale anchor is named in the finding.
    (S920, *proposed*): the quoted text may also be in double quotes, and the
    first quote after the verb is the one checked, so a later backticked word
    on the same line does not replace it. (S940, *proposed*): the finding names the line that holds the text, or the lines when the text runs over more than one; for a named record (the S510 paragraph) it lists each line that names the record as a whole word, at most five.
    *Proposed (S1062):* the quote is looked for only in the anchor's own
    clause, up to the first semicolon or sentence end outside quotes, and
    extend, with an optional "the line", "the sentence" or "the paragraph",
    counts as a verb. *Proposed (S1002):* a line that starts with Why: is
    skipped, since it quotes history, not an edit target. *Proposed (S1066):*
    a double-quoted text followed by its own line number, as in `(line N)` or
    `(lines N-M)`, is checked against the last file path named in backticks
    before it on the line, and no earlier anchor claims that text.

    (S889, *proposed*): the spec check brief lists under
    `## Absolute paths in commands` each backticked span of two or more words
    in a slice's Implement, Failing tests or Check section that holds an
    absolute path outside the project checkout, since `checkCommandRunnable`
    rejects such a command for every role. The list is advisory; the role says
    in its report which ones the spec expects to be runnable. *Proposed
    (S981):* a bare / word, such as a separator in a message template or a Go
    string, is not listed. *Proposed (S1407):* the quoted program text of an awk, gawk or sed span is not listed, so a regex such as /^- is not read as a path.

    (S1664, *proposed*): the spec check brief lists under
    `## Render tests that render nothing` each part of a Check row that runs
    `go test` with a `-run` pattern naming `TestRenderCLIViews` or
    `TestRenderTUIViews` and holds no `-renders` flag (for the TUI test,
    `-render-print` also counts), since the test returns at once and checks
    nothing. The list is advisory
    (`internal/engine/rendertestflags.go`, `renderTestFlagFindings`).

    (S914, *proposed*): the spec check brief lists under
    `## Paths a slice worktree lacks` each relative path in a slice's Files,
    Implement, Failing tests or Check text that `git check-ignore` reports as
    ignored in the project checkout (for example a `.scratch/` file)
    *proposed (S1049):* and that exists there; an ignored path the checkout
    does not hold, such as a `.worktrees/SNN` path a test builds in its own
    temp repository, is not listed. A slice worktree does not carry
    ignored files
    (`internal/engine/ignoredpaths.go`, `ignoredPathsSection`). The list is advisory, and a failed git call omits
    it.

    (S913, *proposed*): the spec check brief lists under
    `## New files that already exist` each path in a slice's Files section
    marked `(new)` that already exists in the project checkout, after its line
    anchor is stripped; an absolute path or a path that leaves the checkout is
    skipped. The list is advisory (`internal/engine/newfilesexist.go`, `newFilesThatExist`).

    (S2074, *proposed*): the spec check brief lists under
    `## Cited paths that do not exist` each path a slice cites that makes its
    launch refuse the slice (adj 1029). The list comes from the same
    `citedPaths` the launch uses, with the slice's launch worktree, so the
    paths a launch skips are skipped here too. The spec check still runs when a
    path is missing (`internal/engine/citedpaths.go`, `missingCitedPaths`,
    `missingCitedSection`).

    (S1028, *proposed*): the spec check brief lists under
    `## Failing tests outside Files` each Failing tests entry of the form
    ``- `NAME` (`PATH` ...)`` whose PATH, with its line anchor stripped, is
    not a path of the slice's Files section; an absolute path or a path that
    leaves the checkout is skipped. An entry that says `existing and unchanged`
    between its path and the first colon of its first line is also skipped
    (S2020, *proposed*). The list is advisory
    (`internal/engine/testsoutsidefiles.go`, `failingTestsOutsideFiles`).

    (S1276, *proposed*): the spec check brief lists under
    `## Failing tests the base may satisfy` each new test of a Failing tests
    entry that asserts a brief section heading (`## TEXT`) or a `Type.Field`
    span the base already builds in the same package. A heading is built by a
    string literal that holds it as a whole line, or by a key Title whose value
    is its text, in a non-test Go file of a directory that holds a Files Go path.
    A field is built by a struct of that name in such a directory that declares
    it by Go name or json tag name. Each line names the test, the span and the
    place it is built. A test whose entry says `ork:passes-on-base` is skipped,
    and so is a project with no go.mod file. The list is advisory
    (`internal/engine/basesatisfied.go`, `baseSatisfiedFindings`).

    (S1227, S1974, *proposed*): the spec check brief lists under
    `## Tests on changed templates` each `_test.go` file outside a slice's
    Files section that reads a template the Files section lists and holds a
    string literal containing a qualifying string for that template. A
    qualifying string is at least 6 bytes long, occurs in the template's
    current text, and is a backticked Implement span holding white space
    after trimming or a phrase its Removed phrases line returns, single
    word or not. A test reads a template when it is in the template's
    package directory, the nearest directory upward under `internal/` or
    `cmd/` holding a non-test `.go` file, or the template's own directory
    when none does, when an import path equals that directory or ends with
    `/` followed by it, or when a string literal equals the template's base
    name or ends with `/` followed by it. Import declarations do not count
    as assertion literals. Only string literals of parseable Go test files
    count; a test that does not parse is not listed. A template is a local file under `internal/` or `cmd/` with a
    `.html`, `.js`, `.css`, `.tmpl`, `.txt` or `.md` ending, outside any
    `testdata` directory. Each line names the test, the string and the
    template. The list is advisory
    (`internal/engine/templatetests.go`, `templateTestFindings`).

    (S1320, *proposed*): the spec check brief lists under
    `## Tests on rendered fixtures` each `TestRender...Fixture...` function in a
    `_test.go` file outside a slice's Files section whose body holds a
    backticked span of its Implement section, at least 6 bytes long, that occurs
    in a file the Files section lists. Unlike the S1227 rule, the listed file
    need not be a template: a rendered command's text can sit in a Go or text
    file. Each line names the test, its file, the span and the listed file. The
    list is advisory. The owner decided this span rule in adj 1355
    (`internal/engine/renderfixturetests.go`, `renderFixtureTestFindings`).

    (S1075, *proposed*): the spec check brief lists under
    `## Command reply sequences` each clitest route, in a test file of a
    directory that holds a Files Go path, that answers a command the slice's
    Implement names in backticks with a fixed `Seq` of replies, (a Prefix
    route only when its arguments are the command's first words, S1089)
    when Files does not list that test file
    (`internal/engine/replyseq.go`, `replySequenceFindings`); the list is empty
    when Files lists no non-test Go file (S1460, adj 1439). A span such as
    `slicer note in NAME`, the start of an error message, is not a command
    (S1970, adj 1661). An `Added calls:`
    line in Implement limits the commands to those it lists, or none, and is not
    filtered, and without it every backticked command counts (S1471, adj 1445). A route in a helper, a function whose name does not start with Test, also lists each other test file in its directory that Files does not list and that calls the helper by name (S1272, *proposed*). The list is advisory. The brief's closing text tells the spec check to confirm each listed test can reach the new call before it writes a Finding (S1296, adj 1337).

    (S1158, adj 1282): the spec check brief lists under
    `## Command call counts` each call, in a test file that Files does not list
    and whose directory holds a Files Go path, that counts calls to
    a git command the slice's Implement names. Implement names a command in a
    backticked `git ...` span, as its first word after git that is not a flag
    (skipping -C and -c with their values), or in a bare span, as the span's
    first word, such as `merge-base BASE HEAD`. A call counts when it is the
    argument of len, or is assigned to a name that the same function passes to
    len. The call's subcommand is its first string literal after git, skipping
    -C and its argument. A spread call calls("git", x...) takes one subcommand
    from each row of a range over a composite literal x. Go helper names such
    as e.mergeBase are not matched. The list is advisory
    (`internal/engine/callcounts.go`, `callCountFindings`).

    (S1073, *proposed*): the spec check brief lists under
    `## Pinned output hashes` each test in the directory of a changed Go file
    of Files that holds a 64-character hex string literal and has a call that
    resolves, by receiver type and package, to a function or method that file
    declares, when the slice text does not name the test; a call that does not
    resolve is not counted (S1569, adj 1516)
    (`internal/engine/pinnedhashes.go`, `pinnedHashTestFindings`). A Files
    bullet marked read only or reuse is skipped. The list also covers
    *proposed* (S1870): a Files path that is an existing role prompt `.md`
    file directly in `internal/roles/prompts`, other than `local-system.md`,
    lists each engine test that calls `BuildBrief` directly and holds a
    64-character hex string literal, regardless of the prompt's role or
    vendor. The list is advisory.

    (S1079, adj 915, *proposed*): when a slice's Implement text names `ork api`, the
    spec check brief lists under `## Role prompts that name ork api` each
    role prompt in `internal/roles/prompts` that names `ork api` and is not
    in Files, with its line numbers
    (`internal/engine/prompthelpers.go`, `promptHelperFindings`). The list
    is advisory.

    (S1322, *proposed*): the spec check brief lists under
    `## Two-dot git diff` each backticked `git diff` in a slice's Implement
    or Check section that names two revisions without `...`
    (`git diff A B` or `git diff A..B`), and says that `A...B` is the form
    for the changes B's own commits made; `--no-index` and paths after `--`
    are skipped, and so is a span whose revisions hold a
    command substitution (S1409) (`internal/engine/twodotdiff.go`,
    `twoDotDiffFindings`). The list is advisory.

    (S1310, *proposed*): the spec check brief lists under
    `## Faked tools in Check harness` each Failing tests entry that names
    `requireCheckCommands` with a command other than `go` or `gofmt`, since
    that harness fakes only those two on PATH
    (`internal/engine/fakedtools.go`, `fakedToolFindings`). The list is
    advisory.

    (S1029, adj 986, `spec.struct-field-names`): the spec check brief lists
    under `## Struct field names` each backticked `Type.Field` span in a
    slice's sections whose Type is a struct declared in a Go path of the
    slice's Files section and whose Field is not a Go field, json tag name or
    method of it, counting a method the slice's Implement declares as
    `func (r Type) name` as a method of Type (*proposed*, S1570)
    (`internal/engine/structfields.go`, `methodDecl`); a struct with an
    embedded field and a path that is missing or does not parse are skipped,
    only backticked spans are checked, though Implement text is scanned as
    a whole for method declarations (`internal/engine/structfields.go`, `structFieldFindings`).
    A span ending in `.go` is read as a file name and skipped (*proposed*,
    S1934). The spec draft prompt asks for the `Type.Field` form. The list
    is advisory.

    (S1605, *proposed*): when a slice's Implement names a `Method...`
    identifier that no non-test `const` in `internal/daemon` declares, and its
    Files lacks `internal/engine/citekeys.go`, the spec check brief lists it
    under `## New daemon wire methods`, since
    `TestWireMethodsMatchDaemonConstants` needs its value in `wireMethods`
    (`internal/engine/wiremethodfiles.go`, `wireMethodFindings`). The list is
    advisory.

    (S1178, *proposed*): when a slice's Implement sentence names
    `cliRenderFixtureFiles` and lists a path that
    `TestCLIRenderFixtureFilesCoverEveryFixture` would reject, the spec check
    brief lists it under `## CLI render fixture paths the table test rejects`.
    The rule is a non-test `.go` file directly under `internal/cli` or
    `internal/relayreport`, the same rule the test uses. Only the sentences
    that name the table are read, and the table's own file is skipped
    (`internal/engine/clifixturefiles.go`, `cliFixturePathFindings`). The list
    is advisory.

    (S1621, S1462, *proposed*): when a slice's Implement names a new CLI
    render fixture, the spec check brief lists it under
    `## New CLI render fixtures` with a line for the table file
    `internal/engine/clifixtures.go` when Files lacks it, and a line naming
    each of `docs/guide.md` and `docs/design.md` that is present in the
    checkout and that Files lacks, since `TestRenderFixtureDocsListEveryFixture`
    needs the fixture in each document's `-render-fixture` list
    (`internal/engine/clifixturefiles.go`, `cliFixtureFindings`). The list is
    advisory.

    (S1318, *proposed*): when a slice's `Removed phrases:` line names a phrase,
    the slice's Files lists a path under `internal/cli/` but not
    `internal/cli/render_test.go`, and that file holds the phrase (ignoring
    case), the spec check brief lists each matching line of the file under
    `## CLI render test bodies`, in line order, so the spec can name the file
    in Files (`internal/engine/clirenderbodies.go`, `cliRenderBodyFindings`).
    The list is advisory.

    (S1368, *proposed*): when a slice's `Deleted symbols:` line names a Go symbol
    and a listed non-test `.go` file declares it, the spec check brief lists each
    line of a Go file in that directory, `_test.go` files included, that holds the
    name and is not in Files, under `## Deleted symbol references`, in path and
    line order. The list is advisory
    (`internal/engine/deletedsymbols.go`, `deletedSymbolFindings`).

    (S1396, *proposed*): when a slice names a Python function that a cited `.py`
    file defines, the spec check brief lists under `## Ported helpers without a Go
    counterpart` each helper that the function calls, when no Go file in the
    checkout declares it and the slice text does not name it (adj 1389). The list
    is advisory (`internal/engine/portedhelpers.go`, `portedHelperFindings`).

    (S1411, *proposed*): when the slicer config sets `changelog_path`, the spec
    check brief lists each Implement line that says no changelog (ignoring case)
    under `## Changelog entry required`, because the project keeps one entry per
    slice in `landed-changed/` (adj 404) and the gate fails a slice without it.
    The list is advisory (`internal/engine/changelogoptout.go`,
    `changelogOptOutFindings`).

    (S1395, *proposed*): when a slice's `Edited symbols:` line names a Go symbol
    and a listed non-test `.go` file declares it, the spec check brief lists each
    line of a `_test.go` file in that directory that holds the name, under
    `## Edited symbol test lines`, in path and line order. The list is advisory
    (`internal/engine/editedsymbols.go`, `editedSymbolFindings`). (S1414;
    adj 1396 decided this) A const named on that line also gets its
    plain literal value matched in the package's `_test.go` lines, under
    `## Edited const value test lines` (`internal/engine/editedsymbols.go`,
    `editedConstValueFindings`). That list is advisory too.

    (S1628, *proposed*): the spec check brief also lists test files outside
    Files that use an exported constant named on the slice's `Edited symbols:`
    line from another package, or that quote a phrase from its `Removed phrases:`
    line, under `## Tests outside Files on changed constants and strings`, in
    path and line order. The list is advisory (`internal/engine/outsidetests.go`,
    `outsideTestFindings`).

    (S1461, *proposed*; adj 1448 decided the marker line): when a slice's
    Implement has an `Added roles:` line naming a role constant in backticks and
    a double-quoted fragment of a brief sentence, the spec check brief lists
    each test table row that pins that role to false for that sentence, under
    `## Added role false rows`, in slice id order. The list is advisory
    (`internal/engine/addedroles.go`, `addedRoleFalseRowFindings`).

    (S1743, *proposed*): when a slice's Files lists `internal/runrec/record.go`
    but not `docs/state.md`, the spec check brief lists it under
    `## Run record fields without docs/state.md`
    (`internal/engine/statedocfiles.go`, `stateDocFindings`). The list is
    advisory.

    (S1615, *proposed*): the spec check brief lists under
    `## Reference paths not found` each backticked relative path in a slice's
    sections, other than Files, that is not in Files and not in the checkout
    (`internal/engine/barerefpaths.go`, `bareRefPathFindings`), where a path
    that is the tail of a Files entry, starting at a "/" boundary, counts as
    listed in Files (S1979), and a missing path that git ignores and that the
    slice's Implement section names is not listed (S2017, *proposed*,
    adj 1680). The list is
    advisory. A bare `.py` name after the word Port that no cited path or
    checkout file reaches is listed in the same section, with no new grant
    (adj 1285; `internal/engine/barerefpaths.go`, `portedNameFindings`).

    (S1264, *proposed*): when a slice's Implement names a plain file name that
    runReport or ReadReport would serve, the name ends in none of the suffixes
    `ReadReport` accepts (`.md`, `.log`, `-exit.txt`), and Files lacks
    `internal/engine/report.go`, the spec check brief lists it under
    `## Run files ReadReport refuses` (`internal/engine/reportsuffix.go`,
    `reportSuffixFindings`). The list is advisory.

  - (S814, adj 869, `brief.spec-edits-section`): reviewer, gate, architect
    and UI briefs get a `## Spec edited on this branch` section naming each
    slice section (and Lead or Boundary) whose text in the worktree differs
    from `slicer show` of the slice at the branch's merge base (S1020,
    adj 922, which supersedes adj 869: ork extracts `.slicer` from
    `git archive` of the merge base into a temp dir and runs `slicer show`
    there). The section says that the Slice JSON is the current text and an
    earlier report may describe the old text. A failed read omits the
    section and never pauses the run.

  - before the reviewer starts and before every gate round starts, a
    `## Base overlays` section when the branch
    diff against the base holds any changed file after skipping every path
    under `.slicer/` or `landed-changed/` (S620, adj 600, adj 610). These paths
    are removed before the section test, sorting and limits, including
    `.slicer/config.json` and `.slicer/relay-roles.json`. For each non-test Go file,
    in sorted order and at most 20, ork writes the file's base version
    (`git show MERGEBASE:path`, the merge base Direction uses) to
    `TMPDIR/base/path` and `TMPDIR/overlay-N.json`, `{"Replace": {"WORKTREE/path":
    "TMPDIR/base/path"}}`, in that role's own process temp directory. The gate's
    overlay files are separate from the reviewer's (S594, adj 633, adj 637). A file
    the base lacks (new in the slice) maps to `""`, which `go` reads as a file
    that does not exist; no base copy is written. ork first runs
    `go -C WORKTREE vet -overlay TMPDIR/overlay-N.json ./DIR` for each overlay
    with a two-minute timeout (S593). Any non-zero vet exit lists the file as
    `does not build: ERROR`, with the first three non-empty output lines,
    each limited to 200 characters, and a `git show` pointer instead of a test
    command. stderr takes priority over stdout; empty output gives the exit
    code. A vet that cannot run or times out leaves the test command in place.
    When a file's vet output names other changed Go files, including `_test.go`
    files (by full relative path, absolute path, or, in the vetted package's directory, the
    package-relative name, each followed by `:` and at the start of a line or
    after a space), ork adds their base versions to that file's overlay and
    vets again. It reads the whole vet output, not the first three lines, and
    repeats up to one round per listed file, stopping when no new changed file
    is named. It never adds an unchanged file. A test file new in the slice
    maps to `""`. The entry reads
    `- file (with other.go reverted too)`, after any new-in-this-slice marker.
    It gets a test command only when the final vet passes; otherwise it reads
    `does not build: ERROR` from the final output. The all-files fallback
    below is unchanged and still follows only when no single-file entry
    offers a command (S634, adj 630). When test files are reverted too, the
    entry says tests this slice added in those files do not run. Such an entry
    gets no automatic pass run and no "Passes in full" note (S594, adj 633).
    When that entry builds, it also offers `overlay-N-product.json`, reverting
    only the product file and keeping this slice's tests. Its indented command
    runs `go -C WORKTREE test -overlay TMPDIR/overlay-N-product.json -count=1
    ./DIR`. A test that needs a new symbol can fail to build; otherwise an
    assertion can show red. A new product file maps to `""`. ork neither vets
    nor automatically runs this overlay. Failed writes silently omit the line.
    No product-only overlay is written without a reverted test file or when
    the entry does not build (S643, adj 655, adj 664).

    (S900, adj 873, adj 875, adj 886): for each product file that is not new,
    ork also builds a copy that keeps every function body of the base but
    takes from the branch each signature the slice changed and each declaration
    it added (with the imports those need, unused ones dropped), writes
    `TMPDIR/overlay-N-api.json`, vets it and adds an indented "Base bodies,
    this slice's API kept" line with a `go test -overlay` command, or
    `does not build: ERROR`. It also follows an entry that does not build.
    A test of the new behavior or of a new call should fail with it, while
    tests that call a new helper still build. ork does not run it.
    *Proposed (S1046):* the intro says the line reverts this file only, so a
    test whose behavior lives in another changed file stays green, and that
    a function the slice added keeps its branch body; a failed API-kept line
    whose entry built points to the plain revert command.

    (S1433, adj 1018): the intro also says that a test which replaces a seam
    the slice's new call reads fails under this line only because the base
    bodies never call the seam, so the reviewer checks that the fake ran
    before counting that red as coverage. ork does not detect such a test.

    (S1064, adj 1026): after that step, for each of those files, ork rewrites
    the API-kept copy, or the base copy when there is none, so each call of a
    function or method of the same package that gained parameters passes
    `*new(T)`, the zero value, for each added one (`internal/engine/declmerge.go`,
    `wiringRevertSource`). Only calls whose argument count fits the base
    signature change. Any other signature change, an added variadic parameter
    alone, a selector on an imported package, a method name that two such
    methods share, and a call in another package are left as they are. When a
    call changed, ork writes `TMPDIR/overlay-N-wiring.json`, vets it and adds
    an indented "Wiring-only revert" line with a `go test -overlay` command, or
    `does not build: ERROR`. A test of what the call now passes should fail
    with it. ork does not run it. A failed write, or an API-kept copy that
    cannot be made, omits the line.

    For each remaining file, the section names
    one plain `go -C WORKTREE test -overlay TMPDIR/overlay-N.json -count=1
    ./DIR` command, so a read-only reviewer can run the package's tests with
    that file reverted and see a test the slice added fail. The intro tells
    the reviewer that an entry marked "reverted too" reverts more than one
    file (S644). It also tells the reviewer that a test which lists the
    package directory itself, for example with `os.ReadDir(".")`, reads the
    real disk and does not see an overlay file, so a probe for such a test
    swaps the source the test parses, in memory (S687). ork also runs
    each of these single-file test commands, except those reverting test files,
    sequentially with a two-minute
    timeout (S622, adj 618, adj 622). An exit-zero run adds "Passes in full
    with this file reverted: no test in the package fails for this change, so
    no test in this package covers it." after the command. After the importer
    step (S659, adj 723) the entry also gets "A test in a package that imports
    this one may still cover it: see the importer lines below." when at least
    one importer line is listed for that file, and "`./PKG` does not build with
    this file reverted, so code or a test there uses it." when a listed
    importer of that file failed vet (several packages are joined by ", ").
    *Proposed (S1068):* when the importer's vet output names a file of its own
    package that the branch also changed, its line says it does not build only
    because that file uses the changed API, in place of the vet message.
    Importers left out by the cap are not named, and an entry with no listed
    importer, or with the importer list failed, keeps the scoped note only.
    When a test reads the reverted file from disk with `os.ReadFile` (S715,
    adj 618), an exit-zero run adds instead "A test reads this file from disk
    with os.ReadFile and is unaffected by the overlay, so this entry does not
    say the package passes in full.", and neither the passes-in-full note nor
    the importer pointer nor the importer-does-not-build sentence; the importer
    lines themselves stay. The package run still happens once. A non-zero exit, timeout or failure
    to start leaves the entry plain. Every emitted overlay test command and
    every automatic single-file test run carries `-count=1`, including combined
    overlays and importer commands, so test results are never served from the
    cache (S620, adj 627). Failed-vet and unreadable-base entries,
    and the combined overlay, get no test run. It tells the
    reviewer to run one test per command with `-run NAME` and never to join
    test names in one `-run` pattern (S571). It also says a failed run is
    named by its `--- FAIL:` line and the first message line, so output cut
    off after them still counts as red (*proposed*, S854). *Proposed (S957):*
    it also says that a change to a value many tests compare byte for byte
    fails each of those tests, older ones included, at every assertion, so
    the reviewer matches fail names to the Failing tests. *Proposed (S1078):*
    it also says that a test whose fake commands answer with a fixed sequence
    of replies can fail at an earlier step when the reverted file changes the
    number of calls, so the reviewer reads the first failure message. *Proposed
    (S1005):* it also says that a test can fail on the base only because a hook
    or callback it relies on is nil or never called there, so the reviewer reads
    the first failure message before counting the red. An entry for a file
    whose package's tests run go build, go run or go install themselves ends
    with an indented Inconclusive line, because that inner build ignores
    -overlay (S1636), and such an entry also gets no "Passes in full" note
    (S1639). The entry for `internal/clitest/clitest.go` ends with a line
    saying that the fakecli binary is built without the overlay, and it gets
    no "Passes in full" note (S1722). Each built entry also gets indented
    per-test commands for changed test files in the product file's directory,
    excluding test files reverted in that overlay. The form is
    `go -C WORKTREE test -overlay TMPDIR/overlay-N.json -count=1 -run TestName
    ./DIR`, with the unanchored test name (S643, adj 669). Files are sorted;
    names follow source order. Only top-level Test functions with one parameter,
    no results and no lowercase letter after Test qualify; methods and TestMain
    are excluded. Unreadable or unparseable files silently add no lines. The
    section lists at most 20 existing-test lines in total, then says how many were
    left out. (S900, adj 883): lines for tests this slice added to the file
    (ones the base version lacks) come first and have their own cap of 20.
    The intro names this priority when an added test line is listed. An
    unreadable base leaves the tests in source order under the existing cap,
    with no changed tests. A candidate named by the slice's Failing tests, or
    whose body differs from the base, narrows the entry to the added, named and
    changed tests, and the entry then says how many other tests it left out,
    because the slice's Failing tests do not name them and their bodies match
    the base (S1180, adj 1294).
    A test that passes on the base by design (a guard against
    over-skipping, a test that asserts that something does not happen, or a
    guard against a bug only the slice's own new code could add
    (S1039, adj 911))
    marks itself with a `// ork:passes-on-base` line in its doc
    comment (S682, adj 732; S775, adj 801). ork reads the marker with `go/parser` and
    `go/ast`, from the doc comment of a qualifying test function only; the
    marker on a helper, a method, a `Testlower` function, a detached comment or
    inside a function body counts for nothing. A marked test's `Test` line ends
    with ". Passes on the base by design: it guards against over-skipping,
    asserts that something does not happen, or guards against a bug only this
    slice's own new code could add, so green with the file reverted is expected."
    and the command is unchanged.
    When at least one such line is listed, the section intro adds one sentence
    saying that a `Test` line that ends with the guard note is meant to stay
    green with the file reverted; with no listed marked line the intro is
    unchanged. A marked test in a reverted test file, or left out by the cap,
    is not listed and adds neither note nor sentence. ork does not run the
    marked test. *Proposed (S917):* the implementer prompt tells the
    implementer to write the marker on such a test.
    A test that reads the reverted file from disk is unaffected by an overlay,
    which replaces a file for the compiler only (S715). ork finds it with
    `go/ast` on a qualifying test function's body only, without typechecking:
    a call of the selector `os.ReadFile` with one argument that is a string
    literal, where `path.Clean` of the slash form of the unquoted text equals
    the base name of the reverted file (`a.go` and `./a.go` match `a.go`; `b.go`,
    `x/a.go`, a non-literal and a concatenation do not). A call nested in a
    function literal in the body, such as a `t.Run` closure, counts; a call in a
    helper, a method or another function, or inside a comment, does not. ork
    scans every qualifying test of each changed test file in the product
    file's directory that this overlay does not revert, including tests the
    20-line cap leaves out, and not unchanged test files, reverted test files or
    another directory. Such a test's `Test` line ends with ". Unaffected by
    overlays: it reads this file from disk with os.ReadFile, so the overlay does
    not change what it sees." before the guard note when it also has one (the
    guard note then follows after a space, not a second period). The mark does not
    depend on the run: it stays when `go test` exits non-zero or the entry's
    tests do not run. When any built entry has such a test, the intro adds, next
    to the guard sentence, "When a test reads the reverted file from disk with
    `os.ReadFile`, it is unaffected by the overlay, and the entry does not say
    the package passes in full." The detection is per file: the sentence and the
    mark apply to the entry of the file the test reads, and another file's
    entry keeps the passes-in-full note. Each built entry also gets indented `Helper` lines after its
    test lines for the helper functions the slice added to those same changed
    test files (S675, adj 727: per entry). A helper is a top-level function
    that is not a method and that go test does not run: it excludes TestMain,
    init, and any Test, Benchmark or Fuzz name, and any Example name, with no
    lowercase letter after the prefix, so `Testlower` counts. A function the
    base version of the file also declares is not new and is dropped; a test
    file new in the slice counts all its helpers as new. Test files reverted in
    that overlay are skipped, since their helpers would not exist there. The
    line reads "Helper `NAME` (`PATH:LINE`): `SIGNATURE`", where the signature
    is the source from `func` up to the body's opening brace, joined on one
    line, and names follow source order. Unreadable or unparseable files (and
    an unparseable base version) add no line. At most 20 helper lines are
    listed in total, counted apart from the per-test lines, then the section
    says how many were left out. The lines are advisory: a probe test in the
    same package may call them. This command guidance appears only
    when at least one single-file test command remains (S593). In that case,
    ork also runs `go -C WORKTREE list -e -json ./...` once with a two-minute
    timeout and reads the module packages (S620, S628, adj 611, adj 617).
    Direct importers of each reverted file's package, including `TestImports`
    and `XTestImports`, get `- Importer` lines after the Go entries. Each uses
    the same overlay as that file and is vetted separately before a test
    command is offered; a non-zero vet exit gives `does not build: ERROR`
    instead. An importer's vet result also feeds the file's pass note (S659).
    Self imports and transitive imports are excluded. Importer
    lines are sorted by file then package, deduplicated per file, capped at
    20 across the section, with a count of lines left out (adj 625). When no
    single-file overlay builds, ork does not list importers. A failed list,
    timeout or invalid JSON adds one advisory incomplete notice; each file's
    own package command remains. When at least
    two overlays were written and every one fails vet, ork writes
    `TMPDIR/overlay-all.json` reverting all those files, vets it over their
    packages, and lists it as a final entry with a test command (or
    `does not build: ERROR`) (S596, adj 588). It says how
    many files past 20 it left out. After the entries and left-out counts, a
    paragraph quotes a sample from the first failing overlay vet, including
    closure rounds, importer checks and the combined overlay. It uses the first
    non-empty line not starting with `#`, limited to 200 runes, with pipes changed
    to slashes and backticks to apostrophes. Exit-code fallback output supplies
    no sample. When no vet fails, there is no sample paragraph
    (S643, adj 632, adj 663, adj 669). A path that is absolute or holds `..` is
    never written. A failed diff read or `git show` (other than path not in
    base) adds an incomplete-check notice that tells the reviewer to run `git
    show` itself; when the diff itself cannot be read, the notice says to trace
    the base version of each changed file, not only each Go file. When the diff
    holds any other changed file (a non-Go file or a `_test.go` file), the
    section lists each as `- Other file` with its path and its own
    `git -C WORKTREE show MERGEBASE:path` command, in sorted order, at most 20.
    A separate notice counts other files left out. A file the base lacks is
    marked "new in this slice, no base version", without a command. Invalid
    paths and failed reads join the incomplete-check notice. A diff with only
    other files gets this list without Go overlays, vet calls or the Go intro.
    When every changed Go file is a `_test.go` file, it adds a paragraph before
    the closing guidance: a base overlay cannot isolate the product change
    because the tests are part of the change; read each file's base version
    with `git show` instead (S622, S623, adj 618). A diff with no Go file gets
    no such paragraph.

    In the test-only case, when the slice's Check has an entry that says to
    delete anchored lines of a non-test Go file (the word delete and
    `PATH.go:N`, `PATH.go:N-M`, or a list of several ranges such as
    `PATH.go:N-M,N-M`), the section lists a `Mutation` entry for each such anchor, with a
    ready `go test -overlay` command, before that paragraph. One overlay deletes
    every range of its anchor together. ork writes the copy of the worktree file
    without those lines and the overlay under the role's temp directory, and runs
    `go vet -overlay` on it first. It does not run the tests. A range the file
    does not hold, an unreadable file or a vet failure gives an entry with no
    command (S697, adj 743). An anchor whose ranges are out of order or overlap
    is left out.
    *Proposed (S869):* in the test-only case the section also lists a Focused
    test line for each Test function the slice added to a changed test file
    (one the base version lacks), with a ready
    `go -C WORKTREE test -count=1 -run NAME PKG` command, at most 20, before
    the closing paragraph, so a reviewer can rerun a test the implementer's
    mutation table names.

    (S949, adj 904): the implementer, lead and part prompts ask for one line
    per mutation and test, `Mutation: TEST | PATH:N-M deleted | red`, or
    `PATH:N-M,N-M deleted` when several ranges go together. In the test-only
    case ork reads the newest implementer report (else the lead's), marks
    each Focused test line the table names with the deleted range, and lists
    an Implementer mutation line for each deletion with a ready
    `go test -overlay ... -run TEST PKG` command, built and vetted as the
    Check's Mutation entries are. A mutation line that is not a line deletion
    of a product file is listed as written, with no command. (S1808, adj 1212,
    adj 1213, adj 1214) ork reads the `Test run: COMMAND` lines of each
    implementer report, runs each one that equals a Check row, or a whole Check
    line ork runs, of the slice outside the sandbox, and returns the result in
    the next round's brief as a `Test runs` section (`internal/engine/testrun.go`, `parseTestRuns`).

    (S900, adj 876): for each changed test file in a package with no product
    entry, ork writes `TMPDIR/overlay-fixture-K.json`, a copy of the test file
    whose changed non-test declarations (fixture tables, helper functions,
    types) have their base text again while every Test function and every new
    declaration is kept. Receiverless init functions stay as on the branch,
    since their names are not unique within a file. ork vets the copy and
    lists a Fixture revert line with a
    `go test -overlay` command and a Test sub-line for each test the slice added,
    then for each existing test the slice names or changes (adj 1294), at most
    20 of each across the section. When such an existing test is listed, a
    sub-line says how many of the file's other existing tests were left out.
    A vet failure lists
    `does not build: ERROR` without a command or Test sub-line. Separate
    notices count fixture entries and Test sub-lines left out. This block
    precedes the test-only paragraph; the Focused test lines are unchanged.
    ork does not run these tests. (S943, adj 903): in a test-only change, a changed test file that is in the base and whose package gains a Test function in another changed test file also gets a Test file revert line: ork writes the whole base file and an overlay under the temp directory, vets it, and lists the command with a Test sub-line per added test, so a reviewer can run a guard test against the base file with no redirect. For each test the slice added whose body, or a same-file function it calls, runs `exec.Command`, `exec.CommandContext` or `os.StartProcess` or holds a `#!/` string, ork runs (S1270, adj 978) `go test -v -count=1 -run '^NAME$'` on the worktree, at most five per section with the two-minute timeout, and lists a test that passed in (0.00s) under a Fast tests that launch a fake process paragraph with its PASS line and the rerun command; a failed, skipped or slower run adds nothing.

    S1421 (adj 1015, `engine.fix-round-overlay`): at the start of each implementer fix round (round 2 on; not the finish round or a part) ork writes the worktree to a git tree through a temporary index (`git add -A`, `git write-tree` with `GIT_INDEX_FILE`) and saves its id as `roles[].start_tree`; the worktree, its index and refs are unchanged. The reviewer and the gate then get a `## Fix round overlays` section after Base overlays: for each non-test Go file changed since the newest fix round's tree (the first attempt's, when a retry of that round ran), at most 20, an overlay that reverts only that round's change, vetted, with a `go test -overlay` command and a Test sub-line for each test added in that round. *Proposed:* a failed tree write leaves the section out; a failed read later says the check is incomplete; neither blocks the run.

    *Proposed (S1436):* reviewer and gate rounds also save `roles[].start_tree`. A resumed gate gets a `## Changed since your last report` section that lists, with status letters, the files that differ between the tree of its session's last ok round and the current worktree, tracking files left out, at most 100. A failed read says the check is incomplete and does not block the run.

    The section ends with a paragraph: the overlays cover non-test Go files
    only; other changed files are not overlaid. A .NET diff (no Go file, and a
    `.cs` or `.csproj` file) gets a sentence instead: a .NET slice has no
    overlay or revert command, and the base-version `git show` guidance follows
    it (adj 1223). It adds that `git
    grep` is not on the read-only list. No `git grep` entry was added, because
    `git grep -O` can run a program (S592, adj 594, `roles.reviewer-git-grep`).
    When the running ork binary is behind main for the project (the daemon's
    `behind_main` signal), the section opens with one line, "Note: an ork
    binary older than this slice's code made this list, so it may offer
    commands that do not build." (S598, adj 591), only when the section lists
    Go entries. The failed-diff-read notice and a brief with no section do not
    get it. When the slice's changed paths include
    `internal/engine/baseoverlay.go`, the section also carries a note, after
    the older-binary note when that applies, that the running binary predates
    the slice's change to the code that builds the section and that lines the
    slice adds are not in the list; it appears whether or not the binary is
    behind main (S702, adj 741). A changed `baseoverlay_test.go` alone does not
    trigger it. The section is advisory and never
    blocks the run. The gate and the architect get none;
  - before the reviewer starts, a `## Go module imports` section when the
    worktree has a `go.mod` (S589, adj 590, `roles.probe-import-paths`). ork
    reads the file and lists each `require` path (block and one-line forms,
    direct and indirect) in file order, once, with no version, `replace`
    target or module path, so a probe test imports a library by the path the
    module uses (for example `charm.land/bubbletea/v2`). No `go.mod`, or none
    with a require line, gives no section. A `go.mod` that cannot be read
    gives a notice that tells the reviewer to read it itself. The section is
    advisory and never blocks the run. The gate and the architect get none;
  - before the reviewer starts, a `## Untested call sites` section when a new
    function is called directly by tests while no test reaches the function
    around any of its product call sites (S564, adj 573,
    `review.untested-call-site-check`). A deterministic Go step parses the
    changed non-test Go files at the merge base (`git show MERGEBASE:path`,
    the merge base Direction uses) and every Go file in the worktree with
    `go/parser`. A function is new when its directory and key (`Recv.Name`,
    or `Name` for a plain function) are absent from the base version of the
    changed files; a file the base lacks is all new. A name is reached when a
    function declared in a `_test.go` file calls it, or when a product function
    with a reached name calls it, until nothing changes. A new function is
    listed when a test calls it directly, it has a product call site outside
    itself, and no product call site sits in a function whose name is reached.
    The section names the function, each call site with its enclosing
    function, and the test files that call it directly. It lists at most 20,
    sorted by path then name, and says how many it left out. The check goes by
    names, but selector calls on a `*testing.T` parameter (including parameters
    of function literals) do not count as calls. Shadowing is ignored. When a
    reached product call-site name is declared more than once in the worktree
    and hides a finding for a new directly tested function, the section adds
    a "Names the check cannot tell apart" paragraph, even if no function is
    flagged. It lists each name and all its declarations, tests included,
    sorted by file then key; names are sorted alphabetically. Base overlays
    and Untested call sites share one branch diff read per reviewer round.
    The check uses no other type information and measures reach per
    function, so it misses a call site in a reached function on a branch no
    test takes. A failed diff read or `git show` (other than path not in
    base), an unreadable file or an unparseable file adds an incomplete-check
    notice. The section is advisory and never blocks or pauses the run. The
    gate and the architect get none;

    *Proposed (S965):* an Unreached changes section runs the tests the slice
    added, in each package that also holds a changed product file (at most 3
    packages), with `go test -covermode=set -coverprofile`, and lists each
    changed product line range none of them reaches, at most 20. A new file
    that is not committed yet has no diff, so each of its lines counts as
    changed. *Proposed (S1416):* a test the slice changed counts too; *Proposed (S1779):* ork also runs the slice's tests in packages that directly import a listed package (at most 3, in sorted package order) with `-coverpkg` for the listed packages, and a line says when they reach its range or part of it (`internal/engine/unreached.go`, `unreachedChangesSection`). It is
    advisory and never blocks the run. A listed range names an older test of the package that calls its function (S1741), and older tests that reach a listed range by any path are not counted (S1337, adj 1360). *Proposed (S1828):* a range wider than its changed lines also names them, and quotes the line when only one changed, up to 200 runes (S1838). A range whose lines hold a `pkg.Name` token that the slice's Implement names in backticks also says the spec names it, so a test should reach it (S1374, adj 1380). *Proposed (S1700):* a range whose changed lines `git diff -b` does not count as added says they are only re-indented or re-spaced, not new (`internal/engine/unreached.go`, `unreachedChangesSection`).

    (S1747, *proposed*): when a branch adds a `git worktree remove` in Go code, the reviewer brief lists each `filledTree(` call under `## Runs that share a worktree path` (`internal/engine/sharedtree.go`, `sharedTreeSection`). The list is advisory.

    (S1415, adj 1397): the reviewer brief lists, under `## Other callers`, each package-qualified call in a changed Go file whose callee is a top-level function of another package of the module and has a caller in an unchanged file. Each row names up to 3 of those unchanged callers, including callers in the callee's own directory that call it without a package name. The list is advisory and never blocks the run (`internal/engine/othercallers.go`, `otherCallersSection`).

  - before the reviewer and the gate start, a `## Stale doc references` section
    when `docs/` still names a command that the branch removed from role
    prompt text (S569, adj 598, adj 599, `review.stale-doc-command-name`). A
    deterministic step reads `git diff --unified=0` of `internal/roles`
    against the merge base (test files excluded), which covers the prompt
    files and the prompt text in `roles.go`, and keeps the removed lines. A
    command name is the first two words of a backticked span in a removed
    line, when both are lowercase words (`adj check`, `slicer show`,
    `go test`); a span with a flag or an uppercase second word, or with one
    word, gives none. Every name in a removed line is searched, even if the
    diff adds the same name back elsewhere. The step then searches every
    regular file under the worktree's `docs/` for each name as literal,
    case-sensitive text, where the characters on both sides are not letters,
    digits, `_` or `-` (a name at the edge of a line matches). The section
    lists each `docs/file:line` hit with the names matched on it, sorted by
    file then line, at most 20, and says how many it left out. It has no
    section when no removed line gives a name, or when `docs/` has no hit and
    no unreadable file. A failed merge-base or diff read, or an unreadable doc
    file, adds an incomplete-check notice. The section is advisory and never
    blocks or pauses the run. The reviewer and the gate get it and the
    architect gets none. The reviewer round shares its branch read with its
    other sections; the gate round makes its own;

  - *Proposed (S1806):* the reviewer and gate briefs include `## Format characters`
    when added source lines contain Unicode format controls or the diff cannot
    be read (`internal/engine/formatchars.go`, `formatCharsSection`). It lists
    up to 20 lines with paths, code points and visible markers. The check is
    advisory and does not block the run.

  - *Proposed (S1817):* reviewer and gate briefs include `## Whitespace drift`
    when spacing changes between adjacent tokens both paired lines keep, or the
    branch diff cannot be read (`internal/engine/wsdrift.go`, `whitespaceDriftSection`).
    In a hunk whose removed and added line counts differ, only a space lost after
    a comma between the same two items is flagged (S1855, *proposed*). Added or
    removed words alone are not flagged (adj 1185). The check is
    advisory and does not block the run.

  - *Proposed (S1438):* reviewer and gate briefs include `## Repeated comment blocks`
    when one added line has a comment block directly above it and an equal
    block directly below it (`internal/engine/repeatcomment.go`,
    `repeatedCommentSection`). Lines match after trimming spaces. The section
    lists up to 20 findings with paths and line ranges. The check is advisory
    and does not block the run.
    The check reads `.go`, `.cs`, `.js` and `.ts` files with `//` comments, and `.py` and `.sh` files with `#` comments (adj 1425).

  - *Proposed (S1139):* reviewer and gate briefs include `## Ported regexps`
    when a changed Go regexp has fewer literal characters than the Python
    regexp of the same name (`internal/engine/portedregex.go`,
    `portedRegexSection`). Names pair after lowercasing, dropping underscores
    and one trailing `re`; a name found in two Python files, or twice in one
    file, is skipped, and so is one whose only definition the check cannot
    read (adj 1275). The Python files are the `.py` files the slice
    cites, the `.py` files directly in a cited directory, and the `.py` files
    that a backticked word names in the worktree or under `.scratch/`. A slice
    that cites no Python source gets no section (adj 1276). A dropped character
    is a literal (an ordinary character, an escaped punctuation character or
    space, a hex code or a single class member) that the Go pattern has fewer
    times than the Python pattern; extra Go characters are not reported. The
    check is advisory and does not block the run.

  - *Decided (S1357, adj 1371):* reviewer and gate briefs include
    `## Duplicate functions` when a changed Go func has the same body as a func of
    the package the slice targets, under any name (`internal/engine/dupfuncs.go`,
    `duplicateFuncsSection`). The target packages are the worktree directories
    that the slice's Files and Implement sections cite, except a directory that
    holds a changed file. Bodies are compared as token sequences, so whitespace and
    comments do not matter, and a body under 12 tokens is not compared. At most 20
    findings are listed. The check is advisory and does not block the run.

  - before the reviewer starts, a `## Timed events` section built from the
    `Timed event:` lines of the newest implementer report (S769, adj 800,
    `roles.reviewer-timed-events`). The implementer writes one line for each
    timed event the slice records (a span that opens and closes, such as a
    wait, hold or timeout): `Timed event: NAME | opens: FUNCTION PATH:LINE |
    closes: FUNCTION PATH:LINE`, anywhere in the report, after an optional
    list marker, with no `|` inside a value. FUNCTION is the function whose
    body starts or stops the event. The section says ork did not check the
    lines, tells the reviewer to read each named function and check that the
    event opens and closes where the Owner decisions or the slice text say
    (a mismatch is a `[fix]`), and lists `NAME: opens in WHERE; closes in
    WHERE` for each line in report order. A `Timed event:` line that does not
    match the shape is listed as written under a note that ork could not
    parse it. A report with no `Timed event:` line still gives no Timed events
    section. The reviewer then gets `## Friction event`, which says
    `The diff opens a friction event.` or `The diff opens no friction event.`
    The scan checks added lines kept by `decisionDiffLines` for the literal
    `OpenFriction(` text, outside test files, `.slicer/`, `decisions/` and
    `landed-changed/`. A comment containing that text matches; a call split
    across lines does not. The explanation is `An added line outside a test
    file calls OpenFriction. A memory-only wait does not. ork did not check
    further. This note is advisory and never blocks the run.` Any unavailable
    read instead gives `Check incomplete: the branch diff against the base
    could not be read.` and `Whether the diff opens a friction event is not
    known. This note is advisory and never blocks the run.` The reviewer
    prompt uses this result: an opening makes the missing Timed events section
    a `[fix]`; no opening leaves a memory-only wait outside that finding; an
    incomplete check does not yield that finding. The reviewer does not decide
    whether a memory-only wait is a timed event. Both sections are advisory
    and never block or pause the run. The gate and the architect get neither;

  - before the reviewer starts, a `## Possible duplicate tests` section
    (S1905, adj 1116, adj 1617, `internal/engine/duplicatetests.go`,
    `duplicateTestSection`)
    flags a new test whose every red mutation in the newest implementer
    (else lead) report's mutation table also reddens another new test of
    the slice, naming the first such covering test. The first eligible
    cover must have a strict superset of the candidate's mutations or
    precede the candidate in file and source order, so with identical
    mutation sets only the later test is flagged. The section says ork
    did not run the tests or check that the table is complete, and is
    advisory: the reviewer reads both tests and reports a `[fix]` to drop
    or merge one only when it repeats the other.

  - before the implementer, reviewer and gate start, a `## Decision keys not found`
    section lists keys cited as owner decisions in added branch lines when
    `adj check` reports `not found` (S537, `review.decision-key-citation`).
    Citations use a lowercase dotted key after `owner DATE`, `adj N`, or
    `adj`, with optional backticks, brackets or parentheses. Citation phrases
    are case-insensitive. The check reads the diff against the merge base and
    scans new files absent from its headers. A listed path that is gone from
    the worktree, deleted or renamed away, adds no notice, since its added
    lines are already in the diff (S1813).
    It skips `.slicer/`, `decisions/` and `landed-changed/`, and every
    `_test.go` file, whose citation-shaped test fixtures are not citations
    (S652). It skips nonregular, binary or over-1-MiB new files. Missing evidence adds an
    incomplete-check notice. When the running binary is behind main, a section
    with listed keys opens with an older-binary note, and each key names the
    files that cite it (S657, `review.decision-key-older-binary`). The note
    gives the same warning as the Base overlays note and does not run the
    slice's own code. A section with only an incomplete-check notice has no
    note. The section is advisory and never blocks or
    pauses the run; the architect gets none. The implementer's section is
    built on every implementer round from the tree as it stands then, so a
    first round sees only what is already in the worktree (S651,
    `review.advisory-before-review`);
  - before the implementer, reviewer and gate start, a `## Spec text calls a decided key
    open` section names spec headings and lines that cite a bracketed or
    backticked key and say `open`, `undecided`, or `not decided` on the same
    line, when `adj check` reports `decided` (S537, `review.spec-open-key`).
    Open wording inside key citations does not count.
    It scans the lead, boundary and section bodies and gives the decided
    record's id. Failed checks add incomplete-check notices. Both sections
    require adj and share one check per key per role round, separately from
    Decision changelog paths. The reviewer and the gate reuse their round's
    branch read; the implementer round makes one branch read of its own for
    the two sections.
    This section is advisory and never blocks or pauses the run; the
    architect gets none. The implementer cannot edit the spec, so it
    states in its report any hit it cannot fix (S651). An Implement step
    with this proposed-until wording is a pre-start hold (S735), and this
    advisory section is unchanged. A project without
    adj gives the implementer neither section, and the implementer round
    then makes no branch read for them;

  - before the implementer, reviewer and gate start, a `## Proposed text
    cites a decided record` section lists added lines that say the word
    *Proposed* (S738). The same three roles get it as the two sections
    above (adj 721). The lines come from the same source as
    `## Decision keys not found`: the added diff lines plus the full lines
    of untracked new files, with the same path skips. The line must say
    `proposed` as a word outside any cited key (`reproposed` and a word
    inside a key do not count) and cite a record in a sentence that says it (S944, *proposed*: a citation in another sentence on the same line does not count). Text in a quoted anchor, and a double-quoted example after such as, for example, for instance or e.g., does not count, and a step that removes the Proposed marker (remove, drop or delete) does not say proposed (S1360). A citation is `adj N` or
    `decision N`, read with `adj show`, or `adj KEY`, read with `adj check`.
    Only a record that adj reports `decided` is listed; open and closed
    records are not. *Proposed (S1043):* each listed line gives the
    record's decided option (its first line, at most 80 runes), and a
    record whose key starts with `tool-feedback.` is marked as only filing
    the need, so the marker may stay. Each record is read once per role
    round, and the
    section shares the round's one branch read with the other branch
    section. A failed read adds a `Check incomplete` notice. A project
    without adj gives no section. The section is advisory and never blocks
    or pauses the run; the architect gets none;

  - earlier reports, when the role is not resumed. When a round section
    points to them and none are in the brief, the heading stays and says
    why (`internal/engine/brief.go`, `BuildBrief`). *Proposed (S1455):* when a brief holds no implementer report, the Review, UI pass, Architect review and Your part sections say so instead of pointing to Earlier reports.

  A tracking step denied to the implementer is a Deviation for the orchestrator,
  never a `[fix]` (`roles.denied-tracking-step`). The reviewer writes an untagged
  commentary line under section (C); the gate writes one "Deviation for the
  orchestrator" evidence line beside its criterion lines. Neither is a finding
  or starts a fix round.

  A Claude reviewer's allowlist comes from the ork build that started the run,
  so a slice's own permission change is not in effect for its reviewer. The
  reviewer's brief says so and asks it to hand a denied command to the
  orchestrator as an untagged line under section (C).

- **Report.** The role writes its final report to
  `~/.local/state/ork/runs/<run>/<role>-<round>.md` and exits
  (`role.report-io`). If the file is missing, ork uses the vendor JSON's
  final result text. ork reads a report file only when it is a regular file,
  and the read never blocks: a FIFO, a symlink or a device counts as no report
  file, and the result text is used, for every read of a role-written report
  in the engine and in the vendor adapters (S391, *proposed*). A read-only role cannot write the file, so its brief
  tells it to report in its final message, which ork saves to the report path
  (S256, *proposed*). ork validates the shape: the gate's first line, the
  test counts. The prompts ask for one line `Tests: N passed, M failed`
  in the implementer's and the gate's report, and for a final `## Owner
  needed` section in every report (`role.report-shape`); a report from a
  round that requires a Tests line (the implementer and part outside finish,
  and the gate) with none of its required lines has its missing-line
  problems combined into one diagnostic that says no report was found and
  quotes its first non-blank line, or says the text is empty; other shape
  problems can still follow it. The gate alone may
  instead report `Tests: relied on ork round results` when it ran no tests and
  relied on ork's round check; the approval card prints that line in place of
  counts (adj 635, 638). Either Tests form may start with a list marker (adj 636).
  The gate alone may add one more line, `Intended red: N failed`, for a run that
  fails by design: a base-overlay revert, a Mutation command or another probe
  the gate ran on purpose (S868); it may also start with a list
  marker, `CheckReport` reads it into `Report.IntendedRed`, and it is never
  added to the Tests counts, so it does not stop a PASS. Any other role's
  report ignores the line (adj 658). A gate whose only test runs are
  base-overlay runs reports `Tests: relied on ork round results` and puts the
  overlay failures on `Intended red: N failed`; `CheckReport` is unchanged
  (S740, S755; adj 658).
- **Resume.** For fix rounds and the lite gate, ork resumes a session from the same
  vendor and model where the vendor supports it. Otherwise it starts fresh with the
  earlier reports in the brief (`role.resume`). A claude-local or codex-local
  role never resumes (S1244, adj 960; S1634, adj 1095; narrowing adj 26): fix
  rounds, shape retries, answered questions and connection retries all start a
  fresh session (`runRound`, `freshLocalVendor`). A claude-local or
  codex-local implementer or part gets a `## Handoff` section
  after the slice instead of the earlier reports (`BuildBrief`, `Handoff`): the
  slice id, `git diff --stat HEAD` and `git status --porcelain` of the worktree
  read once when the round starts, a claude-local round's progress note path, and on a shape
  retry the refused report when it is at most 8 KB, else a line saying it was
  over 8 KB. The open findings stay in the round's own `Review findings` or
  `Checks failed` section. A claude-local implementer's stat read is also the
  S841 baseline. When the status read fails, the round pauses before any
  session starts (S1275, adj 975). A read-only claude-local role keeps the
  earlier reports.
- **Fresh local sessions** (S358, *proposed*; owner decisions 335, 347, 348 and
  the relay's progress-permission and restart-record answers): a claude-local
  role whose current input context exceeds 70,000 tokens ends its session
  before auto-compaction. Cached input counts; output and cumulative usage
  do not determine the threshold. ork joins the old process before starting
  a fresh session without `--resume`. The brief carries the original brief,
  the role's progress note and `git diff --stat HEAD` from its worktree.
  A clean final result that races the threshold remains a completed round.
  The same role row, vendor slot, ledger step, heartbeat and 90-minute runtime
  watchdog span every session. Tokens and costs accumulate across sessions.
  Each restart adds an `{at, tokens}` entry to the role's `restarts` list.

  *Proposed (S841):* a claude-local implementer (parts and fix rounds
  included) keeps the stdout of `git diff --stat HEAD` read before each
  session starts. When a session ends at the threshold and the same command
  prints the identical text, the session made no tracked edit: ork starts no
  fresh session, records no restart, and ends the round on the error path with
  the error text `diff stat unchanged`. A later lineup row runs when that path
  already falls back; otherwise the run stops with a reason that contains the
  text. A differing stat keeps the restart and becomes the next session's
  baseline. Any other role keeps its fresh session whatever its stat.

  The first claude-local turn at or over 90,000 context tokens ends the round
  as an error exit (S1240, adj 961; `internal/engine/round.go`,
  `localHardTokens`): ork starts no fresh session, records no restart and keeps
  no session on the role row to resume. `ORK_LOCAL_FRESH_TOKENS` does not move
  this ceiling. ork learns a turn's context only after the turn, so it ends the
  round at the first such turn. One claude-local assistant message that streams
  more than 64 KB of text ends its session, and the result is an error exit
  with the reason `local message streamed over 64 KB` (adj 962;
  `internal/daemon/runner.go`, `localStreamCapBytes`); a new message resets
  the count, and cloud streams are not capped. Both error exits fall back to
  the next lineup row when one exists (S1238). *Proposed (S1240):* a session
  whose first turn is already over the fresh threshold ends the round with the
  reason `local prompt is N tokens, over the 70,000-token threshold` and no
  restart, because a fresh session would start from the same prompt. The
  round's first context is kept as the role's `prompt_tokens`. A local round also records its input, cached and output tokens, its time to first model output, its output tokens per second, the local roles running when it started and the model id the server reported (S2136; adj 1416 counts running local processes, adj 1417 ends the first-event time at model output, adj 1408 reads the served id from the stream and codex-local records none), and `ork show RUN` prints them, except the served id, which `ork stats --usage` lists. The fresh
  session after a threshold restart starts from the original brief, which holds
  the S1244 handoff, with the progress note, the read log and a new diff stat
  after it.

  Cloud roles keep their existing behavior. Other local adapters do not yet
  expose the per-message context signal used by this Claude-specific change.

  The role replaces a short note after each step: done, next and open problems,
  at `RUNDIR/tmp/progress-ROLE.md` in the run's state directory (S361,
  adj 347). ork creates no project `.scratch/` directory for this note.
  The brief explicitly allows
  that one file outside the worktree, including for a read-only local role. For
  the claude-local implementer the workspace limit itself names the note beside
  the temp directory and the report path.
  The adapter adds its directory with `--add-dir` and grants only an exact
  absolute `Edit(//path)` rule, escaping path-pattern characters. Claude's
  Edit rules cover both Edit and Write; `Write(path)` rules do not match
  ([vendor permission rules](https://code.claude.com/docs/en/permissions#writepath-globpath-and-greppath-rules-dont-match)).
  The fixed read-only allowlist otherwise stays the same; the brief keeps the
  tree read-only. Report writing rules stay the same. A missing or unreadable
  note is named in the restart brief. Note reads use the bounded regular-file
  guards used for reports, refusing links and special files. ork retains the
  note for later sessions; it is a run artifact, outside run.json.

  *Proposed (S371; owner decisions `roles.local-read-log-content` and
  `roles.local-read-log-reuse`, 2026-11-16):* ork keeps the read log of a
  claude-local role, because a local model does not keep the note's anchor log
  (S304 trials 3 and 5). The approval point already sees every call; each
  allowed Read or Grep is appended to `RUNDIR/tmp/readlog-<role>-<round>.txt`
  for attempt 1, or `RUNDIR/tmp/readlog-<role>-<round>-attempt-<n>.txt` for a
  later attempt (S864, *proposed*), from
  the call alone. A Read is one line `path:start-end` (a Read without a limit
  is the whole file from its offset, at most the role's Read cap: 150 lines
  for the implementer and 500 for a read-only role); a Grep is one line
  `pattern in path`, with no hit count, since the hook does not see results.
  A path in the worktree shows relative to it. A denied call is not recorded.
  A retry starts its own log and no longer removes an earlier attempt's log
  (S864, *proposed*). The restart brief adds a
  `## Already read` section after the progress note and before the diff stat:
  "You already read these; do not read them again unless you are about to edit
  that range.", then the entries merged. An entry that repeats shows once, at
  its newest place, newest last, and at most the newest 80 remain. A role that
  read nothing gets no section. The log does not replace the note; ork's
  record does not depend on the model. Cloud roles have no read log and their
  briefs and run directories do not change.

  *Proposed (S811):* `ork api outline` and `ork api sym` are read-only. Each
  prints at most 150 lines. Every role brief names both commands. An allowed
  call is one read-log line, `outline PATH`, `sym NAME` or `sym NAME in PATH`.

  *Proposed (S969):* `ork api outline` also reads a Python file: top-level
  functions and classes, and the methods of a top-level class as `Class.name`.
  `ork api sym` finds them too, with `Class.name` for a method, and its walk
  skips `.venv` and `venv`. Files resolution stays Go and Markdown only,
  `ork api refs` stays Go only, and `ork api changed` lists a Python file by
  path only. It is a line scanner in `internal/codemap`,
  not a Python parser, so ork adds no dependency.

  *Proposed (S1538):* `ork api outline` also reads a JavaScript file: every named
  function, as `function NAME(` or a `var`, `let` or `const` set to a function or
  a braced arrow, at any depth. It is a line scanner in `internal/codemap`
  (`jsItems`); `ork api sym` and `ork api refs` do not read `.js`. *Proposed (S1798):* `ork api outline` and `ork api sym` also read `.cs` files: types, constructors, methods and properties, and `ork api changed` lists those members. A changed `.xaml` file is listed by path only, and `ork api refs` stays Go only (`internal/codemap/codemap.go`, `csItems`). `ork api sym` also finds the positional parameters of a C# record as `Record.Param`, such as `BatchItem.RelativePath` (S1801, adj 1194; `internal/codemap/codemap.go`, `csParamItems`).

  *Proposed (S1610):* `ork api outline DIR` prints the outline of each Go,
  C#, JavaScript, Python or Markdown file directly in DIR, in name order, with
  `--match` applied to each; a file with no kept item is left out. The whole
  text is at most 150 lines, whole files are left out past that, and `--json`
  gives `dir`, `files` and `cut_files`. When the first file alone fills all 150
  lines and more files follow, its text is one line shorter so the cut note
  fits (`internal/codemap/codemap.go`, `outlineDir`).

  S826 (adj 862): the Helpers paragraph says the api commands read the
  current directory and take no `--root`, and that `--match` is for outline
  only. S1111 (adj 988): a Claude round whose run has a refs dir gets its
  path in `ORK_REFS_DIR`, and `ork api outline`, `sym` and `refs` read a path
  under that dir and no other path outside the current directory. The approval
  hook lets only those three commands name it. They print the absolute path
  for a file under that dir (adj 1023), and a worktree path stays relative.
  S1135 (adj 1273): a Claude round also gets the paths its slice cites outside
  the worktree in `ORK_CITED_PATHS` (*proposed*), one per line, and the same
  three commands may read a cited file or a path under a cited dir, printing
  absolute paths. The grant does not widen to the other files in a cited
  file's directory. One command reads from one root: its paths must all lie
  under the refs dir, or all under one cited root (a cited dir, or the parent
  of a cited file). Otherwise the working directory is the root, and the
  paths outside it are refused.

  *Proposed (S994):* when the implementer's or part's allowlist admits no ork
  api command, the Helpers section says so and points to Grep and ranged Read
  instead.

  *Proposed (S1082):* the Helpers section of a read-only claude or claude-local
  role also says that its allowlist admits each ork api command as one plain
  command, so the Done when bans on pipes, chains, rg and grep do not cover them.

  *Proposed (S804):* `ork api files ID` resolves the slice's Files anchors
  against the working directory: each path, its line count, and the symbol
  each cited range sits in now. It prints at most 150 lines and needs no
  daemon. *Proposed* (S1571): a path marked `(new)` that is already a file
  there prints with its line count, like any other existing file. The
  implementer, lead and part briefs carry a `## Files resolution` section
  with the same text. An allowed call is one read-log line, `files ID`.

  *Proposed (S1802):* in a monorepo the brief's Files resolution, Implement
  anchors and Files anchors moved read slice paths from the project folder
  in the worktree, not the repository root, so a same-named file at the root
  no longer causes a false stale-anchor report. The project folder is the
  brief's check directory when it lies inside the worktree; when it is empty
  or outside the worktree (for example the main-checkout fallback), resolution
  falls back to the worktree root, so slice paths are never resolved against
  the main checkout. `ork api files` still reads the working directory. See
  (`internal/engine/brief.go`, `briefProjectDir`).

  *Proposed (S924):* the implementer, lead and part briefs also carry a
  `## Implement anchors` section when an Implement step's anchor does not hold
  the text it quotes or names, with the line where that text is now in the
  worktree (the spec check's Citation anchors rule, S867, S891).

  *Proposed (S926):* the section also lists an Implement anchor that names a
  symbol whose Files line has a different range that does not contain it,
  and the reviewer and gate briefs carry the section too.

  *Proposed (S1081):* the reviewer and gate briefs carry a
  `## Implement exclusions` section that lists each Implement line saying
  "without" before a backticked value, so the reviewer checks the argument
  at the call site (`internal/engine/withoutclauses.go`, `withoutClauses`).

  *Proposed (S950, S954):* the spec-check brief carries a Files anchors moved
  after the spec section, and the implementer, lead and part briefs a Files
  anchors moved section, listing each Files anchor that commits since the
  slice's Files section was last written (slicer log edit Files or promote)
  moved, with its range now from git diff -U0, or changed inside, so it is
  re-read. *Proposed (S1070):* the diff's base is the commit the main
  checkout's HEAD held at that write, from its reflog, when the HEAD being
  diffed contains that commit, and otherwise, or when the reflog does not
  reach back, the newest commit dated before the write
  (`internal/engine/anchordrift.go`, `anchorBase`). *Proposed (S1031):* when a
  Files path has uncommitted changes in the worktree, the Files resolution
  section names it and says its ranges are read from the changed file, while
  the spec's anchors count lines in the committed file. *Proposed (S1170):* a
  new Files path under a testdata directory that a test lists, in a test file
  that calls exec.Command or exec.CommandContext, gets a Locked testdata
  paragraph that names the path and the test and says the test may require
  that directory to match generated output exactly (adj 1288). *Proposed
  (S1248):* a spec-named call whose name the worktree defines only with other
  letter case gets a Spec symbol case paragraph that names the spec's spelling,
  the defined spelling and the defining file, and says to use the defined
  spelling; a name with no definition in any case draws none (adj 1327).

  *Proposed (S1042):* when the Files bullet names Go symbols in backticks
  (every one since S1492, *proposed*), a full heading or the SNNN paragraph,
  a moved or changed line also gives each such target's current range from the
  checkout, and a moved line says when the shifted range does not hold all of
  it. *Proposed (S1157):* "the SNNN item" or "the adj NNN item" names that list
  item, found by its text, with its nested lines, and gives its current range
  the same way. *S1182, adj 1297:* a Python, JavaScript or C# bullet that names
  a symbol in backticks, bare or dotted, gets that symbol's current range the
  same way. Since S1473 (adj 1446), a moved line whose bullet names none of
  these also lists the symbols the checkout now has at the written range, at
  most three (*proposed*) (`internal/codemap/codemap.go`, `RangeTargets`).

  *Proposed (S885):* when no symbol contains a cited range, it names the symbol
  the bullet gives in backticks after the path (moved), or else each innermost
  symbol the range overlaps, at most three (overlaps), with its current range;
  a range that overlaps nothing and names nothing stays no symbol.

  *Proposed (S896):* Files resolution and `ork api sym` also find package-level
  var and const names, including entries of a grouped `var ( ... )` block.
  When a cited range sits in a symbol other than the one the bullet names,
  Files resolution prints the containing symbol and then the named symbol's
  current range (moved). *Proposed (S923):* a named symbol that lies wholly
  inside the cited range, such as a var block cited with its doc comment,
  is printed as holds with its range, not as moved.
  Outline, refs and changed are unchanged.

  *Proposed (S898):* when a Markdown range sits in a heading section at least
  30 lines long and more than three times the range, Files resolution also
  prints the paragraph (a blank-line separated block) that starts nearest the
  range's first line, with its range and its first line cut to 60 characters,
  so a stale paragraph anchor shows.

  *Proposed (S1060):* a paragraph that holds the whole range wins over a
  nearer start. A Go range in a func or method of that size gets a block
  line too: the innermost if, for, switch, select, case or func literal that
  holds the range, with its range and first line.

  *Proposed (S937):* when a Markdown bullet names a heading (its full text,
  at least 8 characters), `the SNNN paragraph` or `the adj N paragraph` after
  the path, and the cited range is not in that heading section or paragraph,
  Files resolution also prints the named target's current range (moved).

  *Proposed (S805, adj 822, `roles.spec-view-brief`):* `ork api spec ID` is
  read-only and does not dial the daemon. It prints one slice's sections and
  the status of every adj key they cite, with no 150-line cap. The spec draft
  and spec check briefs name the command and carry those key lines. Carve does
  not. An allowed call is one read-log line, `spec ID`. *Proposed (S834):* the
  text view leaves out a section with no body and a boundary that holds only
  the label, and `--json` keeps both. *Decided (S835, adj 863, `api.spec-intro`):*
  the key lines open with the command's own intro and carry no advisory line;
  the spec draft and spec check briefs keep theirs.

  *Decided (S812, adj 838, roles.changed-base):* `ork api changed` is
  read-only and does not dial the daemon. It prints the branch's changed files
  and the changed functions and tests by name and line range, at most 150
  lines. The base is the main checkout's branch, then the merge base with
  HEAD. The reviewer, gate and architect prompts and briefs name it. The other
  roles do not. A file under a `.slicer/render/` folder is listed by path only
  *Proposed (S1720)* (`internal/codemap/codemap.go`, `buildChanged`). An
  allowed call is one read-log line, `changed`. `ork api moved`
  (S1803, adj 1195) is its read-only sibling for the same diff: it compares
  removed and added lines as exact multisets (adj 1196;
  `internal/cli/apimoved.go`, `apiMoved`).

  *Proposed (S1053):* the reviewer and gate briefs also carry a Diff base
  section that names the merge base hash and says to diff against it, not
  against the base branch by name. It also says that the diff leaves out
  untracked new files and names `git status --short` to list them.

  *Proposed (S1080):* a brief for a read-only role on grok or grok-local
  names no `ork api` command and says not to run one, because Grok plan mode
  asks for approval before one and the prompt ends the run; read-only Grok
  roles get no allow rules (adj 486).

  *Proposed (S813):* `ork api refs NAME` is read-only and does not dial the
  daemon. It prints each use of a Go identifier as path:line with the
  enclosing function, at most 150 lines. Every role brief names it. An allowed
  call is one read-log line, `refs NAME` or `refs NAME in PATH`.

  *Proposed (S971):* `ork api refs PKG.NAME` keeps the uses written
  `PKG.NAME` and the bare uses of NAME in files of package PKG, so a common
  name such as `clitest.Main` can be told apart.

  *Proposed (S1076):* `ork api refs NAME --match TEXT` keeps the uses whose
  enclosing function name contains TEXT, case-sensitive, as outline's
  `--match` does. The Helpers paragraph says --match works with outline and
  refs.

  *Proposed (S1348):* `ork api outline PATH --match A --match B` keeps the
  items whose name contains A or B. `--match` is plain text, not a pattern,
  so `a|b` matches nothing and, unquoted, is a shell pipe that the approval
  hook asks about. Every brief's Helpers line says so.

  *Proposed (S1633):* `ork api sym` has no `--match`; its PATH arguments
  narrow it to the files or directories given, and the usage error for
  `--match` says so. Every brief's Helpers line says so.

  *Proposed (S851):* adj 867 (`roles.test-count-helper`, decided) chose
  `ork api tests [-run RE] [-count N] [PKG...]`. It runs
  `go test -json`, then `-run RE` and `-count N` when given, then the packages
  or `./...`, in the current directory, with a 30-minute timeout. It does not
  dial the daemon. It does not print go test's output. It prints
  `Tests: N passed, M failed`, then `Skipped: N` when any test was skipped,
  one `Failed: PACKAGE TEST` line per failed test, and one
  `Package failed: PACKAGE` line per package that failed with no failed test,
  at most 150 lines (adj 815). It counts top-level tests only; a subtest is
  not counted. `--json` prints the same counts and names. It exits 1 when
  go test does, and when go test cannot start. It and `ork api run-split` are
  the `ork api` subcommands that run a command; the others are read-only.
  `Bash(ork api *)` already allows it, so it needs no new permission. The
  implementer, lead, part and gate briefs name it. The reviewer, architect,
  UI, spec draft and spec check briefs do not. An allowed call is one
  read-log line, `tests` or `tests PKG...`. *Proposed (S938):* when go test exits non-zero with no failed test and no failed package, it adds a `go test exited N` line and the last 20 lines of go test's stderr (`stderr_tail` in `--json`).

  *Proposed (S976):* `--ci-path` runs go test with PATH set to a temporary
  directory of links to Go, git and system basics, without claude-local,
  claude, codex, grok, slicer or rg, as on CI, and prints a `PATH: CI-like`
  line first (`ci_path` in `--json`). `Bash(ork api *)` already allows it.
  Adj 908 decided to file this need.

  `--symlink-tmpdir` (S2073, adj 1299) runs go test with `TMPDIR` set to a
  symlink to a temporary directory and `GOTMPDIR` unset. It removes the link and
  its directory afterwards, prints a `TMPDIR: symlink to a temporary directory`
  line first (`symlink_tmpdir` in `--json`), and needs no new permission.

  *Decided (adj 1379, adj 1381, S1380):* `ork api run-split CMD` runs CMD in the
  worktree with no shell (`internal/cli/apirunsplit.go`, `apiRunSplit`). The
  daemon's Claude round environment holds the role's Bash allowlist in
  `ORK_ALLOWLIST` (*proposed*), one entry per line (`internal/daemon/runner.go`,
  `claudeRunner`); a round with no allowlist holds none. CMD runs only when
  `claude.ApprovalPolicy.Evaluate` allows the same command as a Bash call, so the
  subcommand adds no power and no allowlist entry. A denied command prints
  `not run:` and the reason and runs nothing. An admitted command prints
  `stdout:` with its stdout lines, `stderr:` with its stderr lines and
  `exit: N`, and exits 1 when N is not 0. A command killed by a signal or past its
  30 minute timeout keeps the output it printed and prints `exit: -1`; in text
  mode a `run-split:` line before the streams names the timeout. `--json` prints
  one object with `stdout`, `stderr` and `exit` instead, when a `--json` comes
  before CMD. A command that is not run or cannot start still prints its text
  line, not an object. `ork api worktree` refuses it.

  *Proposed (S363):* the claude-local implementer gets a shorter Work variant
  of the shared role prompt. Its resolved tool rules come immediately after the
  role line. Before any reads, it writes the progress note with done, next and
  open problems. Every few reads it appends an anchor log in the form
  `file:line symbol: purpose`, keeping those anchors when it updates the note.
  It trusts the spec check's anchors and symbol names instead of re-anchoring
  or editing the slice. It reads only what the current test needs, then writes
  one listed test, observes red, implements, observes green and updates the note
  before the next test. Mutation checks and the full suites run once after the
  last test: its Done when keeps each failing test as red then green and adds
  one item for the single mutation check and full-suite run. Its fresh session reads the note first instead of rereading the
  files in the anchor log. Without a readable, nonempty note, it starts at step
  1 and writes the note first. Cloud implementer briefs remain byte-identical;
  other local roles keep their existing prompts and restart instructions. *Proposed
  (S1245):* the local role prompt is its own file of at most 5,500 bytes
  (`internal/roles/prompts/implementer-local.md`, `LocalImplementerPrompt`), with
  the rules, the local Work steps and the report shape, and rare cases as one-line
  rules. *Proposed (S365):* before a spec check, the daemon builds each item's run
  plan and uses `engine.IsLocalRun` to identify local primary implementers.
  The spec check writes a `## Orientation ID` section after `## Owner needed`
  for each such item: quoted code to change, the nearest test to copy, file
  and line anchors, symbol names and a short plan. ork matches the heading's
  item ID without regard to case and ignores whitespace around the heading. It caps
  each whole pack at 300 lines and 12,000 Unicode characters, including a
  truncation notice when needed. It saves `orientation.md` in the item's spec
  directory and copies it into the run directory before launch, including queued runs.
  `round.go` loads that file for a claude-local implementer; `BuildBrief`
  places it under `## Orientation` after the slice. Cloud implementers and
  other roles receive no section. Missing packs preserve the existing launch
  and brief behavior. A new spec check removes old packs before running, so
  a failed check cannot leave its previous pack available. An item whose run
  plan cannot be built still gets its spec checked, without a pack request.
  Run and wave start requests pass their per-item lineup overrides to the
  spec check in the optional `lineups` field, keyed by item ID. Each value
  has the same shape as `RunParams.Lineup`; `items` remains unchanged.
  The daemon uses those overrides when planning the implementer. Poller
  checks without overrides use the matrix lineup. A cached verdict is stale
  for a planned local implementer when its spec directory has no
  `orientation.md`, so the spec check runs again to request the pack.
- **UI pass.** A read-only role with its own prompt (`ui.md`: 80x24, ASCII and
  monospace, clipping, key hints, and the renders it writes), the same for every vendor. It runs beside
  the reviewer on a slice that touches the UI (see the review state). Its
  lineup uses the project's `ui_pass_rows` list in order (S344). An empty
  list uses every "UI pass row (rNN)" named by rules, in rule order, once
  each (u10 names r14 today). The first usable row runs; the next is its
  fallback. The matrix labels these rows `reviewer`: ork keeps all listed
  and rule-named UI rows out of reviewer and gate chains, including defaults
  replaced by the setting. The contract JSON supplies the
  ledger role `ui`, with the task `ID ui`. In any fallback chain, an entry identical
  to the one before it is dropped.
- **Spec check.** A read-only role with its own prompt (`spec-check.md`) that
  runs once over a batch of slices before a wave (see the Check step of the
  Wave lifecycle). The owner may skip it for one CLI start with
  `ork run ... --spec-check off` or `ork wave start ... --spec-check off`
  (adj 473, `cli.spec-check-skip`). Only `off` is accepted, and it conflicts
  with `--questions` and `--answer`. The CLI prints
  `spec check: off (--spec-check off)` to its prompts writer and keeps the
  planned items for the usual confirmation. The TUI still runs the check.
  Skipping produces no new answers' decisions, local orientation pack or
  local carve; cached material remains available. The daemon still refuses
  open questions against the same spec and a local slice above size S
  without its filed slivers. A claude or claude-local spec check may run
  `slicer refs ID` and `slicer refs ID --root ROOT` for each slice it checks,
  and no other `slicer refs` form; `--fix` stays denied (S1121, S1781). It
  may also run `git --version`, exactly, to confirm git is there (S1133), and
  *proposed (S1513)* a claude or claude-local spec check may also run
  `git worktree list`, plain or with `git -C` on the folder it runs in, and no
  other `git worktree` subcommand. *Proposed (S2176):* a claude or claude-local
  spec check and spec draft may run
  the slicer and adj commands that only read, as (`internal/engine/perm.go`,
  `SpecTrackerReads`) lists them: the help and version forms, `slicer status`,
  `slicer stats`, `slicer log`, `slicer sections`, `slicer next-id`,
  `slicer plan-parallel`, `slicer import --skeleton`, `adj list`, `adj context`,
  `adj ai`, `adj inbox`, and `adj SUBCOMMAND --help` as one exact entry for each
  command `adj -h` lists, so no adj write matches. `slicer next`, `slicer config`
  and `slicer refs` beyond the forms above stay denied. The owner approved the list
  (`launch.spec-role-tracker-reads`, adj 1427).
  Ork flags every live slice note recorded after the spec was last written
  (the newest slicer edit or promote). The check judges each flagged note
  against Implement and Failing tests, and Files and Check, asking the owner
  about conflicts (adj 603, `spec.note-after-spec-check`). An owner's answer
  re-writes Implement through `RecordSpecAnswers`, clearing the flag.
  Flagged note IDs enter the spec fingerprint, so a new flagged note runs the
  check again once; without flagged notes the cache key stays unchanged
  (adj 608, `spec.note-after-spec-cache`).
  It works in the project checkout, not in a worktree, and
  has no engine run record. It begins a ledger run on the batch, records
  `spec-check` steps with no parent, and ends it with `pass` after reading the
  report, or `stopped` on failure or cancellation. *Proposed (S1261):* the job
  ends when the connection of the `ork` command that asked for it closes, which
  releases the spec lock; the open `spec-check` step then fails with reason
  "the ork command that started it exited". The daemon runs it as a job,
  reads HEAD and `git status --porcelain` before and after, and fails the check, keeping no verdict, when
  the tree changed during the role's own run with HEAD unchanged
  (`role.readonly-fingerprint`). If HEAD moves, the checkout's working-tree
  status changes outside the role's own run, it checks once more with fresh
  specs. *Proposed (S266, S2174):* a report with a shape error, or a round
  that ended with denied commands and no valid report (a piped `rg ... | head`
  is the case seen; a valid report on an ok exit is kept despite denials, after
  the HEAD and tree checks pass; the spec draft and the carve keep a valid
  report the same way, and a carve with no valid report fails at once with no
  resume), resumes the
  role's own session once (`Request.Resume`, the same row) with a short prompt
  that names the shape problems or the denied commands and the expected forms
  (`Ready`, or `Question:` blocks, then `## Owner needed`; one command per
  call, no pipe). That resume is the retry: a second shape error, or a second denial with
  no valid report, fails the check with no start over, and the check resumes at most once,
  even if it starts over. It is not offered when the role changed the tree or
  HEAD moved, when the exit was a vendor limit, an auth failure or unclassified
  (adj 23), or when the vendor gave no session id (a shape error then starts
  over once, as before; a denial fails at once). The refused round is a
  failed `spec-check` ledger step (reason `report shape` or `denied: ...`) and
  the resumed round is a second step (task `resumed with error`). A failure
  after the retry names the slices and says that checking again is safe
  because the check changes nothing (code `spec_check_retry`); its text does
  not say "spec check", because the CLI prefixes `spec check failed: `.
  This replaces the S143 rule that denials are never retried (2026-10-28).
  Its report has one `## Slice
  ID` section per slice, holding `Ready` or one or more question blocks;
  *Proposed (S893):* a `Ready` may be followed by `Finding:` lines, corrections
  that are not owner questions; the slice stays ready and ork shows each as a
  notice (`ID spec check finding: TEXT`), and any other line after `Ready` is a
  shape error. *Proposed (S1598):* a slice's question blocks may carry
  `Finding:` lines too, before, between or after the blocks (adj 1269); ork
  takes them out of the question text, so they are not filed in adj, and
  shows each as the same notice. The
  multi-block parse (`ParseOwnerQuestions`) reads every `Question:` block of a
  section, each block read as an `## Owner needed` block is (list markers
  and context lines allowed, S288, *proposed*; the block's structure is still
  strict). The extra lines stay in the block's raw text (`SpecQuestion.Text`)
  and are filed with the adj record when the block has a decision key; the
  TUI and CLI show only the title, options and reasoning. *Proposed (S894):*
  the spec-check brief lists, per slice, the Files paths that commits on the
  base changed after the spec's last write (`slicer log` edit or promote,
  then `git log --since`), as an advisory `Files changed after the spec`
  section, so a spec that enumerates a struct's fields or line kinds is
  checked against a field a later slice added; each path names every commit
  with its subject (S941, S1063), but since S1482 (*proposed*) a path whose
  Files entry names a passage (a symbol, heading, paragraph or list item, else
  a line anchor) lists only the commits `git log -L` finds in it, any other
  path lists its newest five and a count of the rest, and each label is cut to
  80 characters. *Proposed (S1171):* a separate advisory `New occurrences of
  rewritten strings` section, right after it, reads the commits that changed a
  Files path after the spec's last write. It lists each added line that holds a
  string the slice's `Removed phrases:` line names, when the hunk's added lines
  hold that string more times than its removed lines, ignoring case, as
  `- ID: HASH PATH:LINE: TEXT`. The scan scope is decided (adj 1289): every file
  of those commits except the folders the removed-phrases search skips, and also
  `.slicer/relay-roles.json`. It lists at most 40 lines for each slice and then a
  count line (`internal/engine/specrewrites.go`, `newOccurrenceFindings`). Its
  lineup row is the
  matrix rows that the project's `spec_check_rows` list gives, in order (S258,
  *proposed*; the first row with an adapter runs and the next is its
  fallback), else every row that a rule naming "Spec check row (rNN)" gives,
  in rule order (u11 today: sonnet, medium; owner decision 2026-11-07).
  Those matrix rows, and every row a rule names, remain separate from every
  run's reviewer and gate chains. Spec drafting and carving use a `Spec draft row (rNN)` rule instead (*proposed*, S2229, adj 1484): when a rule names a draft row, the draft and carve run on it, in rule order, with no fallback to the spec check row, and with no rule they use the spec check rows above. *Proposed (S379):* a row whose vendor is
  marked out (`ork vendor out`, or a rate-limit or out-of-credits exit) is
  left out of the chain, as run admission skips it, so the next listed row
  runs. A spec-check round that exits rate-limited or out of credits marks its
  vendor out, as a role round does, and the check moves to the next row whose
  vendor is not out. When every row is on a vendor that is out, the check is
  refused with code `refused`; the message names each vendor, when its mark
  ends and why, and says `ork vendor back VENDOR` ends it. When some rows
  were left out because their local launcher is not on PATH (S324,
  `internal/daemon/speccheck.go`, `specChain`) and the rest because their vendor is
  out, the refusal is the same, but its first line reads "every spec check row
  is on a vendor that is out or has no launcher on PATH, so the check cannot
  run:". After the vendor lines, the message adds one line for each missing
  launcher, each named once. The last line is still `ork vendor back VENDOR`.
  With neither a setting nor a rule, or when
  no listed row is among the reviewer rows with an adapter that slicer
  recommends, the check is refused with code `no_spec_check_row`. The message
  has one line each for the problem, `fix: ork projects set PROJECT
  --spec-check-rows ROW` (ROW is a real candidate), `or:` (the
  `slicer relay-roles rule-add` hint when the project sets no rows; when it
  sets rows and a rule names one, the command that clears the setting to go
  back to the rule), the reviewer rows with an adapter, and the warning that
  a spec check row leaves every run's reviewer and gate chains. The CLI in
  text mode prints it after `ork: spec check failed: `, with no code (the code
  shows with `--json`); the TUI shows `CODE: message`. The ledger role comes from the contract JSON as
  `spec-check`. Its report and temp directory are under
  `~/.local/state/ork/spec-checks/<project-key>/<item-key>/` (hashed identities).
  Each item has `check.json` identifying the project and item, `spec-check.md`,
  and, after an answer, `answers.json`. *Proposed (S494):* a report that fails
  its shape is kept as `spec-check-failed-N.md` there (N counts the failed
  reports of this check, from 1), and the error ends with the path and, for
  each section that is neither `Ready` nor a `Question:` block, `ID begins
  "first line"` (cut at 120 characters). A new check removes the old failed
  reports when it starts, and a check that passes removes its own, so the files
  mean the last check failed. What the parser accepts does not change. The
  report of a round that ork resumed is not kept; the resumed round's is.
  *Proposed (S264):* the `Owner needed`
  text ork keeps from the report (`engine.SpecOwnerText`) drops code fence lines
  and is empty when its first non-blank line is `none`; `spec-check.md` keeps
  the whole report, and a loaded `answers.json` is cleaned the same way without
  being rewritten. The batch's first item also holds the
  role's temp directory. A landed run or removed project loses its check
  directories, and so does the item of a run stopped after commit when its
  branch is found merged (*proposed*, S229). At daemon start, directories older than 14 days are swept
  when their item is done, retired or gone, using the ordinary slicer list
  without `--all`. Old directories for unregistered projects are removed too.
  Legacy random-named directories (`YYYYMMDD-HHMMSS-xxxx`) older than 14 days
  are also removed (owner decisions, S143, 2026-10-28). Empty or corrupt
  `answers.json` files are discarded and logged with their full path; the
  check asks the owner's questions again.
- **Hung role** (S182, *proposed*). Every engine run role round has a watchdog.
  A process group reported gone on two consecutive checks ends the round with
  exit `died`: ork retries the same row once, then pauses as lost if it dies
  again in that round (S1691, adj 1127). A round that reports no process group
  within 2 minutes of its start also ends `died` (adj 1137, S1746). Before a process group is reported,
  or while it is alive, this check does not end the round. Cloud roles keep
  the time of the last vendor stream event or assistant text (`Request.OnEvent`
  and `OnLive`). When a role has sent neither for 30 minutes, the watchdog ends
  the context the round runs under, and the vendor adapter kills the role's
  whole process group. ork kills only the group it recorded for that role
  (`OnStart`) and the processes below the role's own process that left that
  group, for example a `go test` run in a session of its own (S236,
  *proposed*; owner decision, 2026-11-02). It finds them from a `ps` snapshot
  of the role's pid taken just before the kill. A process already reparented
  to pid 1 before the kill is not found. It never kills a process that is
  neither in the recorded group nor below the recorded role process. The
  process table is the only thing it reads; if `ps` fails, only the group is
  killed. The limit is fixed
  at 30 minutes, the stale cutoff of the Running row (owner decision,
  2026-10-29); `Deps.HungAfter` sets it for tests, and a negative value turns
  the watchdog off. The role is recorded with exit `hung`, its ledger step
  ends `fail`, the heartbeat stops, and the slice pauses (kind `lost`) with a
  reason that names the role, the round, the limit and, when ork recorded
  one, the killed process group. A hang is not a vendor limit: it does not fall back to the next
  lineup row and marks no vendor out. There is no automatic retry. The owner
  retries (`ork retry RUN`, or `t`), and the same row runs again with the
  "Earlier process lost" section in its brief. When the reviewer and the UI
  pass of one state both hang, the second hang adds its reason to the pause,
  and on retry every role of the state whose newest record of the round ended
  `hung` or `lost` gets the section, not only the role the pause names
  (S391, *proposed*). An owner stop during the role
  stays a stop (exit `cancelled`). A role that returns a result with no error
  in the tick the watchdog fires is recorded as it exited (S194).
  Local launchers instead have a fixed 90-minute elapsed runtime limit
  (S343, adj 315, superseding 195). Events and assistant text do not reset it,
  and time the machine slept is not counted in it (the sleep detector applies,
  S235). Expiry ends
  the same process-group context and records an `error` exit, so the existing
  fallback rules try the next lineup row. It marks no vendor out. An allowlist
  denial or a read-only tree change still prevents fallback. A round whose
  denials all came from ork's approval point may fall back. Cloud roles
  retain the 30-minute silence limit and the `hung` owner-retry path. *Proposed
  (S934):* a cloud spec-check round has the same 30-minute silence limit; when
  it fires, the round ends as an `error` exit with the reason
  `spec-check hung: no output for 30m`, the next lineup row runs, and no
  vendor is marked out, because a spec check has no pause to retry from.
  The wait for a vendor slot is not counted
  as silence. Time the machine slept is not counted as silence either
  (S235, *proposed*), so a wake alone never kills a healthy role. One shared
  detector in the daemon samples the wall clock about every 5 seconds; a gap
  of more than 30 seconds between two samples is a sleep, and the gap less one
  step is added to the time slept. A detector counts nothing until the daemon
  starts it (S259, *proposed*), so the watchdog's own looks, which come every
  30 seconds, are never mistaken for a sleep. The watchdog subtracts the time slept since
  the role's last sign of life from its silence; silence before and after the
  sleep still counts, and the limit does not change. The time slept is kept in
  daemon memory and shown by `ork status`, which also prints, under a run row,
  `working: implementer round 2, 14m (last output 2m ago, slept 1h03m)` for
  each role or checks step that runs now (S235, *proposed*); the clauses that
  do not apply are left out. Nothing about sleep is stored in `run.json`. The
  spec-check role and the checks command are not watched; the checks command
  has its own timeout (`check_minutes`), which is a Go timer and is not
  changed.
- **Reviewer rule.** A reviewer never wrote code in the slice. A reviewer
  may run on another vendor if the lineup names it (`review.cross-vendor`).
- **Ledger.** Each role round is recorded with `slicer relay-run step` with
  role, vendor, model, effort and `--task "ID role"`, and its phase is
  updated on exit. A heartbeat goes out every 10 minutes while
  it runs. The heartbeat says only that ork is alive; it does not show
  that the role is. The first finish step ends the ledger run (`relay-run end`). A
  landing fix round (S119) starts after that, so its rounds, the checks, the
  gate and the second finish step run without ledger steps: `relay-run`
  would refuse them with `run_ended`. The engine run record keeps those
  rounds, and ork records no ledger step once the run has a commit (S153).

## Owner questions

When a role report says it needs the owner (a spec question, a design
choice), the slice pauses in "needs you" with the question. The owner types
an answer, and ork resumes the role with it. A toggle files the question and
answer in the project's adj store (`adj ask` then `adj decide --by
<owner>`), with `--ref ID` (`owner.questions`).

## Vendors

There is one Go adapter per vendor. Each implements: build a command
(model, effort, permission mode, allowlist, output format), start it in its
own process group, stream events, parse the final result and usage, and
classify the exit as ok, denied, rate-limited, auth, error, connection or unclassified. A class
needs a documented signal or a real sample (`vendor.ratelimit-detection`,
`vendor.unsampled-classes`).

The `claude -p --output-format json`, `codex exec --json` and
`grok --output-format json -p` invocations, and the read-only flags
(`--permission-mode plan`, `codex -s read-only`), come from
`agents@d7f869f:setup/lib/workflow-vendor.sh`, lines 22-41.

The S01 spike measured these cells on 2026-10-18 with real headless runs in a
throwaway repo. Each cell cites a fixture under `testdata/vendors/<vendor>/`
or says *unverified* and why. CLI versions: claude 2.1.302, codex-cli 0.163.0 (the S48
probes 05 to 07 ran on 0.164.0), grok 1.0.62. The grok cells for the
streamed events, usage, resume and plan mode come from the S72 re-run of the six
probes on 2026-11-03 (one call each, no retry; probes 01 to 05 passed no `-m`, so
the CLI default model ran, `grok-4.7` in the init event of probe 02). The 403 cell
cites the first run, kept as `07-out-of-credits-403`. The adapter behaviour
(S72) is *proposed*. Its write mode is decided: `agent.grok-write-mode`, adj 373
(S305).

| Capability | claude | codex | grok |
|---|---|---|---|
| Streamed events for the output tail | `--output-format stream-json --verbose --include-partial-messages` emits `stream_event` text deltas, then `assistant`, `rate_limit_event` and `result` (`testdata/vendors/claude/02-stream-json.stdout`). `--verbose` was used; without it is untested. | `--json` emits JSONL: `thread.started`, `turn.started`, `item.completed` (agent message), `turn.completed` (`testdata/vendors/codex/01-plain-stream-jsonl.stdout`). The run had whole messages and no delta events. | `--output-format streaming-messages-json --include-partial-messages` emits one JSON object per line: `system` (subtype `init`, with `session_id`, `model` and `tools`), `stream_event` lines (`message_start`, `content_block_delta` with `text_delta`, `message_delta` with usage, `message_stop`), `assistant`, and `result` (`testdata/vendors/grok/02-stream-messages-json.stdout`). `--output-format json` prints nothing until it ends, so ork uses the streamed form: each line is an event for the watchdog. |
| Usage (tokens, cost) in the result | `result.usage` (input, output, cache tokens), `result.total_cost_usd`, and `modelUsage.<model>.costUSD` (`modelUsage` is an object keyed by model name, with `costBasis` `list`; `testdata/vendors/claude/01-plain-json.stdout`). | `turn.completed.usage` has input, cached input, cache write, output and reasoning tokens (`testdata/vendors/codex/01-plain-stream-jsonl.stdout`). No cost field appears, so cost is *unverified*. | `result.usage` has `input_tokens`, `output_tokens`, `cache_read_input_tokens` and `cache_creation_input_tokens`, and `result.total_cost_usd` is set (`testdata/vendors/grok/02-stream-messages-json.stdout`). The plain JSON form adds `reasoning_tokens` and `total_tokens`: 19190 = 18014 input + 1152 cache read + 24 output, so reasoning tokens are inside the output count (`testdata/vendors/grok/01-plain-json.stdout`). ork counts input, output, cache read and cache creation. `grok usage SESSION_ID` (`testdata/vendors/grok/usage-excerpt.txt`) was not run. |
| Resume a session by id | `claude -p --resume <session_id>` answered "OK", the word asked for in the first run, with the same session id and cache reads (`testdata/vendors/claude/03-resume.stdout`). | `codex exec resume <thread_id> -m gpt-6-luna --json` returned the same thread id and cached input tokens (`testdata/vendors/codex/02-resume-by-id.stdout`). The `resume` help lists no `-s` or `-C` (`testdata/vendors/codex/resume-help.txt`). S48 probe 06 (codex-cli 0.164.0) ran from the worktree through the `in_wt` helper, since resume has no `-C`, and passed `-s workspace-write` to `resume` and got exit 2, "error: unexpected argument '-s' found", before any API call (`testdata/vendors/codex/06-resume-workspace-write.stderr`). So resume cannot take `-s`. S89 probe 08 resumed probe 05's session with `-c 'sandbox_mode="workspace-write"'` from the worktree: `resume` accepted `-c` (exit 0) and a `command_execution` item shows the worktree write with exit 0 (`testdata/vendors/codex/08-resume-sandbox-config.stdout`). *Verified*: `resume` takes `-c sandbox_mode=...`. *Unverified*: whether the setting took effect, since the resumed session was already `workspace-write`, so a kept sandbox gives the same result (adj question `vendor.codex-resume-sandbox`). The write to the main checkout has no command event (see the allowlist row). | `grok -p ... --resume <sessionId> --output-format json` returned the same session id as the first run (`testdata/vendors/grok/03-resume-by-id.stdout` and `01-plain-json.stdout`, `sessionId`). The plain JSON names it `sessionId`, the streamed form `session_id`. The id in the `.cmd` file is redacted. Whether the resumed round keeps the plan mode of the first is *unverified*. |
| Per-tool allowlist | `--allowedTools Read` with `--permission-prompts none` refused a Write. The denial is listed in `permission_denials` and the exit code is 0 (`testdata/vendors/claude/04-allowlist-denies-write.stdout`; `.repo-status` is empty). A positive control, an allowlisted tool that runs, was not measured. | No per-tool allowlist. `-s` takes `read-only`, `workspace-write` or `danger-full-access` only (`testdata/vendors/codex/help-excerpt.txt`). The one read-only run (`testdata/vendors/codex/03-readonly-sandbox-write.stdout`) ran no command: it has only agent messages. The model said the filesystem was read-only, and `.repo-status` is empty. That run did not exercise the sandbox. S48 probe 05 did, with `-s workspace-write -C <worktree>` where the worktree is linked to a main checkout. Its JSONL has a `command_execution` item (`testdata/vendors/codex/05-workspace-write-paths.stdout`). The write inside the worktree ran with exit 0 (`.worktree-status` shows `inside.txt`). The model reported that the writes to the main checkout and to the main checkout's `.git/slicer` failed with "operation not permitted", and neither file exists (`.repo-status` and `.slicer-dir` are empty). But the JSONL has a command event only for the first write; the other two results are the model's words with no event, so the block is *unverified*: the files may be absent because the commands never ran. Probe 07 (a socket bind) has no command event, so the model's reported `PermissionError: [Errno 1]` at the Unix bind is *unverified*, and a loopback TCP bind was not reached. Whether `.git` of a linked worktree is writable was not measured. S89 probes 08 to 10 (codex-cli 0.164.0, one call each, no retries) aimed to close the gaps, and none produced a command event for the asked cell, so each stays *unverified*: the main checkout write (probe 08 resumed, probe 10 fresh: the model reported `operation not permitted` in 08 (words only) and refused to run the commands in 10, `testdata/vendors/codex/08-resume-sandbox-config.stdout`, `testdata/vendors/codex/10-main-checkout-blocks.stdout`), the main checkout `.git/slicer` write (probe 10, refused, no command), the Unix socket bind, the loopback TCP bind and `git add` plus `git commit` in the linked worktree (probe 09: agent messages only, the model reported `PermissionError: [Errno 1]` at the Unix bind, `testdata/vendors/codex/09-socket-and-git.stdout`). In all three, `.repo-status` and `.slicer-dir` are empty, and in 08 the only command event is the worktree write (exit 0, `.worktree-status` shows `resume-inside.txt`). Only the worktree write is *verified*, twice. The model sometimes declines or skips the command tool, so containment of the main checkout cannot yet be taken from the sandbox alone; the gaps are adj question `vendor.codex-sandbox-gaps` and stay open. Decided: codex may run write roles with `workspace-write` (`vendor.codex-write`, decision 100). The owner relies on the tree fingerprint, the project check, review and the gate as limits; the unmeasured sandbox cells remain *unverified*. | No claude-style allowlist: `--tools` takes a comma list of tool names (`testdata/vendors/grok/help-excerpt.txt`), and the init event names `read_file`, `write`, `search_replace` and `run_terminal_command` (`testdata/vendors/grok/02-stream-messages-json.stdout`), not patterns. Probe 04 (`--tools Read --permission-mode dontAsk`) wrote nothing (`.repo-status` is empty), but the run ended with `stopReason` `cancelled` and no text, and the model said it had no write tool (`testdata/vendors/grok/04-allowlist-denies-write.stdout`). It does not show that `Read` is a tool name, so ork passes no `--tools`. Probe 05 (`--permission-mode plan`) asked to edit `notes.txt`: the model read the file and replied with a plan, and `.repo-status` is empty (`testdata/vendors/grok/05-plan-mode-edit.stdout`). *Verified*: plan mode wrote nothing in that one run. *Verified* in the wave 7 and 8 fixtures (2026-11-04 and 2026-11-05): single `git status --short`, `git diff -- PATH` and `git diff --check -- PATH` commands and the built-in `read_file`, `grep` and `list_dir` tools ran. `rg`, `slicer` and test commands remain *unverified*. Grok read-only briefs name only those verified forms and require one command per call, with no compound commands, echo, redirects or `python3 -c`. Write modes were probed in S72 (grok-4.5, `--tools read_file,write,search_replace`, one call each): with `--permission-mode dontAsk` (`testdata/vendors/grok/10-write-dontask.*`) and with `acceptEdits` (`11-write-acceptedits.*`) a headless run refused the edit of `notes.txt`, with stderr "permission required: Edit ... was not run, as a headless run cannot ask for approval"; each ended exit 0 with `stopReason` `cancelled`, and `.repo-status` and `.repo-diff` are empty. An `acceptEdits` request to write a file outside the repo was refused the same way and the file is absent (`12-write-outside.stderr`, `.outside-status`). So no tested mode lets a headless write role write, and no write was seen inside a worktree. Owner 2026-11-03 (interactive): ork never uses `bypassPermissions` or `--always-approve`. The same day's ruling that ork gets no write mode on grok is superseded: the owner lifted it for all grok on 2026-11-07 and decided on 2026-11-16 that a write role runs under `--permission-mode dontAsk` with `--allow` rules (`agent.grok-write-mode`, adj 373, *proposed*; S305). Probes of 2026-11-07 (grok 1.0.77, Linux, one call each): `dontAsk`, `acceptEdits` and `plan`, each with `--allow 'Bash(go test*)'`, ran `go test` headless; `dontAsk` with `--allow write --allow search_replace` (Grok's own tool names) appended a line to `notes.txt` inside the repo, while `--allow Edit --allow Write` was not used for the edit. The rules do not contain grok: with `--allow write` the model wrote a file outside the working directory, `dontAsk` ran `touch` with only `write` and `search_replace` allowed and ran `git log -1` with only `go test` allowed, and a compound shell command with a redirect was denied. `--sandbox workspace` needs bubblewrap, which that host lacks, so the sandbox cells are *unverified*. The owner relies on the tree fingerprint, the project check, review and the gate as limits, as for Codex (decision 100). ork runs a read-only role on grok with `--permission-mode plan` and passes no `--allow`; it runs a write role with `--permission-mode dontAsk`, and one `--allow` per rule of the role's allowlist (`internal/engine/perm.go`): `Edit` becomes `search_replace`, `Write` becomes `write`, a `Bash(...)` entry passes as it is, and `Read`, `Grep`, `Glob`, a scoped `Edit(...)` or `Write(...)` and any other entry pass no rule (the built-in read tools ran in plan mode without a rule; whether `dontAsk` needs one is *unverified*). The sanitized `08-permission-cancelled` fixture supplies that stream sample: exit 0 with `stop_reason: cancelled` and stderr `permission required`. *Proposed* (S280): ork classifies that combination as an error exit, with the refused command truncated to 60 characters in the reason. A non-empty report file wins; otherwise the last complete assistant text is retained only if it contains the exact line `## Owner needed`. With a retained report the exit is OK and the normal shape check judges it. Without one, the next role row takes the same round and Grok is not marked out. Partial deltas and tool-only messages do not replace the last complete text. Spec-check briefs carry each row's vendor limits. |
| Rate-limit signal | Not forced. Stream output carried `rate_limit_event` with `rate_limit_info.status` `allowed`, `rateLimitType` `five_hour` and `resetsAt`. Utilization is at `rate_limit_info.unifiedWindows.{five_hour,seven_day}.utilization` (`testdata/vendors/claude/02-stream-json.stdout`). A `rejected` status and the exit code when limited are *unverified*. The help documents only `--fallback-model`, for "overloaded or not available" (`testdata/vendors/claude/rate-limit-help-grep.txt`). | *unverified*: no rate-limit or quota term appears in `codex --help` or `codex exec --help` (`testdata/vendors/codex/rate-limit-help-grep.txt`). No JSON limit signal was observed. Decided: ork matches the reported strings, "You've hit your usage limit" and HTTP 429 `rate_limit_exceeded`, in `turn.failed` or `error` events and falls back automatically (`vendor.codex-ratelimit`). The owner added "out of credits" on 2026-10-27 (S133), classified as a limit under decision 156 (`vendor.fallback-trigger-v2`). The text matches are case-sensitive substrings. The out-of-credits message was observed in text mode on 2026-10-26; its JSON event shape is *unverified*. `testdata/vendors/codex/out-of-credits-unverified.stdout` is synthetic, based on the existing `turn.failed` shape. Real JSON samples are still to be captured. | Out of credits is sampled: the first run got exit 1 and HTTP 403, "used all available credits or reached its monthly spending limit", in an `error` line (`testdata/vendors/grok/07-out-of-credits-403.stdout`). ork classifies an `error` line, or a `result` with `is_error`, that holds "used all available credits" as out of credits. That sample came from `--output-format json`; the streamed form of the error is *unverified*. The free usage limit is sampled too (grok 1.0.77, exit 1, `testdata/vendors/grok/08-usage-limit`): stderr "You've reached your free Grok Build usage limit for now", and a stream `result` with `subtype` `error_during_execution` and the same text in `errors`, not in `result`. ork classifies an error `result` whose `result` or `errors` holds "reached your free Grok Build usage limit" as out too (*proposed*, S378), so the role falls back to its next row as for out of credits. grok 1.0.77 also printed the credits error outside the stream (`Error: Internal error: {...}`, exit 0, no events); when no stream event classified the round and it did not complete cleanly, ork matches both texts in stderr and in non-JSON stdout lines too (*proposed*, S420) and uses the same fixed reasons. A permission-cancelled round is not scanned, because its stderr repeats the refused command, which may name the text. A rate limit is *unverified*: no sample, and no rate-limit term appears in `grok --help` (`testdata/vendors/grok/rate-limit-help-grep.txt`), so ork maps none. Apart from the permission cancellation above and the sampled connection failure below, every other failed run (the bad model of probe 06, an unauthenticated message) is `unclassified` and stops the slice (`vendor.unsampled-classes`). |

- **Fallback** (`vendor.fallback-trigger-v2`, decision 156): an exit
  classified as rate-limited, out of credits or error moves the role to the next eligible entry in
  its chain, in the same state and round. Auth and unclassified exits, an
  unsuccessful round with an allowlist denial, and a changed tree in a
  read-only role still stop. A round whose denials all came from ork's
  approval point may fall back.
  A `connection` exit (S329, adj 291, `vendor.connection-error`) first waits
  30 seconds, then resumes the same session once on the same row and round.
  The vendor slot is released during the wait. A second connection failure
  uses the `error` fallback path. With no next row, it pauses with one line
  naming the vendor and the connection error. Without a session id it uses
  that fallback path directly. With no next row, the saved exit remains
  `connection`: an owner retry runs that row again, resuming its session when
  present, without another automatic wait. Denials and read-only tree changes
  still stop, except that a stalled claude-local round whose denials all came
  from ork's approval point is still retried (S1464, adj 1152;
  `internal/engine/round.go`, `LocalStreamStallReason`).
  The only connection signals are Grok's non-zero exit with both `reqwest
  error` and `error sending request` in stderr, Claude's result event
  with `api_error` equal to `connection_failed`, and, on claude-local only, an
  unclassified round with `No data arrived for more than` (Claude Code's
  stream idle error) in its reason, stderr or stream tail (S1464;
  `internal/daemon/runner.go`, `localStreamStall`). A claude-local role never
  resumes (adj 960), so its retry is a fresh session. The sanitized S268 and S216
  samples are `testdata/vendors/grok/connection.stderr` and
  `testdata/vendors/claude/connection.stdout`. Codex has no sampled signal.
  For other fallback exits, if no row remains, the stop reason names each
  failed row and its exit.
  Out of credits skips all later rows on that vendor; a rate limit takes
  the plain next row. The failed ledger step includes the classified
  vendor message as `--reason`. Falling back on a plain error exit was an
  owner-approved deviation from v10 (decision 156, S142). v11 and later follow
  ork: the `role_fallback` conformance key falls back on an error exit of the
  agent process too, so ork's behaviour conforms.
  The approval card names each switch as `role switched: ROLE FROM to TO
  (REASON)`, identifying rows by vendor, model and effort. It has no
  "Deviation:" prefix. The reason reads "out of credits", "rate limited" or
  "error exit". *proposed (S1596):* a gate-FAIL escalation of the implementer
  is a switch too, with the reason "gate FAIL twice".
  The role stays on the fallback row inside a round and across its fix rounds
  (`vendor.fallback-sticky`, narrowed by decision 244). The ordered role
  records determine the row from vendor, model, effort, exit and `gate_fail`:
  two `gate_fail` records on one implementer row move the implementer to the
  next cloud row for its later fix rounds (S1530; adj 1058, adj 1059), and a
  retry at a `rounds` pause keeps the reached row and its count (S1542, adj 1074), while `--restart-chain`, `--implementer` and a stopped-run resume start the count again.
  *Proposed (S255; decisions 214, 215, 216):* a retry that starts a fresh
  round restarts every role's chain at its first row: a retry at a `rounds`
  pause and the resume of a stopped run (S296) set the run record's
  `chain_from` to the number of role records, and the row is then derived from
  the records from that index on. The `rounds` pause restart forgets vendor fallbacks but not gate FAIL escalation. Other retries (error, lost, shape, budget,
  interrupted) rerun the same role and round and keep the sticky row. The
  restarted row still goes through the vendor out marks (S169): a vendor that
  is still out is skipped, so the chain starts at the first row whose vendor is
  back. Session resume is unchanged (same vendor and model), and a brief for
  the first row has no earlier-rows note.

  *Proposed (S252; adj 706, `retry.vendor-after-fallback`):* `ork retry RUN
  --restart-chain` restarts the chain at the first row at any retry, whatever
  the pause kind (including a retry that waits for a slot, which keeps the flag
  as `restart_chain` in its stored `resume`, and one that asks a queued owner
  question first). The S169 out marks still apply: a vendor that is still out
  is skipped. A plain retry is unchanged, so a run that fell back to Claude
  stays there after Codex is back unless the owner adds the flag. A stopped
  run already restarts the chain and the count, so the flag changes nothing there. A `rounds` pause restarts the chain but keeps the gate FAIL escalation, and the flag drops that too. A claude-local implementer or part report over 64 KB is junk
  and an error exit, not a shape refusal: the round falls back to the next
  row, or stops with `local report is N bytes, over the 64 KB cap` on the last
  row, with no automatic shape retry on the local row, and the report file
  stays on the role record (S1238, adj 964, `roles.local-junk-report`;
  (`internal/engine/round.go`, `localJunkReportBytes`)). A local implementer or
  part round that exits ok with no report and no worktree change is also an
  error exit, not a shape refusal: it falls back to the next row, or stops on
  the last row, with the reason `local stall: exited ok with no report and no
  worktree change (vendor V, model M, Ns, session S)` and no shape retry (S1797,
  Jon 2026-12-15; (`internal/engine/round.go`, `LocalNoOutputReason`)). A local
  implementer or part that cannot go on may also ask for help (S1921; adj 1630,
  `engine.local-help-ask`, `roles.local-help-model`, `engine.local-help-limit`;
  (`internal/engine/help.go`, `helpSection`)). Its brief has a `Help` section: it
  writes a `## Help needed` section with one question, and `## Owner needed` with
  none; a report that also asks the owner is an owner question and gets no help.
  A read-only claude haiku session at effort high answers it (role `help`, ledger
  role implementer), and ork starts the local role again in the same round, in a
  fresh session with a `Help answer` section (`internal/engine/help.go`,
  `askForHelp`). Each implementer or part round gets one help; a second request
  is an error exit (`local role asked for help again`), so the next lineup row
  takes the round, or the run stops on the last row. *Proposed (S1921):* when
  claude is marked out no helper starts, and the request is the same kind of
  error exit (`local role asked for help and claude is out`). A helper that ends
  with an error, sign-in, limit, connection or unclassified exit, or writes
  nothing, does not stop or pause the run: the local role is told that no answer
  is available. A helper that hangs, dies twice or is lost to a daemon restart
  pauses the run as lost, like any other role; after `ork retry` the local role
  runs again and is told that no answer is available, and the end of that round
  clears the helper's pause (`internal/engine/round.go`, `runRound`). A helper
  that changes the tree stops the
  run, as any read-only role does, except while a sibling part of a split run
  works, because the change then cannot be told apart
  (`internal/engine/help.go`, `siblingPartRan`). The helper skips the budget
  check of the round it belongs to, and the finish step gets no help.

  *Proposed (S695; adj 738 `retry.merge-main`, adj 739
  `retry.merge-main-failure`, adj 740 `retry.merge-main-checks-first`):* `ork
  retry RUN --merge-main` is for a check that is red for a reason main has
  fixed. Before the commit step the branch holds no commit of its own and the
  implementer's work is uncommitted in the worktree, so the engine runs `git
  merge --ff-only BASE` there (BASE is the main checkout's branch). That moves
  the branch to the base's tip and keeps the uncommitted work. It is allowed
  only at a paused run that has no `commit`, waits for no question, is not at a
  land pause and has no sibling question queued; a stopped run is resumed by a
  plain `ork retry RUN`. At a `rounds` pause the run then re-enters the checks,
  not an implementer round, and the stored findings are dropped (they are stale
  after the merge): the entered round is the old round plus one and the
  granted rounds follow it, as in the resume of a stopped run (S296). A note
  is refused at a `rounds` pause, because no implementer round follows. At any
  other pause kind the step the pause names runs as usual. A retry that waits
  for a slot keeps the flag as `merge_main` in its stored `resume`, and the
  merge happens when it starts. The merge is never forced: when the branch
  already has BASE, has commits of its own, or an uncommitted file is also
  changed on BASE, git refuses and so does ork, with git's one-line text, and
  nothing changes (no merge commit, no abort, no stash). ork writes only the
  worktree, so it takes no main lock. A plain retry writes no git. adj 178's
  rule that S279's deferral of another item's `slicer check` problem writes no
  git is not changed: this is a git write the owner asks for on one retry.

  The gate chain is the matrix Gate rows that have an adapter, in recommend
  order. It is the reviewer's chain when no Gate row has an adapter, and the
  reviewer's chain when the launch overrides the reviewer. An equal copy or an
  empty gate lineup follows the reviewer: with no gate records, it starts on
  the reviewer's current row. Existing gate records determine its own sticky
  row and fallback progression. A different gate lineup starts on its own
  first row.
  Resume uses only a session from the same vendor and model. Otherwise the
  next row starts fresh, with the earlier reports in the brief. Both role
  records are kept; the fallback report uses the next attempt suffix.
  A fallback brief names this role's earlier lineup rows and their failed
  exits, and says the worktree may hold partial work: check `git status`
  before continuing. The note also accompanies later rounds on the sticky
  row, including resumed sessions. A first-row brief has no such note.
  The note is also omitted when this role has no earlier failed attempts,
  including the gate's first attempt on the reviewer's fallback row when its
  lineup is empty or a copy of the reviewer's.
  Repeated `slicer start --render --strict` succeeded in the isolated S92
  probe, so the fallback note adds no skip-start instruction.
  Claude has no measured rate-limit class, so its rows can fall back only
  on an error until a sample exists
  (`vendor.unsampled-classes`).
- **Local launchers** (S301, adj 183, 188). Matrix Agent values
  `claude-local`, `codex-local` and `grok-local` select the existing adapters
  with those exact binary and vendor names. A missing launcher on PATH is
  skipped in a recommended or an explicit run chain, with its name in the
  plan's note. The spec check skips a spec check row whose launcher is
  missing the same way (S324), with no note when another row remains (adj
  713); when no row is left it refuses, naming each missing launcher.
  The launcher inherits the daemon environment. Cloud `vendor_env` entries
  do not apply to a local twin; ork sets no local endpoint or credentials.
  Model, effort and resume arguments follow the existing adapter rules.
  The owner selected `latest` for a grok-local row: Grok's existing rule
  omits `-m` for that value, leaving model selection to the launcher.
  Claude-local and codex-local pass their row model and effort. Grok-local
  runs read-only roles in plan mode and write roles the way Grok does (S305,
  adj 373). Local rows
  are opt-in and never become a default primary. Fixture candidates use
  `fixtures/<local-vendor>/`, and run-tree costs say `local` without dollars.
  New endpoint-error classification remains S303 and quality measurements
  remain S304.
  Local briefs add targeted-read guidance (adj 308; *proposed* S372,
  roles.local-read-cap): use offset and limit or grep first, never read a
  whole file over about 150 lines for the implementer (Grep for the symbol
  and Read 150 lines around it) or about 500 lines for a read-only role, and
  keep reasoning brief. Cloud briefs omit that paragraph.
- **Vendor slots and the vendor-out memory** (S169, *proposed*; owner decisions
  2026-10-29). One `engine.Vendors` value in `engine.Deps` is shared by every
  run of the daemon, as `Landings` is. It is in memory only, so a daemon
  restart clears it. A nil value means no cap and no memory, so engine tests
  that set none are unchanged.
  - *Slots.* A round that starts a vendor process first takes that vendor's
    slot and frees it when the process ends, except a local role in a
    local-primary run, which uses its run's reservation serially. The
    built-in caps are `codex` 1
    and `claude` unlimited. The three local launchers share two slots total
    by default (`local_slot_cap`; S2138, adj 1342; S301, adj 187; S1405,
    adj 1008), independently of cloud vendor slots. Rounds on a full
    vendor wait, oldest first. The
    wait comes before the ledger step and the role record, so it is not role
    run time (the budget never counts it) and not silence for the watchdog.
    A frontier-primary run keeps its global-cap slot while it waits, and its Running row says
    `waits for codex`; its heard cell is dim, with no `!` or `!!` cue, while it
    waits. *Proposed (S194):* the wait keeps the ledger run fresh with a
    heartbeat on its orchestrator step every 10 minutes, when that step exists
    and the ledger run has not ended. `ork stop`
    cancels the wait; it leaves no role record and no ledger step. The
    reviewer and the UI pass of one state can wait for each other's slot, but
    they cannot deadlock: each round holds one vendor slot only, and a slot is
    freed when its process ends. Cloud spec-check rounds (`speccheck.go`)
    take no slot. Local spec checks take a slot from the same shared local
    pool and use the same 90-minute elapsed limit (adj 315); their ledger step can
    appear before the slot is free. Their output does not extend the limit.
  - *Memory.* A round that exits `rate_limited` or `out_of_credits` marks its
    vendor out, with the time and the exit text. An `error` exit, an auth exit
    and a role the watchdog killed (S182) mark nothing. The mark is made
    before the round frees its slot, so a round that waits for the slot finds
    the vendor out when it gets it. An exit mark expires after the vendor's
    out minutes (`engine.VendorOutMinutes`: `vendor_out_minutes` in
    `projects.json`, set with `ork settings set --vendor-out-minutes VENDOR=N`,
    else 60, and 120 for codex; S1533, adj 1043; a fixed expiry that does not
    depend on the exit class: the classifier cannot tell a 429,
    a usage window and out of credits apart, and adj 51 records that the
    usage-limit text can appear with quota left). The owner ends it earlier
    with `ork vendor back NAME`. The owner can also mark a vendor out before a
    round fails, with `ork vendor out NAME`: that mark has no expiry and
    holds until `back` (owner decision 2026-10-29), or ends at the time given
    with `--until TIME` (S299, *proposed*). Owner marks are written to
    `vendors-out.json` in the state directory (docs/state.md, Vendor memory)
    and loaded when the daemon starts, so a restart or an idle exit keeps
    them; exit marks are memory only. `ork vendor` shows no vendor out until a
    role of that vendor fails, because the end time is learned only then; with
    none out it says so and names `ork vendor out NAME --until TIME`, which
    sets the end before a failure (S252; adj 705,
    `vendor.out-until-before-failure`). `--json` is unchanged. ork reads no
    reset time from a vendor's
    message: a real captured message with one must exist as a test fixture
    first. A second exit mark renews the exit text and the expiry and keeps the
    first time; an exit mark does not change an owner mark, with or without an
    end.
  - *Effect.* Before a round starts, rows of a vendor that is out are skipped
    to the first later row on a vendor that is not out. With no such row the
    round tries its row anyway, as before. This skips rows before a round;
    stickiness (`vendor.fallback-sticky`) is unchanged, because the role's
    records then match the later row going forward, and a skipped row is not a
    failed attempt (no fallback note). A round that waited for a slot picks
    its row again when it gets the slot: if its vendor went out meanwhile (the
    holder of the slot hit a limit, or the owner marked it), it frees the slot
    and takes the row of another vendor, before any ledger step or role record
    is written. This differs from slicer s405, which on a rate limit takes the
    next matching row: after a rate limit ork also skips later rows of the same
    vendor while it is out, because the exit cannot tell a 429, a usage window
    and out of credits apart.
  - *Plan.* `run.plan` carries a note for each vendor that is out and that a
    chain of the plan uses, as `codex is out until HH:MM (since HH:MM; reason)`
    (`codex is out until back (...)` for an owner mark with no end). The end
    takes the day before the time, as `4 Nov 07:12`, when it is not the day the
    mark began, and the year when that differs; a start that is not today
    takes the day too. The note also gives `ork vendor back NAME`. `ork status`
    and `ork vendor` say it the same way. A plan the owner confirmed before the
    note changed is refused as changed. The plan keeps the rows of a vendor
    that is out and still resolves their `FAMILY@latest` models, so a list that
    cannot be read refuses it (`internal/daemon/modelcache.go`,
    `resolveEntries`); the spec check chain drops such a row before it resolves
    (`internal/daemon/speccheck.go`, `specChain`). A cancelled account is
    retired with an owner mark with no end: at each round the engine passes over
    its row for a later row of a vendor that is in, if there is one (adj 380).
    The skip looks only forward, so when there is none, for example after the
    rows before a retired row fail, the retired row is still tried, and a
    failed login there stops the run (`internal/engine/vendors.go`,
    `skipVendorsOut`).
  - *Wire.* `vendors.list` and `vendors.set` (params
    `{vendor, out, reason, until}`). `until` is an RFC 3339 time that only an
    `out` call may set and that must be after now. The vendor must be one ork
    can run, `claude`, `codex` or `grok`, else `bad_params`. A mark or a back
    that cannot be written to the state directory is refused with an
    `internal` error and changes nothing. `status` and `snapshot` carry
    `vendors_out`, and an engine run row carries `vendor_wait`. `status` also
    carries `slots`, the cloud and local slots held and their caps as admission
    counts them (*proposed*, S1503; adj 1034).
- **Detection** (`vendor.ratelimit-detection`): the classifier matches only
  documented signals. Every non-ok round and every round with permission
  denials saves its raw stdout, stderr and JSON at mode 0600 under
  `~/.local/state/ork/fixtures/<vendor>/` as a candidate. Redaction happens
  when the owner promotes one into `testdata/` (`vendor.fixture-candidates`). An
  unclassified exit stops the slice for the owner, who can mark it
  "rate limit" in one keystroke. That sample becomes a test fixture. The
  spike's grok 403 (`testdata/vendors/grok/01-plain-json.stdout`) would be
  such a candidate: no documented rate-limit signal matches it, so it stops
  the slice for the owner.
- **Permissions** (`launch.permissions`): there is a per-project, per-role
  allowlist in the registry. Read-only roles run in their vendor's read-only
  mode, except Claude: cloud Claude (adj 489) and claude-local (adj 307)
  share a fixed read-only allowlist instead of plan mode. Cloud Claude uses
  `--permission-prompts none` and no permission mode flag; Grok read-only
  roles keep plan mode. The list allows `Read`, `Grep`,
  `Glob`, `git diff`, `git log`, `git status`, `git show` and `git merge-base` (also with `git -C`; adj 574).
  Each `git -C` and `go -C` entry names the role's worktree, as in
  `Bash(git -C PATH status*)` and `Bash(go -C PATH test*)`,
  and holds no `*` in its place. A mid-pattern `*` would span the subcommand
  and match `git -C /w commit -m show` (adj 577, `launch.read-only-git-c-form`).
  The runner pins the entries at launch (adj 579). A worktree that is not
  absolute, or holds a space, `*`, `,`, a quote or a parenthesis, drops every
  `git -C` and `go -C` entry instead (adj 580). The list also allows
  `slicer show`, `slicer goals`, `slicer list`, `slicer deps`, `slicer find`,
  `slicer check` (adj 504, including `slicer check --root DIR`), `slicer status` (S2008, adj 1264),
  `slicer relay-roles show` (adj 634), `adj show`, `adj check`, `adj lint` (adj 499), `go test`, `go vet`, `go doc` (also
  with `go -C`), `go list` (also with `go -C`; S1408, adj 1394), the exact `go env`, `go env GOROOT`, `go env GOPATH`, `go env GOOS` and `go env GOARCH` forms, `gofmt -l` and `gofmt -d` (S760: a diff, so a reviewer can
  see what `gofmt -l` lists; `gofmt -w` stays denied), with trailing argument
  wildcards, including `adj lint --root DIR`. The trailing `*` of the `gofmt -l`
  and `gofmt -d` entries admits a later `-w`, which formats the file in place,
  and `-cpuprofile`, which writes a CPU profile to any path (S773). The trailing `*` of `go list` admits `-toolexec` and `-exec`, which run a program; the owner accepted that risk (S1408, adj 1394). `go env` is exact, so `go env -w` and `go env -u` stay denied.
  S358 adds an exact-file Edit/Write exception for
  the local progress note described under Roles.
  adj 519 adds plain `slicer COMMAND --help` (the command must end in
  `--help`, so a quoted value cannot carry it), exactly `slicer ai relay` (no
  trailing wildcard, so `--init-roles` is denied), `ls` and
  `git ls-files` (also with `git -C`). `rg` stays out because `rg --pre`
  runs a program (adj 520, adj 457); roles use Grep instead. Every read-only
  brief names the denied forms: pipes, `&&` and `;` chains, redirects,
  command substitution, shell variables, env prefixes and `cd`. A claude or
  claude-local reviewer or gate with a process temp dir gets one exception, the
  `go run` smoke-test form (S1325, adj 1357). It directs
  roles to use literal absolute paths with `git -C` and `go -C`. The line also
  says that an unquoted trailing `$` in a `go test -run` pattern is denied
  before the command runs, that claude-local also holds a double-quoted one for
  approval, and that a single-quoted one is not refused. It also tells the role
  to put search text that holds a backtick in single quotes, because inside
  double quotes a backtick is command substitution and the command is denied.
  It gives `-run NAME`
  with the full test name and no anchor, noting that this also runs tests whose
  names start with NAME (S610, from tool feedback). The line also says a
  `-run` pattern must not join test names with an unquoted `|`, because that
  command is denied as multiple operations, that a listed Check command with a quoted pattern runs
  as listed (S1071, adj 1027), and that in a command the role writes itself
  each test runs in its own command (S745, from tool feedback). These additions grant no shell variables, chains, env prefixes or `git init`. *Proposed (S946):* the Done-when list of a Claude write role (cloud implementer, part, lead) carries the same `-run` sentences, from tool feedback. *Proposed (S1873):* those sentences also say that a passing `go test` run without `-v` names no test, and give the `-v` form for checking that a filtered test ran.
  Implementer briefs say socket-bound tests may fail inside their sandbox,
  report those as sandbox-limited, and use ork's round check outside the
  sandbox as the evidence (adj 519).
  Reviewer and gate briefs carry a generic line that treats socket-bound
  failures as sandbox-limited and points at the `Ork round check result` section
  for the result and captured log, including failing lines. The role need not
  run `go test ./...`; the line names no package (S606, adj 616; S629, adj 646).
  A reviewer also gets `slicer init`, `add`, `set`, `note`, `done` and
  `relay-roles` writes with a final, literal `--root` naming its own process
  temp dir (S527, adj 634 and 639), under the same reviewer-only condition as
  the temp-dir write grant (S510). The temp path must be absolute, clean and
  need no shell quoting. Other roots and trailing arguments are refused.

  A claude or claude-local reviewer, gate, spec check or spec draft may also run its own Python script
  from its process temp dir in isolated mode, `python3 -I TMPDIR/SCRIPT.py ARGS`
  (adj 1268, S1130, adj 1390, adj 1391). The runner grants the one entry `Bash(python3 -I TMPDIR/*)`
  to these four roles only, not to the architect, the UI pass or a
  write role (`internal/engine/perm.go`, `ReviewerTempPython`). Its arguments may
  name the run's refs dir and the paths the slice cites, as a plain word or after
  `=`; the approval hook lets them through only for that command form. The
  command may hold no `..`: the cloud role refuses a `..` anywhere in the
  command through `--disallowedTools` (the rule `Bash(python3 -I *..*)` matches
  the arguments too), and the claude-local hook denies a `..` in the script path.
  The owner accepted the residual risk: the script is arbitrary code and is not
  confined to reads or to the temp dir, and the `*` admits any arguments.

  A claude or claude-local architect, reviewer or gate may also run
  `go run TMPDIR/probe.go` to probe how Go behaves, where `probe.go` is a file in
  its process temp dir (adj 1329, S1263). The runner grants the one exact entry
  `Bash(go run TMPDIR/probe.go)` (`internal/engine/perm.go`,
  `ReviewerTempGoRun`), built with the exact-argument builder. The argv holds
  the fixed file name and nothing after it: a program argument, a second source
  file, another file name, a sub-directory or a flag before the path does not
  match. The owner accepted the residual risk (adj 1329): the probe is arbitrary
  code, and the exact argv limits which command runs, not what the program does,
  so the probe is not confined to reads or to the temp dir.

  A claude or claude-local reviewer or gate may also run the worktree's CLI with
  `go run` to smoke-test its behaviour (S1325, adj 1357). The runner grants the
  one entry `Bash(HOME=T XDG_CONFIG_HOME=T XDG_STATE_HOME=T go -C W run ./cmd/* --root T)`,
  with T the role's process temp dir and W the worktree, to these two roles only
  (`internal/engine/perm.go`, `ReviewerTempCLIRun`). The env prefix keeps the
  CLI's own config and state under T, and the entry ends in `--root T`, so a
  command with any other tail does not match. The brief names the form. The
  owner accepted the residual risk: the program is arbitrary code, and the pin
  does not confine it to the temp dir.

  Under the same temp-dir condition (S510) a reviewer, gate (S966, adj 982) or architect
  (S1456, adj 1025) may run `cp WORKTREE/PATH TMPDIR`, to
  copy a worktree file into its temp dir for a revert probe (S668, adj 726,
  pinned glob `Bash(cp WORKTREE/* TMPDIR)`). The brief names the exact
  destination form (the temp dir path itself, no trailing slash, no
  sub-directory, no file name) and allows several sources before it; the brief
  also shows one example with the role's own worktree and temp dir paths, naming
  the file the copy makes (S1730); the glob
  admits several sources, as noted next (S714, adj 766). The glob cannot refuse a `-t DIR`
  flag, a second source or a `..` in the source; it also admits `-l` and `-s`
  after the first source, which put a hard or symbolic link to the worktree
  file under the temp dir. The code comment on `ReviewerTempCopies` names that
  residual risk and every flag of the `cp` entry of `globFlagRisks`
  (`internal/engine/globflags.go`: `-t`, `--target-directory`, `-l`, `--link`,
  `-s`, `--symbolic-link`); a test fails when the table lists a flag the comment
  does not name. The gofmt entry is `-w`, which formats the file in place, and
  `-cpuprofile`, which writes a CPU profile to any path. The
  `LocalReadOnlyAllowlist` comment names each, and a test fails when the entry
  lists a flag the comment does not name (S773, adj 744). When a branch adds a Bash glob grant (a `"Bash(BIN ...*`
  literal) to a non-test Go file, the reviewer's brief (not the gate's) gets a
  `## Bash glob grants` section that lists that binary's table flags with their
  effects, or says there is no flag table and asks the reviewer to list the flags
  the `*` admits. The reviewer checks that the grant's comment names each. The
  section is advisory; a failed read gives a `Check incomplete` line and never
  pauses the run (S699, adj 744). *Proposed* (S783): both the implementer and
  reviewer briefs get this section; the architect, gate and part briefs do
  not. A new grant with no flag table includes the command's short help.
  `globHelpArgs` takes the first `Bash(...)` span, splits on fields, drops
  option tokens and tokens starting with `*`, and keeps only the prefix
  before the first `*` of other tokens. It rejects an empty command or any
  kept word containing a slash or backslash, then appends `-h`. Thus a
  `Bash(git -C * grep*)` grant reads `git grep -h`. Help is capped at 150
  lines, with a truncation notice after that bound. A failed help read names
  the command and leaves the run unpaused. A failed branch read omits the
  section from the implementer brief; the reviewer keeps the `Check
  incomplete` line. The section uses the branch diff at the start of the
  round, so a grant first added in that round appears in a later round.

  A read-only reviewer that has a run refs dir may run `cmp` or `diff` with a
  reference copy first and a worktree file second, to check an embedded copy
  byte for byte (S1243, owner decision of 2026-12-11). The grant is two
  entries, `Bash(cmp REFS/* WORKTREE/*)` and `Bash(diff REFS/* WORKTREE/*)`,
  built by `ReviewerRefsCompare` (`internal/engine/perm.go`,
  `ReviewerRefsCompare`) and added to the allowlist in
  `internal/daemon/runner.go`. Its residual risk is the `*`: it admits a second
  operand outside both dirs, a `..` in either operand (`cmp REFS/../../x
  WORKTREE/y` reads a file outside both dirs, and the glob does not refuse it),
  and the diff flags `--from-file`, `--to-file`, `-X` and `--exclude-from`,
  which read a named file outside the grant (`internal/engine/globflags.go`,
  `globFlagRisks`). The reviewer's brief has one sentence about it. No other
  role gets the entries, and a reviewer gets none when the run has no reference
  copies. When a cloud Claude role's allowlist holds a `cmp`, `diff` or `cp`
  grant, `--disallowedTools` denies that command a `..` word, and the `diff`
  grant also denies `-X`, `--exclude-from`, `--from-file` and `--to-file`
  (S1791, `internal/agent/claude/args.go`, `Args`); a claude-local hook
  does not yet refuse them.

  A Claude round with a run refs dir gets exact `ls` entries for that dir and
  for each real directory under it, at any depth (S1262, adj 1328; S1346,
  adj 1364), built by `RefsDirListings` (`internal/engine/perm.go`,
  `RefsDirListings`). Flags stay denied, and a file or symlink under the refs
  dir gets no entry.

  *Proposed* (S852): when the branch adds a name to `apiSubcommands` in
  `internal/cli/api.go`, the reviewer and UI briefs get a
  `## New ork api subcommands` section that names each new `ork api NAME`.
  The `ork` on PATH was built from main before the branch, so it answers
  `unknown api subcommand` for them; the role does not run them and judges
  them from their code and tests. ork compares the variable in the worktree
  file and in the merge base by parsing the Go source. The section is
  advisory and never pauses the run; a failed read, or a base with no
  `apiSubcommands` variable, omits it.

  *Proposed (S912):* when the branch changes `internal/runrec/record.go`, the
  reviewer brief gets a `## Run record fields missing from docs/state.md`
  section. It names each JSON field name the branch adds to a struct there
  that `docs/state.md` in the worktree does not name as a whole word, with
  the struct's type name. ork parses the worktree file and the merge-base copy
  with `go/parser` (`internal/engine/statedocs.go`, `runrecJSONFields`). The section is
  advisory and never pauses the run; a failed read omits it.

  It allows no other edits, broad Bash or tracking-write commands. The cloud
  UI pass keeps its scoped render-directory write grant and Skill (adj 372).
  Local Claude roles use manual permission mode (adj 328-331). ork installs
  a `PreToolUse` command hook for every call, including allowlisted calls.
  The hook calls `tool.approve` on the daemon socket with a per-attempt
  session id. The daemon owns the worktree and allowlist for that session;
  the tool call cannot replace them. Hard rules run before allowlist rules:
  paths must stay in the worktree, the exact progress-note file,
  this Claude session's `tool-results/` directory,
  the assigned role asset directory, its assigned process TMPDIR, or its
  exact report file. Slice-run TMPDIRs use `STATE/t/<run-key>/<round-key>/`
  (S437, adj 491); only that round's directory is an exception, not its
  parent or siblings. The report
  exception does not permit its parent directory or sibling files. These
  path exceptions retain the role allowlist and the Read cap.
  The progress-note exception does not permit its parent directory,
  sibling notes, or another role's temp directory. The adapter's
  `--add-dir` parent does not grant that tree through the hook.
  Spec checks also retain the main checkout's `.scratch/` path exception;
  slice rounds do not grant that exception (S361).
  Symlinked ancestors are resolved. The transcript itself is denied.
  Bash path tokens and operator comparisons share a quote-aware scan.
  Single-quoted characters are literal. Double-quoted operators are literal,
  while dollar signs and backticks still mark substitutions. Escapes preserve
  literal characters and quoted path spaces stay in one token. A token naming
  an outside absolute path or parent traversal is denied with that token in
  the reason. Every scanned token is checked before asking: a known outside
  path denies even alongside expansion or incomplete quoting. A trailing
  backslash retains its preceding token for this check. If no token denies,
  unquoted leading tilde (also after `=`), brace forms with a comma and
  incomplete quoting ask the owner instead of passing as unexpanded paths. *Decided (S1364, adj 998):* on claude-local, a call that is not allowlisted and writes a file from the shell (`sed -i`, `perl -i`, a `>` or `>>` redirect to a file other than `/dev/null`, `tee`, or a `python`, `python3`, `perl`, `ruby` or `node` `-c` or `-e` program) is denied at once with a reason that points to the Edit tool, and a leading `~` or `$HOME` word is denied with a reason that points to the progress note; other uncovered calls still ask (adj 330).
  A read-only role's supplied `Read` limit must be at most 500. An unbounded
  read of a file with more than 500 lines is denied with its count and
  guidance to Grep first and Read a range. Bounded reads may start beyond
  line 500. *Proposed (S372, roles.local-read-cap):* the implementer's cap
  is 150 lines. *Proposed (S811):* a larger limit is denied with
  `Read limit must be 1 to 150; run ork api outline PATH for the line ranges, then Read at most 150 lines`,
  and an unbounded read of a longer file is denied with
  `this file has N lines; run ork api outline PATH for the line ranges, then Read at most 150 lines`.
  Every Read cap denial now ends with an offset and limit sentence and its example call, giving the call's own path and the role's cap (adj 1447). Bounded reads may start beyond line 150.
  A missing file passes the line-count check so Claude's Read can report
  its absence; path boundaries and the role allowlist still apply. On claude-local (S1371, adj 999), an Edit whose old_string is not in the file but is, exactly once, with one leading tab removed from every non-empty line is denied at once with a reason that says the tab after the Read line number is not part of the file.
  An allowlisted call proceeds. Bash wildcards cannot introduce shell
  operators or substitutions absent from the allowlist entry. For example,
  `Bash(go test*)` does not approve `go test; make test`, while a configured
  `Bash(go vet ./... && go test ./...*)` approves that check command. A trailing `2>&1` after a space is dropped before this match (S1225, adj 955), so `go test ./... 2>&1` matches `Bash(go test*)`; any other redirect, a `2>&1` before a pipe or another command, and the path checks are unchanged. *Decided (S1354, adj 993):* on claude-local, a call that is only stages joined by unquoted `|` is allowed with reason "read-only pipe" when the first stage is `head`, `tail`, `cat`, `grep`, `wc`, `sort`, `uniq`, `cut`, `git diff`, `git log`, `git show`, `git status` or `ork api`, every later stage is one of those filters, no word names a path outside the worktree or holds `..`, `~` or a glob, and the last stage is `wc` or a `head` or `tail` of at most the role's Read cap (adj 382); the pipe is written to the read log as `pipe COMMAND`. A later stage of one capitalized word that is not on PATH also counts (adj 995). A read-only pipe or command that only lacks the bound is denied with a reason that says to pipe it through `head -n N` within the Read cap (S1327); any other pipe still asks the owner (adj 330).
  S361 (adj 349) also allows simple `ls` (optionally `-la`), `wc`
  (optionally `-l`), `head`, `tail`, `cat` and `stat` calls on only the
  role's own temp directory and its descendants, exact report file or exact
  progress note, with reason "read-only on own files". Paths must be
  absolute; whole-path quotes are accepted. Shell operators, expansions,
  redirects and other argument forms retain the role allowlist rules.
  Reads of another run's directory remain denied by the hard path boundary,
  even when a Bash allowlist entry matches the command.
  A reviewer (S510, adj 541), architect (S931, adj 895), gate (S966, adj 982), spec check or spec draft (adj 1390, adj 1391) on cloud
  Claude or claude-local may write its own process TMPDIR (the temp directory
  its brief names). A Codex architect, spec check or spec draft and a Grok reviewer, architect, gate, spec check or spec draft get no such grant. A Codex reviewer or gate writes under its temp directory through the sandbox instead, with `workspace-write` (S2170, adj 1406), not through this rule.
  On cloud Claude the arguments add `--add-dir TMPDIR` and
  `Edit(//TMPDIR/**)` and `Write(//TMPDIR/**)` rules; on claude-local the
  `--tools` list keeps Edit and Write and the approval hook gets the same
  rules, and allows an Edit or Write whose path, symlinks resolved, is under
  that directory. A path outside the permitted directories is still denied.
  The brief of a claude or claude-local reviewer, architect, gate, spec check or spec draft tells it that
  it may write there, and nowhere else; the brief of a Grok reviewer,
  architect, gate, spec check or spec draft, and the brief of a Codex architect, spec check or spec draft, does not. The brief of a Codex reviewer or gate says it may write only under its temp directory (S2170, adj 1406).
  The copy grant goes to the reviewer, the gate (S966, adj 982) and the
  architect (S1456, adj 1025); the temp slicer
  writes stay reviewer-only (`internal/daemon/runner.go`, `Run`).
  The spec check and spec draft get the temp-dir write grant and the Python grant on claude and claude-local, but not the copy, temp slicer or CLI-run grants (adj 1390, adj 1391). *Proposed (S1515):* their brief says their only writes are scratch files in the temp directory only when the grant is given; for Codex, Grok or a role with no process temp directory it says they may write no file. The carve round gets none of these grants, and its prompt tells it to write no file (adj 1239). The reviewer prompt
  carries a `## Probe tests` recipe for the write (S554, adj 560): a probe test
  file in the temp directory, an overlay JSON that maps a new test file name in
  the package directory to it, and one `go -C WORKTREE test -overlay` command;
  it applies only when the brief says the reviewer may write its temp
  directory, and it points to the brief's `## Base overlays` section for revert
  commands and to its `## Go module imports` section for import paths (S589). For a .NET slice, which has no overlay, it gives one `dotnet test` command that runs one existing test by name, with the build-server and node-reuse settings that are unverified against SocketException (13) (S1807, adj 1204).
  Other calls block on an owner permission question. `ork answer RUN allow`
  or `ork answer RUN deny` answers one call; the run pane offers the same
  choices. The run stays active, with no `PendingQuestion` or resume request. *Proposed (S1362):* an `ork answer` that finds no waiting call on a run whose role runs is refused with a message that says no permission question waits now and names the run's last call: its number, how it ended (answered allow or deny, timed out, canceled when the hook call ended, or ended with its role) and how long ago.
  Concurrent calls are presented in arrival order. Each question has a call
  number so repeated calls remain distinct. *Proposed (S370):* the question
  title is a one-line preview of at most 120 characters (tool, start of the
  input, call number). The whole tool input (the command, else the file path,
  else the compact JSON of the input) is in the question's `detail` field,
  never cut; newlines and tabs stay, a carriage return becomes a newline and
  other control characters are removed. `ork show` prints it as sent, with
  only an indent added to each line. `ork status
  --json` carries it on the run's question, and `ork show RUN` prints it under
  `Input:` while the call waits. The hook denies on a lost
  daemon, invalid input, role termination, or a 30-minute answer timeout.
  Claude's hook timeout is 31 minutes so ork can print the denial first;
  `onFailure: block` also blocks hook failures. See the vendor's
  [hook input and decision schema](https://code.claude.com/docs/en/hooks).
  Hook denials are returned with the role result even when Claude omits them
  from `permission_denials`; a successful round still proceeds.
  The transient role result counts approval-point denials before deduplicating
  vendor copies and adds the count across fresh-session restarts. An unsuccessful
  round may fall back to the next role row when every denial came from that
  approval point. An allowlist denial still blocks fallback. The count is not
  persisted in the run record.
  A local spec check carries its project and checked item ids instead of a
  run id. While the check runs, the Roadmap or Waves sitting polls
  `spec.permission` with that scope and shows the same allow/deny choices.
  An answer names the call id; a stale id or wrong project/items is refused.
  This request bypasses `specMu`, which the running check holds. Answering
  grants or denies one tool call without marking a slice Ready, writing a
  spec answer, or filing an adj decision. Poll replies from before an answer
  cannot reopen it. Completion, timeout or cancellation removes the live
  question. The role's final report still supplies the spec verdict.
  An implementer with no entry (or an empty list) gets the built-in
  default, which the registry replaces as a whole: `Read`, `Grep`, `Glob`,
  `Edit`, `Write`, `Bash(slicer *)`, `Bash(git status*)`, `Bash(git
  diff*)`, `Bash(git log*)` and `Bash(<check command>*)`
  (`launch.default-allowlist`, adj 75). The default also includes
  `Bash(go -C * test*)`, `Bash(go -C * vet*)`, `Bash(go test*)`, `Bash(go vet*)`,
  `Bash(go doc*)`, `Bash(go -C * doc*)`, `Bash(go build ./...)`,
  `Bash(go -C * build ./...)`, `Bash(gofmt *)`,
  `Bash(git -C * status*)`,
  `Bash(git -C * diff*)`, `Bash(git -C * log*)`, `Bash(adj check*)`,
  `Bash(adj lint*)`, `Bash(adj show*)` and `Bash(adj inbox*)`
  (`engine.default-allowlist`, adj 94; the two go doc entries are S761, adj 634,
  so an implementer can read a Go doc comment, and the `go -C * doc*` entry is
  pinned to the worktree at launch like the other go -C entries; the two go build
  entries are S1242, adj 1312, and the `go -C * build ./...` one is pinned the same
  way). Both presets and the built-in default
  also include `Bash(git ls-files*)`, `Bash(git -C * ls-files*)`,
  `Bash(git mv*)`, `Bash(git -C * mv*)`, `Bash(git rm *)`,
  `Bash(git -C * rm *)` and `Bash(rm *)` (adj 478). They also include
  `Bash(git -C * grep*)` (S779, adj 793), which is pinned to the worktree at
  launch like the other `git -C` entries. Its trailing `*` admits any flag
  after `grep`, such as `-O` (runs a pager program), `--textconv` (runs the
  textconv programs set in git config), `--no-index` and `-f`;
  that residual risk is accepted (adj 793). Both presets and the built-in
  default also include `Bash(git show*)` and `Bash(git -C * show*)` (S1230,
  adj 1348), which are read-only and print a committed file's content; the
  `-C` entry is pinned at launch like the other `git -C` entries. The trailing
  `*` admits `--output=FILE`, which writes a file; that residual risk is accepted (adj 1348).
  The registry stores and the settings views show the `git -C *` and `go -C *` entries as a
  template. At launch the implementer's and a part's entries take the run's
  worktree in place of the `*` (`Bash(git -C PATH status*)` and
  `Bash(go -C PATH test*)`; adj 577, adj 579, adj 586),
  with or without grants from `ork retry --allow`, which are added as written.
  A worktree that cannot be pinned drops them (adj 580).
  The gate's Check classification uses this pinned list without run grants.
  Both presets also include `Bash(ork show*)` (adj 488). An implementer reads
  a run report named by its slice with `ork show RUN NAME`, without reading
  ork's state directory directly. No other ork command is added.
  The approval hook checks paths before matching these patterns and
  does not grant recursive flags through the plain `Bash(rm *)` entry.
  Short options containing `r` or `R`, and the long recursive option, require
  owner approval for claude-local and are denied for cloud; `--` ends option
  parsing.
  A cloud Claude write role runs the same hook (owner answer
  `launch.cloud-remove-paths`, 2026-11-18): the daemon binds a session to the
  role's worktree and allowlist and passes the hook in `--settings`, and a
  removal outside the worktree, including through a symlink inside it, is
  denied. For cloud the policy is paths only (owner answers
  `launch.cloud-hook-scope` and `launch.cloud-hook-passthrough`): it denies
  outside paths, a recursive rm, and a removal or move (`rm`, or `git` with
  `mv`) whose paths it cannot check, such as one with a variable, a
  substitution, a tilde or brace form, bad quoting or a second command. When the role holds `Bash(rm *)`, the recursive rm denial names the allowed form: remove files by name with no flag, as `rm FILE [FILE...]` in one command (`internal/agent/claude/pretool.go`, `evaluate`). The hook, for `claude-local` roles and cloud `claude` write roles, also denies a Grep with no path or with the worktree root as its path, unless its glob is `!**/{.slicer,decisions}/**` (adj 1470, which narrows adj 497) (`internal/agent/claude/pretool.go`, `evaluate`). A hooked role's `rg` call that no allowlist entry grants is denied with a reason that names the Grep tool (S1847, adj 457) (`internal/agent/claude/pretool.go`, `rgReason`). It
  has no Read cap and no read-only grant for own files and never asks the
  owner. A single `git diff --no-index` command (also with `-C DIR`), with no shell operators, may name `/dev/null`, for `claude-local` and cloud `claude` hooks (`launch.dev-null-argument`, adj 1494) (`internal/agent/claude/pretool.go`, `evaluate`). Every other call is deferred: the hook prints no permission
  decision, ork counts no denial, and the CLI's own allowlist and deny rules
  decide it as they did before the hook. A cloud read-only role runs no hook. A
  failed hook setup stops the role before it launches. When the allowlist includes
  `Bash(rm *)`, ork also passes `--disallowedTools` patterns for recursive
  rm options, including combined flags and options after filenames
  (owner decision `launch.rm-guard-scope`). These conservative patterns can
  also deny filenames containing flag-like text. Their CLI behavior is
  unprobed; the hook is the guard that is tested.
  A registry allowlist for a read-only role is
  an error. An allowlist denial stops an unsuccessful round; a success proceeds.
  The spike measured the claude allowlist
  denial: it exits 0 and shows only in `permission_denials`, so ork must read
  the JSON to see it. codex has no per-tool allowlist and ignores the registry allowlist. It may
  run write roles with `-s workspace-write` (`vendor.codex-write`, decision
  100). Read-only roles use `-s read-only`, except a Codex reviewer or gate with
  a temp directory, which runs with `-s workspace-write -C TempDir` (S2170,
  adj 1406). S48 probe 05 and S89 probe 08
  verified worktree writes; the other sandbox cells remain *unverified*
  as listed in the capability table. The owner relies on the tree
  fingerprint, project check, review and gate as limits.
  *Proposed* (S265): the built-in default is the `go` preset, and `python`
  is the second one. Both start from the same base, today's default without its
  nine Go entries (`Bash(go -C * test*)`, `Bash(go -C * vet*)`, `Bash(go test*)`,
  `Bash(go vet*)`, `Bash(go doc*)`, `Bash(go -C * doc*)`, `Bash(go build ./...)`,
  `Bash(go -C * build ./...)` (S1242, adj 1312), `Bash(gofmt *)`); `go` adds them back
  and `python` adds `Bash(python3 -m unittest*)`; each ends with
  `Bash(<check command>*)` when the command is set. `ork projects set --preset`
  writes the expanded list into the registry as plain patterns.
  The registry keeps the `Bash(go -C * ...)` templates until launch.
  Broader Python forms such as `Bash(python3 *)` are left to `--allow`. An implementer or part also gets the exact `python3` command of each Check line whose script the run's base commit holds, for that run only; a script the slice creates gets none, and the implementer may edit a granted script before it runs it (S1119, adj 1246). An implementer or part of a slice whose Files section lists a `go.mod` path also gets the four exact entries `Bash(go mod download)`, `Bash(go mod tidy)`, `Bash(go -C W mod download)` and `Bash(go -C W mod tidy)`, with W the worktree, for that run (`internal/engine/gomodgrant.go`, `withGoMod`; adj 1468). (S1417, adj 1010, decided
  `temp-home`:) An implementer or part round of a go-preset project also gets
  `Bash(HOME=T XDG_CONFIG_HOME=T XDG_STATE_HOME=T go -C W run ./cmd/*)`, with W
  the worktree and T the role's process TMPDIR, so it can run the project CLI
  with its state in the temp dir. That entry admits no go build form. The go
  preset allows only the two exact go build commands (S1242, adj 1312),
  `go build ./...` and `go -C W build ./...`, which may write a binary into the
  module directory (`internal/engine/perm.go`, `ImplementerPreset`). A Claude
  role's environment pins GOMODCACHE and GOCACHE
  to the real caches (S1635), so the HOME prefix does not move them. When the hook denies a go run that sets HOME outside the permitted directories, the reason names the allowed form and says to set no cache variable (S1914).
  Stored lists are not rewritten when presets change. Run
  `ork projects set NAME --preset go|python` again to replace a stored list,
  or add individual entries with `--allow implementer=PATTERN` (adj 190).
- **Credentials:** ork uses each CLI's own login. It never reads, stores
  or passes credentials.

- **Codex adapter** (`internal/agent/codex`, S47). A fresh round runs
  `codex exec --json -m MODEL -c model_reasoning_effort=LEVEL -s MODE
  -C WORKTREE PROMPT`. MODEL is the lineup entry's `model`, which is the
  resolved name for a `FAMILY@latest` row (S244, *proposed*). MODE is `workspace-write` for write roles and for a read-only reviewer or gate with a temp directory (S2170, adj 1406), and
  `read-only` for the other read-only roles. A fresh round for a reviewer or gate with a temp directory uses `-C TEMP`, not `-C WORKTREE`. Resume runs from the worktree (a resumed reviewer or gate with a temp directory runs from that directory) as
  `codex exec resume ID -m MODEL --json -c model_reasoning_effort=LEVEL
  -c 'sandbox_mode="MODE"' PROMPT`, with no `-s` or `-C` (S89 probe 08). *Proposed (S2169):* a prompt longer than 64 KiB is passed as `-` in both shapes and ork writes it to the process's stdin, as for Claude (S1088), so a long gate brief does not hit the kernel's argument limit (`testdata/vendors/codex/exec-stdin-help.txt`). A prompt of 64 KiB or less stays the last argument with no stdin.
  For write roles, a fresh round adds `--add-dir TEMP` after `-C WORKTREE`; a reviewer or gate with a temp directory adds it after `-C TEMP` (S2170)
  (`testdata/vendors/codex/11-fresh-add-dir.stdout`).
  A resumed write role, and a reviewer or gate with a temp directory, adds
  `-c 'sandbox_workspace_write.writable_roots=["TEMP","WORKTREE"]'`
  after the sandbox mode setting
  (`testdata/vendors/codex/12-resume-writable-roots.stdout`). Both probes
  wrote to the temp directory and the worktree (command events, exit 0).
  The model reported the write outside them denied with "operation not
  permitted"; that write has no command event, and `.repo-status` is empty.
  If no worktree is set, the array contains only TEMP. A resumed reviewer or gate with a temp directory lists TEMP, then its process TMPDIR, then TEMP again as `Dir`, so an entry can repeat (S2170). Read-only roles get neither extra writable-root setting, except a reviewer or gate with a temp directory, which gets its temp directory as a writable root (S2170, adj 1406). A round for such a reviewer or gate, or for the UI pass, adds `--skip-git-repo-check`, because the temp directory is no Git repository (S2170).
  Slice rounds also grant their separate process TMPDIR: another
  `--add-dir TMPDIR` on a fresh write round or a reviewer or gate round (S2170), or TMPDIR between TEMP and
  WORKTREE in the resumed writable roots. These grants do not include the
  state root or another role's directory (S437, adj 491).
  When the role has a temp directory, its environment sets `GOCACHE` to
  `TEMP/gocache` and `TMPDIR` to its process temp directory, replacing any
  inherited value of either and keeping other entries. In slice runs the
  process TMPDIR is the short state-root path documented in `docs/state.md`;
  otherwise it remains TEMP. The engine creates it mode 0700 before launch,
  and retention removes it once the run is landed (S437, adj 491; S1568,
  adj 1056; (`internal/runrec/store.go`, `Prune`)).
  JSONL thread, item and turn events supply the session, last agent
  message, command lifecycle events and usage. Input plus output tokens
  form the total. Whether cached input and reasoning output are subsets
  of input and output is *unverified*. Cost remains unverified. The report
  file takes precedence over the last agent message. Every non-ok round saves a raw fixture candidate under
  the state directory at `fixtures/codex/`, with files at mode 0600
  (`vendor.fixture-candidates`). The process group is killed on cancellation
  and exit.

- **Claude adapter** (`internal/agent/claude`, S16, `plan.s04-cut`). One
  call runs one role round: `claude -p [--resume SESSION] --output-format
  stream-json --verbose --include-partial-messages [--model M] [--effort E]`
  (M is the lineup entry's `model`, the alias itself for `opus@latest`;
  S244, *proposed*),
  then, for claude-local (S360, S364, *proposed*; owner decisions
  2026-11-12 and 2026-11-15, adj 351 and 352), `--system-prompt-file F
  --tools Read,Grep,Glob,Edit,Write,Bash --disable-slash-commands`, which
  leaves the role less fixed context to prefill each turn (`claude --help`
  lists the flags). A cloud Claude role (S382, adj 408,
  `roles.cloud-fixed-context`) gets `--disallowedTools` for WebFetch,
  WebSearch, Task, Agent, NotebookEdit and Skill, plus
  `--disable-slash-commands`. A UI pass keeps Skill and the slash commands,
  so the list is five tools and the slash-command switch is omitted.
  `F` is ork's own short system prompt
  (`internal/roles/prompts/local-system.md`, under 2,000 characters, embedded
  in the binary), which replaces Claude Code's default one; the daemon
  writes it to `local-system.md` in the role's temp directory before each
  round, and the role prompt and brief stay the user message. `--bare` is not
  used: it skips hooks, and the approval point is a hook. `--tools` limits
  the built-in tools the model is sent, so on claude-local S360's
  `--disallowedTools` list is not passed any more. A cloud role has no
  `--tools` flag and passes the list instead (S382, adj 408). A read-only
  role on claude-local gets that `--tools` set without Edit and
  Write, unless it holds the progress-note grant (an Edit rule the hook
  applies to Edit and Write), which needs both. A UI pass keeps `Skill` in
  its tool set and the slash commands, since its brief names skills to load.
  The flags come before `--allowedTools`, because `--tools` takes a variadic
  list. The measured effect of these settings on a micro-task is recorded in
  S364's notes. The S358 fresh-session threshold stays 70,000 tokens (adj
  335); the daemon's environment variable `ORK_LOCAL_FRESH_TOKENS` overrides
  it for a measurement only. A claude-local role's environment also sets
  `BASH_MAX_OUTPUT_LENGTH` to a character cap on one Bash result
  (`internal/daemon/runner.go`, `localBashOutputCap`), replacing an inherited
  value. The owner measured the variable on 2026-11-12 with claude 2.1.322
  and a cloud model (the cap is client-side): unset, an 18.9 KB output
  reached the model whole; with `BASH_MAX_OUTPUT_LENGTH=2000` the same
  output became a "persisted-output" notice (the full output saved to a
  file) plus a ~2.2 KB preview. The owner chose 10000 for local roles. It also
  sets `API_TIMEOUT_MS` to 1800000 (30 minutes; S1405, adj 1008), above Claude
  Code's 600000 ms default, which a busy local server exceeded. It sets
  `CLAUDE_STREAM_IDLE_TIMEOUT_MS` to 1800000 too (S1463, adj 1008), above the
  300000 ms default, which a slow first token on that server exceeded.
  A cloud Claude role gets `--disallowedTools` (six tools, five for a UI pass) and
  `--disable-slash-commands` (omitted for a UI pass), and no Bash cap
  (S382, adj 408, `roles.cloud-fixed-context`). (S2226, adj 1489): a cloud haiku role also gets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` set to 80000 (`internal/daemon/runner.go`, `haikuCompactWindow`), to make compaction run before a request's prompt passes 100,000 tokens (not yet verified on a real run; `ork stats --usage` counts the requests over that size); other models and local rounds keep their settings.

  *Proposed (S855):* `claude-local --help` documents no thinking-token
  variable, only `--effort` and `--autocompact` (adj 845), so ork sets no
  thinking-token cap. Thinking for a claude-local implementer is bounded by
  the matrix row's reasoning, which ork passes as `--effort`. The owner
  lowers it with `slicer relay-roles set` (adj 854,
  `roles.local-thinking-cap-effort`). ork has no effort constant of its own
  for claude-local. Whether `--effort low` shortens thinking on the local
  model is *unverified*.

  Then `--allowedTools a,b --permission-prompts none` for a write role or a
  read-only Claude role (using its fixed read-only list). A local role
  also gets `--permission-mode manual --settings JSON`, containing the ork
  hook; it never gets plan or auto mode. A cloud read-only role runs on the
  fixed read-only list with `--allowedTools ... --permission-prompts none`
  and no permission mode flag (adj 489), then the prompt. *Proposed (S1088):*
  a prompt longer than 64 KiB is not an argument; ork writes it to the
  process's stdin, so a long gate brief does not hit the kernel's argument
  limit. A prompt of 64 KiB or less stays the last argument with no stdin.
  Only a cloud UI pass adds the scoped write rules described below.
  *Proposed (S369; adj 372 and 374, owner decisions 2026-11-16, which
  supersede adj 371 and 370):* a cloud Claude UI pass, which writes its
  renders, has no permission mode flag. It runs as `--add-dir TEMPDIR
  --allowedTools READONLY,Skill,Edit(//TEMPDIR/**),Write(//TEMPDIR/**)
  --permission-prompts none`: READONLY is the fixed read-only list a reviewer
  gets (`Read`, `Grep`, `Glob` and the read-only `Bash` rules), `Skill` is
  there because the pass loads skills, TEMPDIR is its own run temp directory,
  and every other call is denied. Plan mode does not work: the
  orchestrator's probe of claude 2.1 (haiku) on 2026-11-16 found that in
  `--permission-mode plan` a Write under an `Edit(TEMPDIR/**)` allow rule with
  `--add-dir` returns "Cannot write to ... while in plan mode". `acceptEdits`
  mode does not work either: it auto-approves `mkdir`, `touch`, `rm`, `rmdir`,
  `mv`, `cp` and `sed` in the working directory, and a Bash deny rule is not a
  boundary (adj 371, from the Claude Code docs). Other cloud read-only roles
  keep the fixed read-only list without the UI pass's write rules (adj 489).
  *Unverified:* that a UI pass run this way writes under TEMPDIR and is
  denied in the worktree; the probe covered plan mode only. `--effort
  <level>` is listed by `claude --help` ("Effort level for the current
  session", claude 2.1.x). When the role has a temp directory, the process
  environment (the daemon's, plus the project's `vendor_env` for `claude`)
  sets `TMPDIR` to the assigned process directory (S271; S437, adj 491),
  replacing any inherited or `vendor_env` value, so the role needs no
  `env TMPDIR=DIR` prefix and no `mkdir`; the engine makes the directory
  before the role starts (`internal/engine/round.go`, `runRound`;
  `internal/engine/speccheck.go`, `runSpecCheckOnce`). A slice-run role's
  process TMPDIR is separate from the run asset directory. Write rounds and
  the cloud UI pass get an additional `--add-dir TMPDIR`; existing
  allowlist and hook rules still apply. The brief names the process
  directory for scratch work and keeps UI renders at their existing
  run-relative path. Whether the Claude CLI's own tool shell keeps
  `TMPDIR` is *unverified*. Every vendor's role process and ork's overlay
  pass run get `EDITOR=false` and `VISUAL=false`
  (`internal/engine/noeditor.go`, `NoEditorEnv`; adj 1619), so a program
  that honors either variable and would open an editor fails instead
  of hanging.
  The process runs in its own process group, using
  `internal/clirun`'s helpers (`code.process-groups`). `stream_event` text
  deltas reach the output tail as they arrive. Session id, final text,
  tokens and `total_cost_usd` come from the `result` event. Cancelling the
  context kills the whole group. The report is the report file, else the
  result text (`role.report-io`). The exit class is:
  - ok: exit 0, `subtype` `success`, `is_error` false, including denials.
  - denied: not ok and `permission_denials` is non-empty. When every
    reported denial is one of ork's approval-hook denials, the round is
    classified by its result alone (and stderr, as for any unclassified
    round), because a hook deny does not end the round (S1410, adj 1007).
  - connection: `api_error` is `connection_failed` (S329, adj 291), or, on
    claude-local only, an otherwise unclassified round that ends on a stream
    stall (S1464).
  - out of credits: the result text (or, for a round that would be
    unclassified, stderr) contains `You've hit your 5-hour limit`
    (`testdata/vendors/claude/07-usage-limit.stdout`, S780, adj 900). The
    reason is the fixed text `claude: the usage limit is reached`, with no
    reset time. The round falls back to the next lineup row, as a grok or
    codex out-of-credits exit does.
  - unclassified: every other result, including the bad-model run (exit 1,
    status 404; `testdata/vendors/claude/06-bad-model.stdout`), any other
    401, 429 or 503, and a `rejected` `rate_limit_event`. No auth failure,
    bad model or rate limit has a real sample yet, so none has a class of
    its own (`vendor.unsampled-classes`). The rate-limited class is never
    returned. The reason is the first line of the result text when that
    line is non-empty, else the exit and the result's fields (adj 794). The
    slice still stops (adj 23), and the stop reason, or the spec-check,
    spec-draft or carve error, ends with that first line
    (`internal/engine/round.go`, `withExitCause`).
  - Every round that is not ok or has denials saves its command, exit
    code, raw stdout, stderr and the result JSON under
    `$XDG_STATE_HOME/ork/fixtures/claude/` (else
    `~/.local/state/ork/fixtures/claude/`) at mode 0600. Nothing is redacted
    on save. Redaction happens when the owner promotes a candidate into
    `testdata/` (`vendor.fixture-candidates`). *Proposed (S1218):* an implementer or part round on Claude, claude-local, codex or codex-local (S1732; the codex stream tail is the agent messages it streamed, and a failed turn's message or `codex exited N` is its reason) that does not exit ok, a cancelled one included, also keeps a redacted exit log in the run directory: the last 4,096 bytes of stderr, then the stream tail, with each secret env value (as the live ring finds them) replaced by `[redacted]` (`internal/daemon/runner.go`, `exitTail`; `internal/engine/round.go`, `runRound`). The role record names it, and `ork show RUN NAME` prints it. *Proposed (S2137):* a codex-local round flagged as a no-output stall (S1797) also keeps, in the same exit log after a `--- raw events (S2137) ---` header, the last 256 KiB of its raw `--json` event stream, redacted the same way. The stream is cut at a line start when its window has a newline, and kept raw otherwise (adj 1429; `internal/daemon/runner.go`, `localEvents`; `internal/engine/round.go`, `runRound`). `ReadReport` reads an exit log up to 512 KiB (adj 1426; `internal/engine/report.go`, `ReadReport`). *Proposed (S1268):* a part with nothing in it is written as `(empty)` under its header.


The S17 engine-to-Claude bridge forwards the worktree, brief, model,
effort, permissions, resume id and per-attempt report path. It forwards
`OnStart` (adj #85) to persist the process group before waiting, and maps
the adapter's exit class, denials, report, session and usage to the engine.

### Spike results

- **Calls.** claude 6 invocations (probes 01 to 06), codex 7 (probes 01 to
  04 in S01, probes 05 to 07 in S48; probe 06 was refused by the CLI before
  any API call), grok 6. Each
  probe's command is in `testdata/vendors/<vendor>/NN-*.cmd`, with the probe
  repo shown as `<probe-repo>`. The scripts are `spike/claude.sh`,
  `spike/codex.sh`, `spike/grok.sh` and `spike/common.zsh`. The `.cmd` files
  were regenerated with `S01_DRY_RUN=1`, which writes the command line without
  running it, so that step made no vendor call. The grok probe 03 line used
  the team id from the first run as `S01_DRY_SID`.
- **Models.** claude probes 01 to 04 used `haiku`, whose `modelUsage` key is
  `claude-haiku-5-5`. Probe 05 ran on `claude-sonnet-5-5`, although its command
  line says `--model haiku` (`testdata/vendors/claude/05-plan-mode-edit.stdout`,
  `modelUsage` key, cost 0.0818584). That was a call on a non-cheapest model.
  The cause is not known. Probe 06 failed before any model ran, so its
  `modelUsage` is empty. codex `gpt-6-luna`, described as "Fast and affordable
  model for easier tasks" (`testdata/vendors/codex/models.txt`). grok
  `grok-4.5`. The CLIs print no prices, so "cheapest" is not verified for codex
  or grok. `grok models` also lists `ollama-local-*` entries
  (`testdata/vendors/grok/models.txt`), which were not used.
- **Exit codes.** claude exits 0 on success and on the denied write. It exits 1
  on an unknown model, with JSON that has `is_error` true and
  `api_error_status` 404 and `subtype` "success"
  (`testdata/vendors/claude/06-bad-model.stdout`). codex exits 0 on success and
  on the read-only run, and 1 on an unknown model, as a `turn.failed` event
  (`testdata/vendors/codex/04-bad-model.stdout`). codex exits 2 on an argument
  error, with the message on stderr and no JSONL
  (`testdata/vendors/codex/06-resume-workspace-write.stderr`). grok exits 1 on the 403
  (`testdata/vendors/grok/07-out-of-credits-403.exit`) and on an unknown model
  (`testdata/vendors/grok/06-bad-model.stdout`, `.exit`), and 0 on the other five
  probes, including the plan-mode run that refused to edit. A denial or a
  blocked write is not an exit code, so the classifier must read the output.
- **Plan mode (claude).** No edit was attempted: `permission_denials` is empty
  and `notes.txt` is unchanged (`testdata/vendors/claude/05-plan-mode-edit.repo-status`
  is empty). The result text says a plan was saved under `<home>/.claude/plans`.
  That was not checked, and nothing under `~/.claude` was opened. A worktree
  fingerprint would not see it. This probe is also the sonnet call above.
- **Grok auth.** `grok models` printed "You are not authenticated."
  (`testdata/vendors/grok/models.txt`). The `-p` call still reached the API with
  the init event's auth source `oauth`
  (`testdata/vendors/grok/02-stream-messages-json.stdout`, field name redacted).
  The first run had no credits left (HTTP 403); the S72 re-run did. No login was
  attempted, and no command was found that reports login state without a model
  call (`grok models` says "not authenticated" while `-p` works), so `ork doctor`
  has no grok login line.
- **Grok first run and S72 re-run.** In the first run (2026-10-18) probes 01, 02,
  04 and 05 reached the API and got HTTP 403, probe 03 got HTTP 404 (it used a
  team id as the session id) and probe 06 failed on the model name. The 403
  sample is kept as `testdata/vendors/grok/07-out-of-credits-403.*`. The S72
  re-run (2026-11-03, one call each, run by the orchestrator) replaced probes 01
  to 06: 01 to 05 exit 0, 06 exits 1 with "unknown model id". Three more probes
  (10 to 12, grok-4.5) tried a write: `dontAsk` and `acceptEdits` both refused
  every edit and write in a headless run when no `--allow` rule was given (see
  the allowlist row; the 2026-11-07 probes with `--allow write` did write).
  Gaps left: no rate-limit sample, and probe 04's `--tools Read` did not
  show whether `Read` is a tool name.
- **Redaction.** `spike/common.zsh` replaces the home directory with `<home>`,
  the probe repo with `<probe-repo>`, the S48 linked worktree with `<worktree>`
  (both `.scratch/s48` path rules sit at the top of `redact_file`), other scratch paths with `<scratch>`, the
  project directory name with `<project-dir>`, and `/tmp/cc-socks` sockets with
  `<tmp>/cc-socks/<socket>`. It also redacts `sk-` keys, bearer tokens, key,
  token, secret and password values, runs of 40 or more characters, the grok
  team id, the id after `--resume` in `.cmd` files, and key-like field names.
  Session ids in outputs are kept: they are local run ids, not credentials.
  Fixtures rename `apiKeySource` to `REDACTED-KEY-NAME`, so parser tests must
  not read that field from fixtures. The check
  `rg -i 'sk-|api[_-]?key|token"\s*:\s*"[A-Za-z0-9]{20,}' testdata/` finds
  nothing. The sweep for `/Users/jon`, `/private/tmp` and `/tmp/cc-socks` finds
  nothing in `testdata/`. In `spike/` it finds only the rule lines in
  `common.zsh`, which must name those strings.
- **Help text.** Full help texts are not stored. The key pattern matches
  words such as "disk-" in them, so the excerpts keep only the lines that
  cells cite. Rate-limit terms were searched in full help text, and the
  matches are in each `rate-limit-help-grep.txt`.

## Budgets

The limits are per slice: minutes of role run time and total tokens, with
defaults in the registry and overrides at launch (`run.budgets`). When a slice reaches a
limit, ork lets the running role finish, then pauses the slice before the
next role starts with pending kind `budget`, and waits for the owner.
Minutes sum each role's `StartedAt` to `EndedAt` (to now for a running role);
time spent paused does not count. A limit is reached when usage is equal to
or above it. Retry grants exactly one more role round, then the check applies
again (`run.budget-resume`, adj #127). A question, shape or error pause spends
that grant, including an error before the role starts. The next retry checks
the budget again.
Launch overrides merge per field: zero or omitted minutes or tokens keep
the registry value. Negative limits are refused. The plan shows the merged
budgets, and `run.json` records them (`run.launch-wire`). They apply to
that run only (`lineup.override-scope`).

## CLI

S839 added the relay report, which `ork stats --report` wrote until S1103
(adj 927). `ork dashboard --project NAME --html [--out DIR] [--since DATE]
[--release KEY]` now reads slicer's per-run statistics and all list items.
It writes version-1 display rows and an optional self-contained HTML page,
then prints the paths. Each file uses a temporary file in its destination
directory and a rename. Plain stats text and JSON keep their aggregate shape.
The page refreshes every 30 seconds with scroll position held in session
storage. It has no listener or network dependencies (adj 829, 849).
The CLI and daemon use the builder, writer and embedded template in
`internal/relayreport` (adj 892). S915: the builder
(`internal/relayreport/report.go`, `Build`) also takes the project's run
records, from the daemon store or read-only by the CLI, for the left,
outage, fallback and trial rows (adj 896). On landing, stop or failure, the daemon
rewrites the default project report and its HTML page if one exists (adj 830).
One worker per project coalesces ends during a write into one follow-up.
Other projects write independently. A successful ledger-end write refreshes
a stopped run again, since the engine records stopped before closing the
slicer ledger. Errors are logged without changing runs. Shutdown closes
admission, cancels report CLI calls and joins the workers.

*Proposed (S1100; adj 924, 925, 926):* the all-projects dashboard builder
(`internal/relayreport/dashboard.go`, `BuildDashboard`) takes a plain input
(`DashboardInput`): one `DashboardProject` per registered project with the
registry's cap (0 is unset), the daemon status's `NeedsYou` count, engine runs
and needs (decisions, held slices, spec questions), plus the registry's global
cap and a live error when the daemon status could not be read. The package
cannot import `internal/daemon`, so the caller (S1101) fills it from
`daemon.StatusResult` and the registry. It counts as `ork status` does: a run
is in progress when `EngineRun.Section` is `SectionRunning`, a `SectionNeeds`
run is a need row, hidden runs are not listed, and the needs-you total sums
the daemon's own `NeedsYou` counts rather than recounting. A landing is a
committed run updated within the 24 hours before now, bucketed by hour in
now's zone. It writes flat rows in the adj 827 report shape with an empty
project; `DashboardPage` and `WriteDashboard` render and write the page. It
reads no slicer and no adj, so adj-off projects show. Adj 926 decided the
vendor scope; *proposed (S1102):* the input also carries the status's vendors out and every project's run
records, and the builder adds the `outage` rows of all projects together, one
`dash_vendor` row per vendor and one `dash_usage` row per vendor and model
(`dashboardVendorRows`). Adj 946 and 948 decided the deep dives and the
history; *proposed (S1207):* the builder also writes per-step, per-run,
per-day and per-model rows from every run record for the page's deep dives
(`dashboardHistoryRows`). Adj 945 decided the squalor palette and adj 947 plain JavaScript and SVG; *proposed (S1208):* the page (`DashboardPage`) uses that palette and embeds the rows as JSON with one plain script (`dashboardScript`) that filters every per-project section by a clicked project and sorts the tables, keeping that view in the URL hash across reloads. See [dashboard.md](dashboard.md).

S859 (adj 859 foreground-serve, adj 880 sse, adj 881 random-with-addr) added
a foreground server for the same page, which `ork stats --serve` ran until
S1103; `ork dashboard --project NAME [--addr HOST:PORT]` now runs it
(`internal/cli/statsserve.go`, `statsServe`). The daemon opens
no TCP port and does not change. The command builds the report once with the
S839 builder (`internal/cli/statsreport.go`, `buildReport`) and renders the
live page (`internal/relayreport/report.go`, `LivePage`): no meta refresh,
and one inline `EventSource` on the relative `events` stream that reloads
the page. It listens on 127.0.0.1 (`newServeListener`): a free port by
default; `--addr` takes only host `127.0.0.1` or `localhost`, anything else
is a usage error. The URL token is 16 random bytes in hex (`newServeToken`).
It holds one daemon connection subscribed to the project (`followDaemon`),
which also keeps the daemon from idling out. A `snapshot.changed` notice for
the project that names at least one run starts or resets a 2-second
debounce; when it fires, the server rebuilds, keeps the new bytes and sends
`event: report` with the new `generated_at` to each stream. A failed rebuild
writes one stderr line and keeps the last good bytes. A dropped connection
writes one stderr line and is tried again every 30 seconds while the page
stays served. `reportServer.ServeHTTP` answers a method other than GET with
405, a Host header whose host is not `127.0.0.1` or `localhost` or whose
port is not the server's with 403, and a path outside `/TOKEN/` with 404
and an empty body; the token is compared in constant time. Routes under
`/TOKEN/`: the page, `report.json` and `events` (a `: ping` comment every
30 seconds). Every reply sets `Cache-Control: no-store`,
`X-Frame-Options: DENY` and `Referrer-Policy: no-referrer`. Ctrl-C shuts
the server down within 5 seconds and closes the daemon connection. The
server writes no file.

S892 adds the live rows, as adj 882 (split) and adj 897 (split-live)
decided. *Proposed (S892):* each rebuild of the served page makes
one `Snapshot` call on a new daemon connection
(`internal/cli/statsserve.go`, `serveBuild`) and folds it into the report
(`internal/relayreport/live.go`, `AddLive`). The rows are flat: `stuck` (an
unfinished run with a wait; who it waits on: `owner` for an approval or a
question, `daemon` for a rebuild or daemon wait, else `orchestrator`),
`active` (each unfinished, not dismissed run with its running roles as a
JSON string), `question` (group `decision`, `slice` for a `needs-owner`
item, or `feedback` for a `tool-feedback.` key) and `vendor_out`.
*Proposed (S1035):* a title over 80 runes and a stuck reason over 140 runes
are cut to 77 and 137 runes plus "...", and so is a What's left title over
80 runes. The summary row gets `active_runs`, `needs_you` (decisions plus
slices), `roles_running` and `behind_main` (1 or 0) and `live` true. A part
that failed (open, items, runs) adds a `live_error` row. A failed connect, or a
`Snapshot` call that failed as a whole (items, goals and decided all carry
an error; `internal/cli/statsserve.go`, `serveSnapshot`), adds one with part `daemon`, and the page still
builds. A section whose part could not be read says "Not known: PART could
not be read." instead of its empty state, and Needs you then drops the tool
feedback count when the open records are not known. `reportServer.run` also
rebuilds on a notice of the project whose parts name `open` or `items`. The
static file and its page carry none of these rows (adj 830).

*Proposed (S1101; adj 924, 929, 932, 940, 942):* `ork dashboard
[--all | --project NAME] [--html [--out DIR]] [--addr HOST:PORT]`
(`internal/cli/dashboard.go`, `dashboard`) serves or writes the web dashboard
([dashboard.md](dashboard.md)). The per-project and the all-projects
pages share one server (`internal/cli/statsserve.go`, `serveReport`): the
listener, the token, the `http.Server`, the rebuild loop, the subscribed
daemon connection and the shutdown; each caller gives its build, its stderr
label and the projects its connection subscribes to. The all-projects build
(`dashboardInput`) reads the registry's caps and one `status` call with no
project, without printing (`App.Call` when set, else one `connect` that
starts the daemon when none answers), and fills `DashboardInput`: each
project's needs are one decision per open record (`#N`, "KEY: TITLE"), one
held slice per held item and one spec question per item with open spec-check
questions (its `List` command). When the status call fails, the input holds
only the registry's names and caps and a `LiveError` of "daemon: " and the
error; the run store is not read (adj 942). `reportServer.run` with an empty
project takes the notices of every project. `--html` writes
`reports/all/` under the state directory, or `--out DIR`
(`relayreport.WriteDashboard`). `--project NAME` calls `statsServe` or
`statsReport` with that registered project, so the per-project page is the
relay report unchanged. S1103 (adj 927, adj 930) removed `ork stats --report`
and `ork stats --serve`: for one release `stats` (`internal/cli/stats.go`,
`stats`) still parses `--report`, `--html`, `--out`, `--release`, `--serve`
and `--addr`, out of the usage text, and refuses each with one usage line that
names `ork dashboard --project NAME` (exit 2), before it reads anything; a
later release drops the flags.

`cli.json`. Every command takes `--json`, except `ork dashboard` (S1101),
whose data is its JSON file; there `--json` is a usage error. Exit codes: 0 ok, 1 failure, 2
usage error (an unknown command, flag or role, a missing or extra argument, a
relative project path).

*Proposed* (S290): `ork COMMAND --help` and `-h` print that command's blocks of
`ork help` on stdout and exit 0, without the daemon. A help flag is recognised
wherever the command's flag parser accepts flags, so it may follow the
arguments (`ork retry RUN --help`). It is not recognised where the usage text
makes the argument literal: `ork note`'s TEXT after ITEM and `ork adj ask`'s
TITLE stay literal (`ork note P ITEM --help` adds a note). A group (`wave`,
`adj`, `projects`, `settings`, `vendor`, `roles`, `daemon`) prints all its
blocks. `ork help COMMAND` prints the same text, and an unknown COMMAND is a
usage error; a help flag among its words changes nothing, so `ork help -h` is
`ork help`. The blocks are cut from the one usage text (`usageText`), so help and
`ork help` cannot differ. The one exception is `ork daemon run`, the daemon's
entry point: both `ork daemon run --help` and `ork help daemon run` print its
own line, `usage: ork daemon run`.

```
ork                         open the TUI (start the daemon if needed)
ork status [--project P] [--summary]
                            needs-you, runs in progress, active relays
                            (S240, proposed: each run row starts with the
                            RUN id and shows when its state began);
                            --summary shows one project
ork stats [PROJECT] [--since DATE] [--friction] [--usage] [--score]
                            [--trial] [--json]
                            slicer's relay-run statistics (S123, proposed);
                            --friction: ork's own count and cost of relay
                            friction from the run records, and drafts of
                            shared feedback entries with each draft's adj
                            state (S764, proposed; S727, proposed);
                            --usage: steps, tokens, cost and role time per
                            role, vendor and model, non-ok exits, rounds per
                            run, fix rounds that followed no fix finding, and
                            finding kinds, from the run records (S386,
                            proposed);
                            --score: the 0-100 implementer score per model
                            and slice size (S858; adj 846);
                            --trial: the counted local size trial runs beside
                            the haiku figures (S2211; adj 1459)
ork handoff save [--prompt FILE] [--scratch DIR] [--json]
                            write the session handoff snapshot under the state
                            directory; the daemon also writes it on each run
                            state change (`internal/daemon/handoff.go`,
                            `handoffSave`; S1585, proposed; adj 1061)
ork handoff resume [--json] print the saved snapshot, with no daemon call
                            (S1585, proposed)
ork handoff note add [--project NAME] TEXT | list [--project NAME] | done ID...
                            keep session notes per project in `notes.json`
                            beside the snapshot, through the `handoff.note`
                            method (`internal/daemon/handoff.go`,
                            `handoffNote`; S1620, proposed; adj 1080)
ork auto on|off PROJECT     put the project on the autopilot allowlist or take
                            it off (S1594, proposed; adj 1069, adj 1070)
ork auto status [--json]    show each project's switch and its last pass
                            (S1594, proposed)
ork dashboard [--all | --project NAME] [--html [--out DIR]] [--addr HOST:PORT]
                            serve the web dashboard live on 127.0.0.1, all
                            projects by default; --html writes the static
                            page; --project NAME is the relay report page
                            (S1101, proposed)
ork wave suggest P          slicer's suggested waves, in order, with reasons
ork wave start P ITEM...    check the specs, then launch (asks unless --yes)
ork wave define --project P NAME ITEM... [--replace]
                            save the items as waves.json's wave NAME (S215,
                            proposed)
ork wave list [--project P] list saved waves with item status (S215, proposed)
ork wave rm [--project P] NAME
                            remove a saved wave (S215, proposed)
ork wave start [--project P] NAME
                            start a saved wave (S215, proposed)
ork run P ID [--slivers [--review-each-sliver]]
                            show a plan, check the spec, then launch one slice;
                            --slivers runs the parent's slivers as one chain,
                            with one review and one gate after the last sliver
                            unless --review-each-sliver
ork approve RUN [--later-checks]
                            finish a passed slice, commit and land it; with
                            --later-checks, mark every open human check later
                            first (S316, proposed)
ork check RUN N [STATE]     mark human check N: ticked (the default),
                            later or open
ork check RUN all later     mark every open human check later; no approval
                            (S316, proposed)
ork fix RUN TEXT            send a fix note to a fix round
ork answer RUN TEXT         answer an owner question
                            --read PATH grants read access (adj 1274)
ork file RUN N              file a later finding as a slice (run.file)
ork finding RUN N (accept | TEXT)
                            answer an owner finding; accept takes the
                            recommended option (S733, adj 752)
ork new P TITLE [FLAGS]     file a slice from a request or note
ork dismiss RUN [--force]   clear a stopped run from Needs you; removes its
                            clean worktree and a merged branch; --force also
                            removes a worktree with uncommitted changes and
                            deletes an unmerged branch after printing its
                            head SHA
ork retry RUN [TEXT]        retry a paused role or step; TEXT is a note for
                            the rerun (S256, proposed); resume a stopped
                            run from its worktree, --rounds N more rounds
                            (S296, proposed); --allow PATTERN grants a tool
                            pattern to this run's implementer (S346,
                            proposed); after two shape pauses in a
                            row a plain retry is refused, --accept-shape
                            keeps owner findings that have no options and
                            --again reruns the role (S298, proposed)
ork stop RUN|WAVE           stop and record why
ork approve WAVE-ID         approve each run of the wave that awaits approval,
                            in start order, and stop at the first that does not
                            land (S222, proposed)
ork daemon run              serve the daemon in the foreground
ork daemon status           show daemon build, state and running roles
ork daemon stop [--force]   stop the daemon; on a daemon that predates
                            daemon.stop, print the pid and a kill hint
ork daemon restart [--force] [--rebuild] [--drop-path]
                            stop and start the current executable
ork roles print [ROLE]      print the embedded role prompts
ork roles matrix P          show the role matrix as slicer prints it, then
                            which rows ork uses, skips or does not run (S168)
ork roles matrix apply P (--file PATH | --stdin) [--dry-run] [--json]
                            apply a slicer matrix change set (S250, proposed)
ork roles matrix copy FROM (TO... | --all) [--dry-run] [--yes] [--json]
                            copy FROM's role matrix to other projects (S261,
                            proposed)
ork roles matrix pin|unpin P
                            sync P's role matrix from ork's, or stop (S2210)
ork roles matrix resync P [--yes] [--json]
                            overwrite P's role matrix with ork's after a preview
                            and a question (S2210)
ork projects add|list|rm|set|setup|pin|unpin
                            manage the registry
ork doctor [--upgrade]      check versions, CLIs, logins, contract, ork path,
                            projects; print upgrade commands (S178)
```

*Proposed* (S386): `ork stats --usage` asks the daemon for one fold of the
project's run records (`stats.usage`). The fold sums each role round's own
tokens, cost and run time by role, vendor and model. A round whose record has
no cost and no session cost total is a vendor that reported none, and the text
shows `-`. A local vendor's round (its name ends in `-local`) shows `$0.00`, whatever its record holds (S1894). Session totals are not added. The fold also counts non-ok exit
classes, the round count of each run, runs that reached round 2 with no fix
finding in a round-1 reviewer, architect, UI pass or gate report (each report is read from its file in the run directory, as the role record names it, and a round-1 report that cannot be read leaves the run uncounted, S1554), and fix,
owner and later findings parsed with the engine's accepted-report rules,
including reports kept with `--accept-shape`. The reply carries no
report text. Finding tags are counted in the triaged fix text, so tags
quoted inside owner or later findings do not count as fixes. Only text
columns are clipped to fit 80 columns; numeric counts are preserved. Clipped
cells start with `~` and retain their suffix to distinguish related model
names; JSON carries the full names. After the main table, when any local rounds are present, a separate local-models table lists them by role, vendor, row model and served id with round counts (S2140; adj 1449), and a cloud-only report is unchanged. *Proposed (S2226):* the fold also counts a cloud haiku role's requests and the requests over 100,000 prompt tokens, and prints them after the fix-rounds line when any haiku requests are present.
Under `stats.untagged-fixes` (adj 855), each untagged list item or paragraph
kept by review triage counts separately alongside tagged fixes. Triage
computes `FixCount` before combining segments into fix text, preserving the
original paragraph boundaries. Gate fix counts use tagged findings.
Slicer's relay-run statistics are unchanged, and `ork stats`
without `--usage` still prints only those. *Proposed* (S1587): the fold also counts sliver chains, slivers and mid slivers, with the reviewer, UI, architect and gate steps of mid slivers (an in-code gate not counted), and reads slicer's ledger (`slicer relay-run stats --json`) over the same window for the spec check's runs and role time, which have no recorded tokens (`internal/daemon/runs.go`, `statsUsage`).

S858: `stats.score` reads the registered project's retained run records and
slice sizes from `slicer list --all` (adj 846, 847). It includes only committed
or stopped runs with an implementer record, ordered by creation time then
run ID. Vendor and model come from the first implementer record. Since is a
YYYY-MM-DD UTC creation-date filter. Missing sizes are `-`. The reply has
attempts and groups, including empty arrays, and no record or report text.
No reviewer verdict is used (adj 826).

The scorecard defines landed as committed; fix rounds as
`max(0, Round - 1 - LandFixes - len(Fixes))`; first pass as landed with zero
fix rounds; fix findings as the accepted-report fix counts over every role;
and landing fixes as LandFixes. Error/lost exits, non-nil shape retries,
minutes from usageSeconds and the sum of own CostUSD count implementer
records only. Cost is known when any implementer record has non-zero own or
session cost, including known zero own cost, and a local vendor's record is known at $0 (S1894); session totals are never added.

With L and F the landed and first-pass indicators, R the fix rounds, N the
fix findings, A the no-landing-fixes indicator, E the no-error/lost-exits
indicator, H the no-shape-retries indicator and T the time-and-cost value,
the composite is
`math.Round(30*L + 25*F + 15*(1-min(R,3)/3) + 10*(1-min(N,5)/5) + 5*A + 5*E + 5*H + 5*T)`
(adj 858, 879). It ranges from 0 to 100. Within each size, across all models,
Mt is median minutes and Mc median known cost of non-local attempts
(adj 1171), averaging the two middle values for even counts. Time value is 1
for zero minutes or minutes at most Mt, else Mt/minutes. Cost value is 1 for
cost at most Mc or Mc zero, else Mc/cost. T averages time and cost values for
an attempt with a known cost, or uses time alone for unknown cost. A local
attempt's $0 is a known cost, so it gets full cost marks even where Mc is
zero. The median helper sorts a copy and returns zero for an empty input.

Groups are per vendor/model/size plus an all-sizes row per vendor/model.
Rounds, findings and minutes are means; cost averages known costs only, counting a local attempt's $0;
landed and first pass are counts, with landing fixes, exits and shape retries
summed. Group scores round the mean of integer attempt scores. Groups sort
by vendor, model, then S, M, L, other sizes alphabetically, -, all. The CLI
prints two tables at 80 columns, shortening model and vendor names as needed;
JSON retains every attempt, group and full name. Score, usage, friction and
trial are separate reads; score also excludes report output.

S03 ships `status`, `projects`, `roles print` and `doctor`
(`cli.s03-commands`) in `internal/cli`; the binary wires them in S13
(`cmd/ork`). The rest
come with the engine. S17 adds `run`, `approve`, `stop` and `answer`
(`engine.owner-surface`, adj #73).
S44 adds `retry` for pauses without a question (`engine.pause-resume`, adj #101).
S60 adds `wave suggest P`, `wave start P ITEM...` and `stop WAVE`.
*Proposed (S215; owner decisions 2026-11-07):* `wave define`, `wave list` and
`wave rm` manage saved waves, and `wave start NAME` starts one. `--project P` is
required on `define`, optional on `list`, and optional on `rm` and `start` when
the name is saved for one project only (the saved wave then supplies the
project; a name saved for several projects is a usage error that names them).
`wave start` with one argument is a name; two or more stay `PROJECT ITEM...`, and
`--project` with the typed form is a usage error. `define` refuses a name the
project already has unless `--replace`. `list` prints a block for each wave,
`NAME  PROJECT` and then `  ITEM  STATUS  TITLE` lines (`--json` prints the
`wave.list` result). `start NAME` reads the wave with `wave.list`, prints a line
`skipped ID: STATUS` for each member it leaves out (on the prompts stream:
stdout, or stderr with `--json`), and then plans, checks the specs, confirms and
starts the others as `wave start` does, with the same flags for every member and
`name` set on `wave.start`. A wave with no member left to start prints
`no item is ready to start`, makes no `wave.start` call and exits 1; with
`--json` the result is `{"started":false,"held":[],"no_spec":[],"skipped":[...]}`.
The JSON result of a started saved wave adds `name` and `skipped` (an empty
array when none). `ork stop` still takes only a run id or a `wave-` id.
S116 makes `wave start` run the spec check after it shows the plans: each
open question is printed with its options and read from standard input (a
number picks an option and a number outside the options is asked again,
other text is the answer, an empty line holds the item back). Each question
is labeled with its item, as `[S1 1/2]`. An item whose questions stay open is
left out of the wave and named as `held`; a wave with no item left does not start and exits 1. With
`--json` the questions and the shared `Owner needed` text go to stderr.
*Proposed (S241):* before it calls `spec.check`, `wave start` prints
`spec check: reading S1, S2 (it runs even with --well-specified)` on the same
stream. The call waits for the role to finish. It then prints
`spec check: S1 ready, S2 ready` for the ready items; open questions keep
their existing sitting. `ork run` uses the same lines with its one item.
Neither `--well-specified` nor `--split` skips the check.
The wave start or cancellation JSON result includes a `held` array of excluded
item IDs; it is `[]` when nothing is held. The `--questions` result and an
incomplete `--answer` batch instead return the spec-question object
`{questions,answered}` without `held` (*proposed*, S312).
*Proposed (S283, adj 245, `wave.plan-failure-missing-spec`):* a missing spec is
the one plan failure that does not abort the wave. `spec.check` answers an
item whose `slicer show` has no slice with a row `{"item","ready":false,
"no_spec":true}` instead of an error (`engine.ErrNoSpec`); no role runs for it
and the daemon remembers nothing. `wave start` leaves such an item out before
the sitting and the confirmation, prints ``ID: no slice spec; run `slicer
promote ID` `` on the prompts stream (stderr with `--json`) and starts the rest.
Exit is 0 when a wave starts; with no item left it does not start and exits 1.
The wave start or cancellation JSON result has a `no_spec` array of skipped
IDs beside `held`, `[]` when none. Every other failure, including a `run.plan`
error, still aborts before anything starts. `ork run` leaves the same item out, prints the
same line and exits 1; its `--json` result has no `no_spec` array. The TUI is
unchanged (adj 218).
S167 gives `ork run` the same sitting after the plan and before
`Start this slice? [y/N]`. A number picks an option; text answers directly.
An empty line or end of input holds the slice and exits 1, without starting.
`--yes` skips only confirmation and still runs the spec check. A failed
check blocks launch. With `--json`, the sitting goes to stderr and stdout
holds one result; a held slice returns `{"started":false,"held":["ID"]}`.
*Proposed (S312):* `run` and both forms of `wave start` accept `--questions`
and repeatable `--answer`. Listing runs only `spec.check`, prints every
question with its number, decision key when present and answer address, and
returns without planning or starting a run or recording an answer. It exits
3 (`ExitWaitQuestion`, S257) with questions pending or an item waiting on adj,
otherwise 0; an item held only by a Check finding prints its `held:` line and
gives 0 (adj 568, S572). The spec check's existing cache is retained. Text listings with no open questions
print `no open spec questions: S1, S2`; a saved wave with no startable items
names the wave instead. Keyed wave questions show
`Decision key: k1 (answer as S1:k1)`; keyless questions show `Answer as: #N`
for run or `Answer as: ITEM:#N` for wave. `--questions` refuses `--yes` and
`--answer`. Run answers use `KEY=value`; wave answers use `ITEM:KEY=value`.
For a question with options, an in-range integer selects its option. An
integer outside that range, including one that overflows, is a usage error;
a value equal to one option's label, trimmed and without regard to case,
selects that option and records `Label: Summary` (*proposed*, S404, adj 452);
any other nonempty value is free text. The CLI
validates the whole batch before the first `spec.answer`: unknown, duplicate,
empty or out-of-range answers are usage errors naming the address, and an
unknown address also lists the accepted keys when there are accepted
addresses (`internal/cli/wave.go`, `unknownAnswer`).
Missing
answers list their addresses, print each missing question in full (as the
listing does) and hold the whole batch with exit 3 and no recording.
*Proposed (S404, adj 452):* when no `--answer` is given and the input is not a
terminal (`App.terminal`), `run` and `wave start` read no answer from it: they
print every open question with its answer address, then
`held: ID: input is not a terminal; answer with --answer KEY=LABEL` for each
item (`--answer ITEM:KEY=LABEL` for `wave start`, whose addresses carry the
item), except that for an item with a keyless question the line names the
exact quoted flag for the first one (`internal/cli/wave.go`, `answerForm`), such as
`--answer '#2=N'` or `--answer 'S1:#2=N'` for a wave, with `=TEXT` for a
free-text question. Both commands then start nothing and exit 3, as an
incomplete batch does. For `wave start`
this applies with `--yes`; without `--yes` it stops earlier (see S337 below).
Complete batches use the existing `RecordSpecAnswers` path, so
the Owner decisions paragraph retains each decision key. Answers with no
pending question are refused. With `--json`, batch results include
`questions` (entries with `item`, `address` and the embedded
`engine.SpecQuestion` fields: `ask`, optional `key`, `text`, optional
`previous` for a stale adj answer) and `answered`
(`{item,key,answer}`, where keyless questions use `#N`
and answer is the recorded `Label: summary` or free text). No interactive
prompt text changes.
*Proposed (S337):* `wave start` with no `--yes`, `--questions` or `--answer`
and input that is not a terminal (`App.terminal`) cannot confirm the start, so
after it prints the plans and the pair rule it stops before `spec.check`
(a model call). It prints
`not started: input is not a terminal to confirm on; rerun with --yes, or with --questions to see the spec questions`
and exits 2 (`ExitUsage`); with `--json` it first prints
`{"started":false,"held":[],"no_spec":[]}` on stdout. `ork run` keeps its
order for now.
*Proposed (S313):* before showing keyed spec questions, ork runs `adj check`
and considers only an exact key match. A decided option that still matches
the question's `Label: summary` is reused silently. Ork appends it to the
slice's Owner decisions paragraph as `-> OPTION [KEY, adj N]`, carries that
paragraph into the run, and files no new adj record. A removed or changed
option is asked again with `decided as X on DATE`. A missing record is asked
normally; a failed lookup also shows one notice line explaining why.
An open record holds the item in the daemon, CLI and TUI without asking it
again. The spec note says `waits on adj N`. The next check rereads the open
record without rerunning the role. Other questions for the held item wait
until its adj records are resolved. The spec-check and spec-draft roles look
up decisions by topic with `adj check TEXT` before inventing a decision key,
reuse an existing key for the same topic, and never use `adj find`.

*Proposed (S720; `draft.taken-key`):* ork does not trust the draft's proposed
key either. It runs `adj check KEY` on each Decision key of the draft's Owner
needed text and, for a key adj already holds, shows the taken key, its state
and record, and a free key instead.

The Roadmap launch uses the same sitting after its plan and before its
confirmation (S184). Skipping leaves the slice held and closes the launch;
a failed check blocks launch with no skip key. Editing the confirmed lineup
replans without another spec check.
`ork run` refuses a blocked item through the spec check (S181); raw
`run.start` does not read dependencies yet.

Suggestions call `slicer plan-parallel --json --lean --root ROOT` for the
registered project. Tool errors keep their code and message, including a
missing `files_section`. An exit 2 with a plan on stdout is slicer's empty
plan, not an error, so suggest, the wave tick and the autopilot pass see no
wave and spec-ahead still drafts (S1941). The owner chooses the item ids
(`wave.start-input`).
The CLI plans each item as well specified = yes and split = no, shows each
`run.plan`, then asks `Start this wave? [y/N]` (*proposed*, adj 189,
`launch.well-specified-default`). It asks neither input. `--well-specified`
and `--split` are optional overrides that apply to every item; `--yes` needs
neither. In JSON mode, prompts and plans go to stderr and stdout holds one
result.

`ork run` and `ork wave start` accept `--stop-after land|commit` (*proposed*,
S177). The plan prints `stop: after landing` or
`stop: after commit (you land it)`. Invalid values exit 2 before any daemon
call. Wave start applies the flag to every item. `run.plan` validates and
normalizes an absent value to `land`; `RunPlan` echoes `stop_after`, and
`run.start` refuses a changed value in the confirmed plan. Each run record
keeps the chosen value. The choice is per run; there is no registry default.

`ork run` and `ork wave start` accept `--implementer`, `--reviewer` and
`--architect`, each taking `VENDOR:MODEL:EFFORT`. Repeat a role flag to set
its whole chain in order, primary first. The model may contain colons;
vendor and effort are the first and last parts. The vendor is read in any case
and kept lowercase (`ork vendor out|back NAME` reads its name the same way), and
the CLI refuses a name that is not in the daemon's list of vendors
(`daemon.Vendors()`, the one list behind `supportsVendor`) with that list;
`run.plan` and `run.start` lowercase the vendor of each wire entry and refuse an
unknown one with the list too (*proposed*, S291). `--architect off` alone
removes the architect. Gate follows reviewer and the UI pass stays from the
matrix; neither has a flag. `--budget-minutes N` and `--budget-tokens N`
accept whole numbers of zero or more; zero uses the project default. Omitted
flags keep the recommendation and project defaults. Invalid flag syntax,
empty parts, mixed architect off and entries, and negative budgets exit 2
before a daemon call, and so does an unknown vendor. Model and effort
validation stays in the daemon.
On `wave start` these overrides apply to every item. The CLI sends the same
overrides on planning and starting, with the printed plan as Expected.
Edits apply to those runs only; the matrix and registry stay unchanged.

Wave items carry optional lineup, budgets and a confirmed `expected` plan.
Each item uses the existing `run.start` override validation and plan check
(`run.launch-wire`). As with `run.start`, an absent `expected` permits a
start from the current plan. The CLI supplies it for every item. A stale
plan or admission error is returned for that item; later items still start.
All admitted records share one `wave-YYYYMMDD-HHMMSS-xxxxxxxx` id and use the
global and project caps. One failed or stopped item leaves its peers
running (`wave.failure`). `ork stop` selects a wave by its `wave-` prefix
(`wave.stop-target`). Queued members stay queued until stopped, with no
tool writes, even as stopping active members frees slots. A wave result
with any item error exits 1; successful peers remain visible in the result.

`ork run P ID` shows the plan, runs the spec check, then asks
`Start this slice?` (`[y/N]`, Enter takes No). It asks neither `Well
specified?` nor `Split?`: the plan is made as well specified = yes and
split = no, and the spec check holds an item that is not Ready, which is the
test rule u4 of the matrix names for "well specified" (*proposed*, adj 189,
`launch.well-specified-default`, replacing adj #86 and #87 once the owner
supersedes them). `--well-specified` and `--split` stay as optional
overrides; they take y, yes, n or no in any case, and any other value is a
usage error (exit 2). `--yes` needs neither flag.
The plan shows the worktree, branch, check command, launch budgets, lineup
and each role's resolved permissions. Without an override, the lineup keeps
every row with an adapter from `slicer relay-roles recommend --json` in
matrix order: `Claude` maps to `claude`, and `OpenAI` maps to `codex`. The
engine runs only the first entry until S49. The gate chain is the matrix
Gate rows that have an adapter, in recommend order. It is the reviewer's
chain when no Gate row has an adapter, and the reviewer's chain when the
launch overrides the reviewer. The daemon refuses to start if the plan changed during confirmation. It starts one engine run
in the background; CLI disconnection does not cancel it. The daemon owns
the run store and reconciles stored runs before accepting clients.

*Proposed (S241):* the CLI plan adds `push: on|off` after `stop:`, labels
fallback entries with ` (fallback)`, and lists configured UI skills after
the UI permissions. `run.plan` carries only the project name and path, so in
text mode the CLI takes push and the skills from `projects.list` for the
printed copy; the plan sent back at start is unchanged. Each plan is followed
by a `files:` diagnostic using `item.show` and `EngineSlice`; read failures are
diagnostic only. When a launch plans two or more wave items (`--questions`
plans none), the CLI checks the daemon's pair rule before the spec check,
prints its success line, or exits 1 with `EngineConflict`. JSON performs the
same check without text plan additions. Started runs and waves print follow
and stop commands; wave run lines also name the item. A wave in which no item
started prints no commands. Stop output is unchanged.
`approve` runs the finish step, then commits once (adj #81), then lands it (land state, adj #162); `answer`
resumes a paused role that asked a question. `retry` calls `Engine.Retry`
to rerun the role or step of a `shape`, `error`, `lost` or `interrupted`
pause (adj #101). A `lost` pause also covers a role the watchdog killed as hung
(S182); the retry runs the same row. A question needs `answer` or `stop`. An `answer` on a
pause without a question names `ork retry RUN`. Status shows the pause
reason or question and the next command: `ork retry RUN` or
`ork answer RUN TEXT`. These owner commands wait for the engine
to rest. `stop` cancels the running job, waits for the role to exit,
reconciles any surviving process group, and stops the run. No TUI actions
are added in S17.

*Wire fields (`run.launch-wire`).* `run.plan` and `run.start` take
`{project,item,well_specified,split,lineup?,budgets?}`. The wire is unchanged
(adj 189). The CLI sends `well_specified: true` and `split: false` unless the
owner overrides them with `--well-specified` or `--split`; the TUI always
sends `well_specified: true` and `split: false`. `lineup` maps each
overridden role to its full chain of `{vendor,model,effort}` entries
(`lineup.launch-edit`); a `model` of `FAMILY@latest` is resolved as a matrix
row's is (S244, *proposed*). Start also accepts `expected`, the plan the owner
confirmed, including lineup and merged budgets. `run.approve`, `run.stop`
and `run.answer` take
`{run,text?}`. `run.answer` also takes an optional `read` list of paths, which the daemon checks before it answers, queues or files anything (adj 1274). *Proposed (S237):* `run.answer` and `run.retry` also take an
optional `no_wait` boolean, which only the CLI sends. With it, the reply
returns the run record once the engine has applied the action and the run has
left its pause, and the job goes on under the daemon; a failure of the job
shows in `ork status` as the run's error. A refusal or a failure that comes
first is the reply. Without it (the TUI), the reply waits until the run rests.
A second owner action is refused as busy until the job ends.

*Proposed (S307, adj 472, adj 511):* only CLI `answer --wait` and
`retry --wait` set `wait_queued: true`. When a cap queues their resume, the
reply waits for the stored resume to start and for its job to rest again.
Clients that omit this field, including the TUI, still receive the slot-wait
notice at once. Disconnecting the CLI does not discard a stored resume.
A waiting answer's adj filing uses the manager's context, so a disconnected
client cannot interrupt ask followed by decide. If an owner stop cancels an
answer after its filing succeeded, the reply succeeds and says
`run RUN was stopped; answer filed in adj as #N`.

Plan returns `{project,item,worktree,branch,check_command,check_source?,round_check_command?,
lineup,budgets,permissions,note?,warnings?}`; the project contains only its name and path.
`check_command` is the effective command (S246): slicer's `check_command` key
when it is set, else the registry's. `check_source` names where it came from,
`slicer`, `registry` or `none`. A failed read of the key keeps the registry's
command and adds the note `slicer config check_command failed: ...`. The daemon
reads the key at the plan, at the start and when it loads a run again, and the
engine gets the effective command; the registry entry the `expected` plan check
compares stays the raw one. `ork run` prints `check: CMD (from slicer)` or
`(from registry)`.
Each lineup entry is `{vendor,model,effort,requested?}`: `requested` (S244,
*proposed*) is the matrix text that `model` was resolved from, and is absent for
a pinned model.
The proposed optional `note` (S135) explains a failed `relay-roles show` read.
The plan then treats UI and spec-check rules as absent; a failed recommendation
still prevents planning. `ork run` and the TUI launch confirm show the note
under the plan rows (S159, *proposed*).

*Proposed (S307):* the matrix labels only reviewer rows as Spec check rows,
and a reviewer row that only a `Spec draft row (rNN)` rule names reads `Spec draft row` (S2229, adj 1484), with the Spec check label taking precedence for a row both name; both labels take precedence over UI pass for a row in both lists, as the
plan excludes spec check rows first. If excluding spec check rows empties the
reviewer chain, planning refuses with code `refused`, names the excluded rows
and `spec_check_rows`, and gives `ork projects set NAME --spec-check-rows ...`
to keep a reviewer for review; when a `Spec draft row (rNN)` rule is what
excludes the rows, the refusal names the rule and gives `slicer relay-roles
rule-edit` instead. Fix commands for a missing Spec check row quote
the project name as a shell word, including names with spaces.

The proposed optional `warnings` (S265) lists setup problems
(`engine.SetupWarnings`), in this order: no check command; the built-in Go
allowlist on a project with no `go.mod`; an implementer allowlist without
`Read`, `Edit` or `Write`; an implementer allowlist with no pattern for the
check command. *Proposed (S348, adj 480):* then, when the project path is a
directory, one `merge drivers missing: NAME, NAME (fix: run the lines slicer
setup-git prints)` (`engine.MissingDriversWarning`, the text `ork doctor` prints)
for the drivers `.slicer/.gitattributes` names that the clone's git config lacks
(`engine.MissingMergeDrivers`), or `merge drivers: ERR` when that read fails. A
project with no `.slicer/.gitattributes` gets none. The plan only warns: it
never refuses the start and never runs `slicer setup-git` (`ork doctor --fix`
stays the only place ork runs those lines, adj 289). *Proposed (S295):* a last warning, `check command cannot run in
DIR: PROBLEM (command: CMD) (fix: ork projects set NAME --check CMD)`
(`--round-check` when the round command fails; the TUI launch confirm shows it
by the check line instead of after the roles, where a long plan can clip it), when
the static check (`engine.VerifyCheck`) of the check command, or of the round
check command, fails in the project path; the worktree does not exist yet, so
the project's folder of the main checkout stands in for the folder the check
runs in, and setup verifies again in the worktree. When the check command came
from slicer (S246, adj 367), the fix names slicer's config instead of the
registry: `(fix: slicer config check_command CMD --root PATH)`; a failing round
check command keeps `ork projects set NAME --round-check CMD`. The daemon checks the project path for `go.mod` and
`pyproject.toml` when it plans. `ork run` prints each as `warning: LINE` after
the role rows and before the note, and the TUI launch confirm shows each in
the Warn style, wrapped. Both show an empty check command as `check: none`.
The `expected` plan check compares the JSON. The plan also warns for each backticked Check
entry whose first word is neither found on PATH nor, when it has a path
separator, an executable file in the worktree. A bare name is looked up on PATH
only, as the slice checks run it. Leading `NAME=value` words are skipped, as
the slice checks treat them as environment. Each warning quotes the entry and
its first word. *Proposed (S935):* when the entry has prose before its first backtick, the warning also says the line is prose and that its backticks should go. Before the worktree
exists, the project checkout stands in for it. The same Check entry parser as
the slice checks excludes acceptance criteria, human checks and after-land
checks. An entry whose command word matches a path in the slice's Files is
exempt only when that path does not exist in the worktree (or the checkout
before the worktree exists), ignoring line anchors and a leading `./`; an
existing Files path goes through the PATH and executable-file lookups above
(S572). Each backticked Check entry also warns for each distinct relative
path argument containing `/` that does not exist in the worktree and is not
listed in Files. A missing directory containing a Files path is exempt too
(adj 615), and so is a path below a Files folder that does not exist yet
(S2178). Flags, URLs, quoted or escaped words, globs (including `./...`),
absolute paths, paths outside the worktree, values after `-run`, `-bench`
and `-skip`, `rev:path` words, and import paths whose first element contains
a dot (except `.` and `..`) are excluded (adj 614).

The word after `-renders` is not checked for existence, because
`TestRenderCLIViews` and `TestRenderTUIViews` create that directory, including
a relative value resolved against the module root (S786, adj 742, adj 783).

A backticked Check entry whose text outside the backticks has a clause-leading
`go`, `gofmt`, `git`, `slicer`, `adj` or `ork` followed by an argument also
warns, naming that command, once for each such command. A clause starts after
a word ending in `,` or `;`, after a sentence-ending `.`, and after `and` or
`or`. The refusal, spec check finding and draft problem are the same as for
the other entry warnings (adj 628). *Proposed (S1312):* when the Implement section says to rewrap, a backticked `rg` or `grep` entry whose pattern holds a space and that has no `-U`, `--multiline` or `-z` flag also warns, once per entry, because a rewrap can split a single-line phrase across two lines; the warning says to match one word or use `rg -U` with `\s+` between the words. Unlike the other entry warnings, it refuses no run start, spec check or draft: it shows in the run plan, and beside a draft section as an `advisories` note that never blocks an apply (adj 1370, adj 1375). *Proposed (S1424):* a backticked `rg` entry that counts a literal phrase with `-c`, `--count` or `--count-matches`, where the phrase holds a space and the command has no `-U` or `--multiline` flag, also warns, once per entry, when a `.md` file the command names or walks wraps that phrase across lines, because the count misses that occurrence there. The `.md` files are the ones the command names or walks, as adj 1420 decides; ork reads them from the folder the entry runs in. The walk reads only regular files, so it does not follow a symbolic link, and a named path whose real location is outside the folder is skipped. A `-g` or `--glob` value that holds a `/` or a `{` is not applied, so the warning may name a file that such a glob leaves out. The warning is advisory like the S1312 one, and (`internal/engine/wrappedcount.go`, `wrappedCountWarnings`) produces it.
Check-entry warnings refuse
`run.start` and the affected member of `wave.start` before a role starts. The
refusal names the item and each entry and asks the owner to edit Check and
start again. The spec check reports these entries as deterministic findings,
with Ready false and no questions or role run for that item; it recomputes
them on every check. A blank or missing Check is the finding `no Check`, so the item is never Ready. The CLI prints each finding as `held: ITEM: LINE` and
keeps that item out of the confirmed start set. A changed Check section in a spec draft gets a problem
per entry and cannot be applied. Its exemptions use the draft's changed
Files section, or the current slice's Files when unchanged. Answer text and
Owner decisions paragraphs are outside this check.

The spec check alone probes the subcommand of each `slicer` and `adj` Check command adj 1637 with `--help`, one word at a time, and a non-zero exit is a finding; a probe that cannot run is not one. (`internal/engine/subcommand.go`, `MissingSubcommandWarnings`)

*Proposed (S735):* an Implement step that says to keep a change proposed until
an adj key is decided is a deterministic finding when the project uses adj and
adj check reports that key decided. The spec check reports it with Ready false,
no questions and no role, and recomputes it every check. The plan lists it as a
warning. `run.start` and the affected `wave.start` member refuse before a role
starts, naming the item and the step and telling the owner to edit the
Implement step and start again. A changed Implement section in a spec draft
gets the same text as a problem and cannot be applied. A project without adj,
and a key that is open, closed, not found, or whose adj check cannot be read,
does not flag the step.

*Proposed (S992):* an item whose `slicer show` JSON lists required sections
under `unspecified` is refused by `run.start` before any role starts, and the
plan lists it as a warning: the refusal names the sections and says to write
them with `ork spec draft PROJECT ID --apply` or `slicer edit`, then start
again. An item with no `unspecified` key, or an empty list, is not refused. A
sliver with an empty `Implement` section is not refused when `Failing tests`
has text and is not itself unspecified, because the carve step keeps a sliver's
instructions under `Failing tests`. A wave already defers such items through
`slicer plan-parallel`.

*Proposed (S1059):* a listed section that has text is named as a slicer
placeholder instead: a Failing tests section with no test name in backticks
gets a message that says to name at least one test in backticks.

A start on a project with no check command is refused (adj 191,
`launch.no-check-command`, *proposed*): `run.start` carries `allow_no_check`
(`ork run P ID --allow-no-check`; `ork wave start` sets it on every item), and
without it the daemon replies `refused` with the message `project NAME: no
check command: ork refuses to start a run (fix: ork projects set NAME --check
CMD, or start with --allow-no-check)`. `run.start` makes this refusal before
the spec gate asks anything, and `wave.start` before it admits a member. `ork
run` and `ork wave start` refuse right after they print the plan, before the
spec check and the confirm; the plan text leaves out the daemon's no-check
warning (the error prints it), and with `--allow-no-check` the plan warns
`no check command: only slicer check runs after landing` instead. The TUI
launch confirm shows the refusal, the `ork projects set` fix and the `ork run
... --allow-no-check` command in the Warn style by the check line, offers no
`y` in its bar or hint, and starts nothing on `y`; the TUI has no way to give
the flag.
Start and owner commands return the run record. With `--json`, run prints
the plan on stderr and a single result JSON value on stdout; declining
prints `{"started":false,"held":[]}` on stdout. Interactive questions go on
stderr in JSON mode. Other spec-check errors carry the `spec check failed: `
prefix in text mode; refusals do not.

*Proposed (S172):* `ork adj answer PROJECT ID (--option LABEL | --text TEXT)`
reads the project's open records, prints `#ID Title` and the options, marks
the recommended option with ` (recommended)`, and asks
`Decide #ID as LABEL in adj as NAME? [y/N]`. A typed answer is quoted in the
prompt. Enter and closed input cancel. The command always prompts; it has
no `--yes`. `ADJ_DECIDED_BY` must name the owner before the prompt.
`adj.answer` takes `{project,id,option?,text?,by,via}` and returns `{message}`.
The engine reads the record again and refuses a record that is not open or
an option it does not offer. Only the confirmed option or typed answer goes
to `adj decide`, with `--by` set to the owner and a `--why` naming ork,
the surface (`cli` or `tui`) and the date. No role or automatic step calls
this method.

`ork adj ask PROJECT TITLE [--key K] [--context TEXT|-]` also accepts repeated
`--option LABEL:SUMMARY`, `--tradeoffs LABEL:TEXT`, `--ref R` and `--tag T`,
plus `--recommend LABEL` and `--reasoning TEXT`. It is CLI only and has no
confirmation because it decides nothing. Context `-` reads stdin. The asker
is `ADJ_ASKED_BY`, falling back to `ADJ_DECIDED_BY`, or empty. It offers zero
options or two to four. A title starting with `-` is refused because adj
treats it as a flag. A recommendation must name an option, and reasoning
needs a recommendation. With a key, `adj check` runs first; an existing
open, decided or closed record is reported by id and prevents asking again.
`adj.ask` takes `{project,title,key?,context?,options?,recommend?,reasoning?,
refs?,tags?,by?}` and returns `{id}`. Both methods require a registered project
that uses adj and refresh its Open and Decided parts after a successful
write. The CLI prints the notice or new id; `--json` prints `{message}` or
`{id}` and sends the confirmation to stderr. Declining prints `cancelled`,
or `{"cancelled":true}` in JSON mode, and exits 0. ork never rejects,
supersedes or withdraws a record. TUI answer controls are S185.

`run.retry` takes `{run}` and returns the run record (adj #101). *Proposed
(S294):* `rounds` is an optional positive integer at a `rounds` pause; absent
or zero grants two rounds. Other pause kinds refuse a nonzero count. *Proposed
(S256):* it also takes an optional `text`, the owner's note for the rerun. The
brief gets it as `## Owner note` after the pause's own section, when the retry
runs a role (a retried step, such as the checks, runs no role and the note has
no reader). It is held in `pending.note`, or in
`pending.retry.note` while a sibling's queued question is asked first, and
leaves the record when the round ends. A question pause still refuses a
retry. *Proposed
(S237):* it also takes `no_wait` (see the wire fields). `run.answer` and
`run.retry` with a slicer relay run id, not an ork run id, answer `not_found`
with `no run ID; that is the slicer run of ork run ORKID`; the id is not an
alias.
*Proposed (S118):* `run.fix` takes `{run,text}` and returns the run record
once the fix round, the checks and the gate have ended and the run rests
again; `run.check` takes `{run,check,state}` (the one-based human check;
`state` `ticked`, `later` or empty to reopen) and returns the run record.
`run.approve` returns the run record once the run rests again (S148): the TUI
reads `landed_at` (landed) or `state` `awaiting-approval` with `land_fixes` above
0 (a blocked landing went to its fix round) from it, with no new field.
`run.approve` fails with the open checks named while any is open. The engine
run rows of a run that awaits approval carry `card` (`state.md`). *Proposed
(S141):* `ork check RUN N [ticked|later|open]` calls `run.check` (ticked unless
told; `open` reopens) and `ork fix RUN TEXT` calls `run.fix`, which returns when
the fix round, the checks and the gate have ended. Both follow `ork answer`:
they wait for the engine, print `RUN STATE` or, with `--json`, the run record,
and exit 1 with the daemon's error when it refuses; a missing or non-numeric N
or an empty TEXT is a usage error (exit 2). So `ork approve` works from the
shell on a run with human checks: it fails naming the open checks, `ork check`
marks them, and the next `ork approve` goes through.
*Proposed (S316; adj 233, 234):* `run.approve` takes `later_checks` and
`run.check` takes `all`. With `later_checks`, `Engine.ApproveLater` marks every
open check `later` (the state `MarkCheck` writes for one), then approves under
one engine lock; if the approval fails, the checks it deferred are open again.
`run.check` with `all` and `state` `later` calls `Engine.MarkOpenLater` and
approves nothing; `all` with any other state is refused (ticking says the owner
looked, so it stays per check). A check already `ticked` or `later` is never
changed. Both replies carry `deferred`, the checks the call marked, each as
`N. TEXT` with TEXT cut to its first 80 characters (`...` marks a cut). The CLI
prints one `deferred: N. TEXT` line for each, then `RUN STATE`; with `--json`
it prints the reply. A plain `run.approve` is unchanged, and its refusal now
names `--later-checks`. The flag is the owner's explicit choice, never a
default. The follow-up list is built from the card at landing, so the later
checks reach it as they do after `ork check RUN N later`.
*Proposed (S222):* `wave.approve` (`ork approve WAVE-ID`, the `A` key) approves a
wave as one action. Landing is serial anyway (the engines of a project share one
`Landings` lock), so the call does what the owner did by hand: it approves the
first waiting run, waits until the run rests again (landed, or back at its
approval card after a fix round), then the next, in start order (`created_at`,
then run id). It stops at the first run that does not end `committed` (a landing
that went to its fix round, a pause, a stop or an error) and reports the rest
`not-attempted`; a run that landed stays landed. A run with `stop_after`
`commit` ends `committed` without a landing: that is outcome `committed`, it
counts as done, and the wave goes on. It never marks a human check:
with any check open on a waiting run it refuses the whole call and approves
nothing, and it does not take `later_checks` (the CLI refuses `--later-checks`
with a wave id). `Engine.Approve`, the landing and the single-run `run.approve`
are unchanged. The engine run rows carry `wave` (omitted when empty), so the TUI
can tell which runs share a wave. The CLI prints `ITEM RUN OUTCOME` for each run
and exits 1 when any run is `failed` or `not-attempted`; `--json` prints the
result.
*Proposed (S121):* `run.render` takes `{run,name}` and returns `{name,text}`:
the plain text of one render of the run's card, read from
`tmp/ui-<ui_round>/renders/NAME` in the run directory. It reads the stored
record and the file, so it works while a role runs and on a finished run. The
name must be one the run's card lists; the file must be a regular `.txt` file of
that directory (a link, a path or a directory is refused), and the text is
plain text of at most 64 KiB. A run without a card, an unknown run, a run id
that is not a plain name, a name the card does not list and a file that is not
there are all `not_found`. A run whose `run.json` exists and cannot be read
(not valid JSON, an unknown version) is not "no run": the call fails with the
code `internal` (no new wire code) and the message `the record of run ID is
unreadable: WHY`, where WHY is the cause without the record's path (S229).
`run.report` and the run actions that open a finished run (such as `run.file`)
answer the same way, where they used to say `not_found` `no run ID`. The TUI calls it when the owner opens the
renders and again for each render it moves to, and keeps only the answer to its
latest call for a render (each call carries a number from a counter on the
model that never restarts); no snapshot carries render text.
*Proposed (S176):* `run.report` takes `{run,name}` and returns `{name,text}`.
The name must be listed in the stored record's `roles[].report`. The daemon
reads the record and file without waiting for the run. The file must be a
regular `.md` file directly in the run directory. Links, paths, directories,
unlisted names, missing files and unknown runs are `not_found`. The engine
checks that the opened file is the same regular file that was listed,
drops terminal controls with `runrec.PlainText`, and bounds the read at
64 KiB, cutting at a line end with `(cut: over 64 KiB)` when longer. Status
role rows carry `report` names (omitted when empty), never report text. The
TUI reads text on demand when `p` opens or moves to a report.

*Proposed (S297):* `run.report` also serves a check log. The name may be one
listed in the stored record's `checks[].log` (`checks-ROUND.log`, and
`land-checks-ROUND.log` from the landing re-check), and the file
may be a regular `.log` file; every other guard above holds (plain name in the
run directory, no link, the same file as listed, plain text, at most 64 KiB).
Nothing else is served: no live tail, no `run.json`, no vendor output and no
fixture directory (owner decision 2026-11-05, Q3 and Q4). The check log is a
raw tail of each command's output (30000 bytes per command), and
`slicer check --json` is kept whole (*proposed*, S1516), so it can hold what a command printed.

*Proposed (S297):* `run.show` takes `{run}` and returns what the stored record
says of a run, as file names and text fields, never file text: `id`, `item`,
`state`, `reason`, `next`, `pending` (`kind`, `state`, `role`, `round`,
`reason`, `question`, `ask`, `key`; no owner retry note), `roles[]` (`role`,
`round`, `attempt`, `exit`, `report`, `denied` as a count and `denied_first`
as the first three denied commands, `denied_reasons` parallel to it (*proposed*, S1731)), `checks[]` (`round`, `command`, `ok`, `seconds`, `log`, `deferred`;
not the record's log hash), `findings[]` (`n`, `kind`, `title`, `text`, `ask`, `answer`,
`filed`, `answered_by` (`ork` for an answer ork gave; S1899, adj 1270)) and
`latest_report`, with `ork_answers[]` (`role`, `round`, `title`, `answer`) for the
pausing questions ork answered (S1899, adj 1270). For a paused run `reason` is the whole stored
pause reason, without the `; next: ...` suffix that `ork status` adds, and
`next` is that suffix's command, set for every paused run, also one whose
record has no pending. `latest_report` is the newest report of the
pending role and round, else the last role record that has a report.
Like `run.report` it reads the stored record without waiting for the run and
writes nothing. An unknown run or a run id that is not a plain name is
`not_found`, and an unreadable record is the `internal` error above. The CLI
command `ork show RUN [NAME] [--json]` calls it and `run.report`: with no NAME
it prints the header (`ID ITEM STATE`), the pause (kind, role and round) with
its whole reason, the question with its numbered options and `Recommend`
when the kind is `question`, the next command, each role attempt with its
report name, a `local:` line for a local round that has metrics (S2136), a `cause:` line when the attempt ended in an exit other than ok
and its cause was recorded (S864, *proposed*), and, when it had denials,
`denied N:` and the first three, each with a `reason N:` line when the hook gave one (*proposed*, S1731), the
checks with their log names, the findings with their text (an answer ork gave prints as `answer (ork):`), the pausing questions ork answered under `questions answered by ork:` and, for a paused
run, `latest_report` (the pending role and round's newest report when it has
one, else the last report of the run) under a `-- NAME --` rule, followed by
the `next:` line again so a long report does not scroll the command away. The command
prints in backticks, as ``next: `COMMAND` `` (adj 704, S689). With a NAME it
prints that one report or check log, and an unknown name exits 1 with the
names the run has. Both forms take `--json` (the `run.show` reply, or
`{name,text}`). `ork status` is unchanged.

*Proposed (S112):* `relay.answer` takes
`{project,run,question,option?,text?,by,via,adj?}` and returns `{message}`.
The daemon re-reads the ledger and refuses unregistered projects, missing,
ended or stale runs, linked engine runs, missing or answered questions,
unoffered options and missing owner names. Exactly one option or non-empty
text answer is required. The TUI calls only this daemon method. It writes
`slicer relay-run answer` with the option or text and `--by`, without
`--why`. The optional `adj` integer carries the record ID named in the owner's
confirmation. The TUI sends it only when the confirmation says "and adj #N".
When the question has an adj key and the project uses adj, the daemon checks
that key again. It answers through `engine.AnswerRecord` with Via `tui` only
if the same confirmed ID is still open. Otherwise it writes only the ledger
and explains the missing confirmation, different ID, or non-open key.
The message preserves ledger success and reports adj failures. Questions
without a key and projects without adj receive only the ledger success
message, with no adj suffix.
The daemon refreshes the ledger and decision cache after writing.

*Proposed (S175):* `run.end-ledger` takes `{project,run}` and returns `{run}`
once it has ended a stale slicer ledger run with `slicer relay-run end RUN
--outcome stopped --close-steps fail --json` (its running steps did not
finish). It reads the ledger again (`relay-run list`) and refuses with
`refused` unless the run is still stale, so an event that arrived after the
owner opened the pane wins; it refuses a ledger run that an unfinished engine
run links to (`relay_run`), whose owner stops that run on its own pane. A run
the ledger does not list and an unregistered project are `not_found`. The call
writes no run record; slicer's failure comes back as the error.
*Proposed:* `run.file` takes `{run,finding}` (the one-based `findings[]` entry)
and returns the run record with a `message` (`filed as ID`) once ork has run
`slicer add` and `slicer promote` for that later finding (adj #163). It does
not wait for the run, so it works while a role runs and on a stopped or
committed run that the daemon did not rebuild at its start (the record comes
from the store), and it refuses a finding that is not a later finding or is
already filed. The engine run rows carry
`findings:[{n,kind,title,ask?,key?,scores?,answer?,filed?}]` for the pane.
Proposed (S137): finding calls share a per-run lock. Finished-run calls open
the record and load an engine fresh inside that lock on every call, preserving
dismissal and cleanup timestamps. Dismissal and cleanup use the same lock;
no finished-run engine is cached. `ork file RUN N` calls `run.file`.
`run.answer` with `finding: N` answers a non-blocking owner finding without advancing the run,
except that a change option picked on a run awaiting approval starts a fix round that the daemon
runs (S1881, adj 1169, `internal/daemon/runs.go`, `runFixRound`);
a keyed finding in a project with adj requires the caller's `by` and files
in adj before recording the answer. Without adj it records the answer only.
Unfiled later findings and unanswered owner findings each add one to Needs you
and status counts only while their run is not landed, dismissed or superseded.
The wire retains dismissed runs with `dismissed: true`, hidden from lists,
so an open run pane can still show their findings.
`run.dismiss` takes `{run, force}` and returns the run record (adj #117). It
refuses a run that is not stopped or is busy, and an unknown run returns
`not_found`. Dismissal removes a clean worktree and a merged branch
(`internal/daemon/runs.go`, `dismissCleanup`; adj 1128). A worktree with
uncommitted changes is kept, with its branch, unless `force` is set (S1923);
the reply `message` then names the changed paths and `ork dismiss RUN --force`.
An unmerged branch is kept unless `force` is set (adj 1132). Without `force`,
the reply `message` reads "branch X has unmerged commits; ork dismiss RUN
--force deletes it". With `force`, the branch is deleted and the `message`
gives its head SHA.
`dismissRun` marks the record under the manager lock
(`internal/daemon/runs.go`, `dismissRun`). When another run uses the worktree,
the reply `message` names that run, and both the worktree and the branch are
kept.
`run.retry` of a stopped run (S296, *proposed*) takes `{run, rounds?, no_wait?}`
and resumes it, from the store when the manager holds none; refusals are
`refused`. `run.start` answers the run record plus an optional `message`
(a bare-record reader ignores it), and each `wave.start` item has an optional
`message`: ork resumed the item's stopped run, or started a new run and why.
`run.show` and `ork status` name `ork retry RUN [--rounds N] or ork dismiss
RUN` for a stopped run that can resume.

`ork new PROJECT TITLE [--why TEXT|-] [--from ITEM] [--from-note N]`
accepts optional `--size S|M|L`, `--importance N`, `--urgency N`, `--effort N`
and `--json` (S170). `--why -` reads stdin verbatim. A blank or multi-line
title, invalid size, invalid score or invalid note argument exits 2 before
dialing. Scores are 1-3; omitted scores stay unspecified. `--from-note` is
one-based and requires `--from`. The submitted command is the owner's act;
there is no confirmation prompt.

The proposed `item.new` wire method takes
`{project,title,why,from,from_note,size,importance,urgency,effort}` and returns
`{id,existing,warning}`. The daemon resolves the registered project and calls
`engine.FileNewSlice` without a run, through the publish step: a checkout
that cannot take the write files nothing and shows the reason. It uses `slicer show` to read the source
note if requested, then `slicer add` with non-empty optional fields and
`slicer promote` with a temporary, mode-0600 outline removed after the call.
The outline has only Why: owner text, else the quoted note, else
`Filed in ork on DATE. No description was given.` A source adds
`Discovered from ITEM.` The key is `ork-new-` plus 16 hex digits of SHA-256
over the project path, normalized title, owner Why, source and note number.
This identity excludes the generated date so retries on another day keep
their key. An existing slice skips promote. A failed promote publishes nothing.
Success refreshes Items and Deps.
Text output is `filed ID` or `ID is already filed`, then a publish `warning`
when one is set; JSON is
`{"id":"ID","existing":false}` (true on an already filed request), plus `warning` when one is set.
Filing is in v1.0 (`scope.v1-ork-edits`, owner decision 2026-10-29).

*Proposed (S723):* `ork feedback PROJECT --tool T --kind K --proposal TEXT
--evidence TEXT --by NAME [--item ID] [--run RUN] [--json]` calls
`feedback.file`. It exits 2 before dialing the daemon when PROJECT is not
exactly one argument, when a flag but `--item` and `--run` is missing, when the
kind is not `friction`, `feature` or `deterministic-check` (`bug` included), or
when a field holds a newline or, for the tool and the proposal, a `|`. Text
output is `staged KEY for PROJECT`; `KEY is already dropped` for an entry the
owner dropped; `ID in PROJECT is already filed` for a key already published; or
`already asked as adj #N in PROJECT` when adj holds the key. The last two stage
nothing. PROJECT is where the entry went: the tool's registered project, ork for
a role harness tool (adj 1016), else the one named. The owner then works the
inbox: `ork feedback inbox` lists the entries, each showing how many different
runs reported it; a run is a different ork run id, or a spec check of a
different set of items in a project, while a feedback log entry, or a
hand-filed report without `--run`, adds none. Accept an entry once two runs
have reported it, though an entry with fewer runs may still be accepted;
`ork feedback accept KEY` publishes
one and prints `filed ID in PROJECT`, `noted on ID in PROJECT` for a repeat of an
open slice, or `ID in PROJECT is already filed`, then any `possible duplicate of
ID, ...` and `possibly covered by done ID, ID` line (S765); `ork feedback merge
KEY INTO` moves its sources into another entry; and `ork feedback drop KEY` drops
it.
`--json` prints the result object.

*Proposed (S1823):* `ork feedback consolidate PROJECT [--apply KEEPER] [--json]` calls `feedback.consolidate` and lists the groups of likely duplicate open tool-feedback slices of PROJECT, each with its proposed keeper, and changes nothing. Its text is, for each group, `keep ID: TITLE`, one indented `retire ID: TITLE` line for each duplicate, and `confirm with: ork feedback consolidate PROJECT --apply ID`. With no group it prints `no likely duplicates in PROJECT`. `--apply KEEPER` confirms that group, and its text is `retired ID, ID into KEEPER in PROJECT`. It exits 2 before dialing the daemon when PROJECT is not exactly one argument. `--json` prints the result object.

`ork note PROJECT ITEM [--] TEXT [--json]` calls `item.note` (S171).
Quote TEXT as one argument. Text after ITEM is literal even when it starts
with `-`: `ork note P S12 "- text"` and `ork note P S12 -- "-x"` both work.
`--json` may precede PROJECT or follow TEXT. TEXT `-` reads stdin, removing
its trailing newline. A blank ITEM, blank note or wrong argument count exits
2 before dialing the daemon. Blank text says `note: TEXT must not be empty`;
wrong counts say `note: takes PROJECT ITEM TEXT, got N arguments; quote TEXT`. Success prints `noted ITEM` or
`{"item":"ITEM","noted":true}`. The daemon validates the item and text,
resolves the registered project, and runs
`slicer note ITEM --text=TEXT --render --json --root PROJECT`. It uses a
writer with no run sink because this write is outside a run. After success
it refreshes only Items before returning. Notes belong to slicer; snapshots
and item detail carry its notes without an ork-owned copy. Notes are part
of v1.0 (`scope.v1-ork-edits`, owner decision 2026-10-29).

*Proposed (S392):* ork attaches the free-text values of its slicer write
calls to their flags (`--text=TEXT` of `note` and `edit`, `--title=TEXT` and
`--option=LABEL:SUMMARY` of `relay-run ask`, as it already does for
`relay-run answer`), because slicer's argument parser reads a separate value
that starts with a dash as an option. A text such as `-x` stays text. A
daemon write that succeeded reports success even when the refresh after it
fails (`adj.answer`, `adj.ask`, `item.new`, `item.park`, `item.unpark`,
`item.move`, as `item.note` does); the refresh is only freshness (adj 435).

`ork doctor` checks:
- the running ork binary: its path, resolved through symlinks
  (`os.Executable`). It is printed first and is not a pass or fail check;
- an existing daemon's build ID against this CLI's ID (S46). A mismatch
  warns and names `ork daemon restart`; it does not fail doctor or start a
  daemon. *Proposed JSON fields:* `daemon_build_id` and `warning`;
- the slicer and adj versions (`--version`);
- each vendor CLI is present, with its `--version` output; a vendor CLI that
  is missing or broken is reported and does not fail the check, because ork
  needs only the vendors a lineup uses (`doctor.vendors-optional`). The login check (by
  running a trivial command, without reading credentials) comes in S06, and
  doctor makes no model call;
- *Proposed (S178):* where slicer and adj came from, and the commands to
  upgrade them. Each of the two tools gains `resolved` (symlinks followed) and
  `install`: for slicer `checkout` (the resolved path is `D/.venv/bin/slicer`
  and `D` is a git root; `checkout` then holds `dir`, `describe`, `branch`,
  `upstream` and `behind`, the commits the upstream branch has that HEAD lacks
  as of the last fetch, or -1 without an upstream) or `venv` (`V/bin/slicer`
  with `V/pyvenv.cfg`); for adj `go-binary` (the standard library's
  `debug/buildinfo` reads `build`: `module`, `version`, `revision`,
  `modified`); otherwise `unknown`. The report gains `upgrade`, always
  present and empty when nothing is behind: a list of `{tool, reason,
  commands[], note?}` for slicer, adj and ork. A hint appears when the
  contract line is older than the lowest accepted version (slicer is behind),
  when it is newer than the highest (ork is behind), when a slicer checkout
  is behind its upstream, or when slicer or adj is missing; `--upgrade`
  prints all three whether or not anything is behind. Contract reasons say
  `older than the versions ork accepts (v12 or v13)` or
  `newer than the versions ork accepts (v12 or v13)`. With `--upgrade`, a
  current slicer or adj reason includes `(installed: VERSION)` when known;
  a version that starts with the tool name and a space loses that prefix
  (`slicer 1.22.1` prints as `1.22.1`).
  Text prints `[upgrade] TOOL  REASON`, an optional `note:` line, then each
  command on its own line, indented, after the contract line. slicer: a checkout
  gets `git -C DIR pull --ff-only` and `DIR/.venv/bin/pip install -e DIR`, a
  venv gets `V/bin/pip install --upgrade squalor-slicer`, with the note `PyPI
  install assumed; a checkout venv needs git pull and pip install -e`.
  Recognising checkout venvs outside `.venv` is not part of this hint. adj and
  ork get a pull and the documented build with the installed path filled in and
  the checkout named as a placeholder (`ADJ_CHECKOUT`, `ORK_CHECKOUT`), and ork
  also gets `ork daemon restart` by its installed path. A source that is not
  recognized gets a `note` naming the sibling README section and no commands.
  Doctor reads only local facts: symlinks, build information, and `git -C DIR`
  `rev-parse`, `describe` and `rev-list`. It never fetches, pulls, builds, makes
  a network call or runs a printed command, and a hint never changes the exit
  code;
- the slicer contract: the `contract` string of `slicer ai relay --json --root
  ROOT` against the accepted set (`roles.AcceptedContracts`, v12 and v13;
  `boundary.contract-set`, adj 470, which supersedes adj 326). Any other version fails. The check runs
  for the directory doctor is run in, and again for each registered project
  with that project as `--root`, listed as `contract.projects` in the JSON
  (`project`, `pinned`, `found`, `ok`, `error`; *proposed:* `adj_pinned`, `adj_found`, `adj_error`) and as one `contract NAME` line
  each in the text. A project fails when its pin is outside the accepted set
  or its slicer refuses with `contract_mismatch` (exit 2, no contract text;
  `slicer/docs/agents.md:712`); slicer's error object names the pinned and the
  served version. An unpinned project is checked against the accepted set alone.
  *Proposed* (S206): a project with adj on is also asked `adj contract --json
  --root PATH` (see `adj contract --help`). The entry adds `adj_pinned` (null
  when unpinned or when adj is off), `adj_found` (the contract string adj
  speaks) and `adj_error`. It fails when adj refuses with `contract_mismatch`,
  when the pin is not the version adj speaks, when the pin is outside the
  accepted set, or when the version adj speaks is outside it. An unpinned adj
  repo is checked against the accepted set alone (adj-json v1). An ok text
  line names the slicer pin, and the next indented line is `adj-json v1
  pinned`, `adj-json v1 unpinned`, or `adj -` when adj is off. A failed adj
  check ends with run `ork projects pin NAME --adj 1`, or `ork projects unpin
  NAME --adj`. Engine start reads the same contract after the slicer
  check and refuses on the same rules, before any other adj read and before a
  run record exists. A project whose path is gone is skipped (its project finding says so). The pin
  is set with `ork projects pin NAME --relay N`, which refuses N outside the
  accepted set before it runs anything, runs `slicer config relay_contract N
  --root PROJECT`, and reports the `pinned` value that `slicer ai relay
  --json` then prints; `ork projects unpin NAME` runs `slicer config
  relay_contract --unset --root PROJECT` and, for a project with adj on,
  `adj contract unpin`. Neither needs the daemon, and ork
  never writes the pin to `projects.json` or to slicer's config file itself
  (`boundary.contract-pin`, adj 97). Engine start reads the same string, and a
  `contract_mismatch` refuses the run with slicer's error and no run record.
  Doctor and the engine also validate `ai relay --json`: exact finding kinds `fix`, `owner`, `later`,
  required conformance keys (including `role_fallback` and `blocker_wait`),
  ledger role names (including `gate`), gate criteria and verdicts, outcomes,
  from v12 the `tool_feedback` key, and from v13 the non-empty `finish_runner`
  conformance entry. On v13, ork runs the closing note and the finish step
  itself for a plain run (S384, adj 407, adj 471, adj 500); see Commit and
  finish.
  The run records its version, roles and
  gate criteria for resumed runs. A gate round closes its ledger step with
  `--phase done --verdict pass|fail`. A gate report with no valid verdict line
  closes without one. *Proposed* (S204): a gate round closes with its verdict
  only when the engine accepts the round; otherwise it closes without one, and
  the retried round is a new ledger step. Embedded role prompts
  are written against v13;
- each project's path exists and is a directory; the effective check command
  (slicer's `check_command` when set, else the registry's, S246; a finding from
  slicer's reads `check_command (slicer): ...`) passes `sh -n -c` and its first word after leading `VAR=value` assignments
  resolves on PATH, or against the project directory when it contains `/`.
  Lookup is skipped for POSIX reserved words and special builtins, plus `cd`
  and `command`, plus `time`, and words containing `$` or a backtick or
  starting with `~`. A syntax finding drops the shell prefix up to its first
  marker: `sh: -c: line N: ` or `sh: N: `, and any text before that `sh: `.
  *Proposed (S295):* doctor uses the shared static check (`engine.CheckFaults`,
  the one `projects set` and run setup use): it also resolves the first word of
  each later simple command (a relative path after an earlier step is not
  looked for), skips the builtins of `sh` such as `echo`, `test` and `true`,
  and names a plain file the command lists that does not exist in the project
  directory (`check_command: "App.slnx" does not exist in project directory`).
  Doctor never executes the check command. Nonempty worktree and branch
  patterns must contain `{id}` or `{id_lower}` (*proposed*, S124); empty
  patterns use the defaults. A finding names the fix, `ork projects set NAME
  --worktree-pattern PATTERN` or `--branch-pattern PATTERN` (S161).
  *Proposed* (S265): a project whose path is a directory also gets the
  `engine.SetupWarnings` lines as findings: no check command (worded as the
  refusal, adj 191), the Go allowlist on a project with no `go.mod`, an
  implementer allowlist without `Read`, `Edit` or `Write`, and one with no
  pattern for the check command. Each names its fix. Advisory project findings
  print `[WARN]` and keep exit 0, the no-check finding included (owner-side
  decision of the S265 UI pass).
  Doctor also reads the distinct `merge=NAME` attributes in each project's
  `.slicer/.gitattributes` and checks `git config --get merge.NAME.driver`.
  Git's built-in `text`, `binary` and `union` need no configuration and are
  excluded. Missing slicer drivers produce `merge drivers missing: NAME, NAME
  (fix: run the lines slicer setup-git prints)` and the commands printed by
  `slicer setup-git --root PROJECT` (S328, adj 288 and 289). Without `--fix`,
  doctor only prints the commands. With `--fix`, its project header names the
  missing drivers, then it shows the commands and asks
  `Configure slicer merge drivers? [y/N]` per project, with Enter meaning No.
  Yes executes the printed lines in that project, configuring the clone's
  git merge drivers. Success replaces the missing finding with
  `merge drivers configured: NAME, NAME`; the project shows `[ok]` when no
  other warning remains. Failed setup or execution is reported; a failed fix
  exits 1. JSON project entries include `merge_driver_commands` when available;
  prompts and command previews go to stderr with `--json`. The registry stays
  read only. The explicit confirmation authorizes the git config change.
  The registry is read only; a missing registry is empty and is not created.
  A registry read error is advisory: JSON has `registry_error` (omitted when
  there is no error), separate from the daemon's `warning`. Text prints
  `[WARN] registry  ERR` just before the project lines, with the leading
  word `registry` of the error text dropped so the label is not repeated;
  the JSON field keeps the full text. With a readable registry that holds no
  projects (missing or empty), text prints
  ``[--] projects  none registered: run `ork projects add PATH` `` in the same
  place. Neither line changes `ok` or the exit code.
  *Proposed (S314):* with a readable registry, text also prints one owner
  line before the project lines, in one of three forms (each fits 80 columns
  for a name of about 11 characters): `[ok] owner  NAME (SOURCE); spec answers
  are filed in adj`, `[ok] owner  NAME (SOURCE); spec answers not filed
  (file_answers off)` and ``[--] owner  not set; spec answers not filed: `ork
  settings set --owner NAME` ``. SOURCE is `ADJ_DECIDED_BY` when the variable is
  set, else `setting`. The line speaks of spec answers only (*proposed, S355:*
  run answers also use the setting and `file_answers`, but the line does not
  say so); ledger answers still need `ADJ_DECIDED_BY`. JSON has `owner` (empty when
  unset), `owner_source` (`environment`, `setting` or empty) and
  `file_answers` (the registry's value, true when the key is absent; false
  when the registry could not be read). The line does not change `ok` or the
  exit code.

Text output fixtures are `testdata/golden/cli-doctor-ok.txt`,
`cli-doctor-upgrade.txt` and `cli-doctor-upgrade-unknown.txt` in the same
directory. They cover plain output and `--upgrade` with known and unknown
sources. Tests replace temporary paths with `SLICER_CHECKOUT`, `ADJ_BIN` and
`ORK_BIN`; `ADJ_CHECKOUT` and `ORK_CHECKOUT` are doctor's own placeholders.
Tests also fix vendor, locale and owner inputs. A UI pass can read these
files without running the binary or adding a test file. Rewrite them with
`go test ./internal/cli -update` and review the diff.

Doctor exits 1 when slicer, adj or the contract check fails. Advisory project
findings do not change `ok` or the exit code. A failed `--fix` sets `ok` to false
and exits 1. `roles print`
and `doctor` run in the CLI process. `status` and `projects` go through the
daemon, which the CLI starts on demand; with `--json` an error is
`{"error":{"code","message"}}` on stdout, and the text form is `ork: MESSAGE`
on stderr.

### Output

*Proposed (S318):* `status --summary [--project P]` is assembled in the CLI
from the existing daemon status, `slicer status --json --lean` and
`slicer deps --json --lean`. Without a project flag the deepest registered
project containing the current folder is selected. Slicer's blocked reasons
are kept verbatim; `needs-owner` items are added as owner blockers. Next is
slicer's next item followed by its unblocked order, deduplicated by id and
excluding held items, with existing spec-question counts. There is no ork score
or dependency traversal.
JSON has `project` plus `running`, `needs_you`, `blocked` and `next`, each
`{"rows":["..."],"more":N}`. Each section has at most five logical rows,
`+N more` for overflow and `none` when empty. Text rows wrap at 80 columns with
two spaces on the first line and four on continuation lines. JSON keeps each
row whole. Only status errors for `items` or `open`, and slicer errors, fail
the command. Non-approval needs-you runs point to `ork show RUN`; approval
rows point to `ork approve RUN`. The optional engine-run `human_checks` field
carries the card's marks with original indexes even after approval; the approval card
itself still appears only while awaiting approval. Summary lists checks marked
`later`; on an approved run its command is `ork show RUN`, since `ork check`
accepts marks only while awaiting approval.

Text output is plain lines meant to be stable. `--json` output, indented:

- `status`: `{"projects":[{"name","path","adj","needs_you","open"?,"held"?,"spec_questions"?,
  "engine_runs","active_relays":[
  {"id","items","state","worktree","begun_at","updated_at","steps",
  "running"}],"parts":{"items":{"age_ms","stale"?,"error"?}},
  "errors":[{"part","code","message"}]}]}`. `needs_you` is the project's count
  of open adj records, slicer items flagged `needs-owner`, and engine runs
  awaiting approval, paused, or stopped and not superseded (`status.needs-you`,
  adj #69). A stopped run stops counting once a newer engine run exists for
  the same slice, ordered by created time (adj #92). The *proposed* optional
  `open:[{id,key,title,refs?,options?,recommendation?}]` and `held:[{id,title}]` fields list each open adj
  record (with the refs, options and recommendation the handoff links to a held slice, S1620; adj 1081) and needs-owner item; empty lists are omitted. The *proposed* optional
  `spec_questions:[{item,keys,list}]` field lists each item whose remembered
  spec check has open questions (`status.spec-questions`, adj #475, S340): the
  question keys (`#N` for a question with no key, as `ork wave start`
  addresses it) and `list`, the command that prints them. Each open question
  counts once in `needs_you`. An item is left out when it is ready, when the
  spec no longer matches the check's fingerprint, or when it waits on an open
  adj record, which already counts. The daemon reads the questions from its
  spec cache and the fingerprint from `slicer show`; nothing is saved, so a
  restart asks again (S143). Answering stays with `ork wave start --answer` and
  `ork run --answer`. Text status prints
  these entries under the project before relay and engine rows, using the
  Overview wording (spec-question lines have no Overview row). Its engine rows use the same Needs, Running and Hidden
  classification as the Overview: committed and superseded runs are hidden
  (`ui.status-list`, adj #125). JSON keeps every engine run, including hidden
  ones. The *proposed*
  `engine_runs:[{id,item,branch?,merged?,state,wait?,pending?,question?,denials?,error?,unavailable?,
  relay_run?,roles?,activity?,tail?,tokens?,cost_usd?,created_at}]` field per project includes the linked slicer
  ledger run ID in `relay_run`, when present, and the engine run's creation
  time in `created_at`. The optional `roles`
  array and the proposed `branch` and tri-state `merged` fields are described
  in [state.md](state.md). `denials` is an optional
  array of distinct `Tool` or `Tool: command` texts from role records.
  Texts are deduplicated across roles in first-seen order. Repeats append
  ` xN`, such as `Write: /x.txt x2`
  (`ui.denials-display`, `engine.denied-command`). *Proposed (S243):* text
  `ork status` shows `(denied: N commands, first: TEXT)` (singular `command`
  for one). It counts distinct texts and cuts the first to 40 runes, using
  37 runes plus `...` when longer. `--json` retains every full denial;
  the TUI keeps its existing three-and-more display. `wait`
  contains the approval prompt, owner question, pause or stop reason. The optional
  `pending` string holds the paused run record's pending kind (`question`,
  `shape`, `lost`, `interrupted`, `budget`, `rounds` or `error`); other states omit it
  (`ui.pending-kind`). The optional `question` object carries `title`,
  `options:[{label,summary}]`, one-based `recommend` and `reason` for a paused
  structured question. Older snapshots without it still load. *Proposed (S308):*
  `active_relays` holds slicer's active relay runs plus stale manual relays from
  the board read. Both count in the text's `active relays K` count.
  The *proposed* optional `error` is a daemon-memory job or recovery error.
  The *proposed* optional `unavailable` marks a row without an engine.
  Removed-project groups are display-only and have `unavailable: true`.
  They appear in status and the TUI without changing the registry. They do
  not participate in project counts, launches, refresh or focus.
  `errors` lists failed parts (`items`, `goals`, `runs`, `open`, `decided`)
  with the tool's own code. `parts` gives each part's age in ms (0 for a part never read) and `stale`
  when the part keeps an older value; the error is the one that failed. Text: one line `NAME: needs
  you N, in progress M, active relays K`, then one line per relay, engine run (with state,
  wait reason and the `denied:` line), and error. The denied line shows at
  most three texts, then `and N more` for the remaining texts.
  *Proposed (S240, adj 526 `ui.status-text-layout`):* M in the project line
  counts the engine rows in the Running section. A relay row starts with `relay`, because
  its id is slicer's `run-` id and no owner command takes it; an engine row
  starts with its `ork-` id, which is the `RUN` of the commands. An owner
  command given a `run-` id gets the daemon's not-found message and, after it,
  `(ID is a slicer relay run; use the ork- id that starts the run's row in ork
  status)`, in text and in `--json`; ork looks no id up and matches no prefix.
  A row shows when its state began, in the local zone: `, waiting since HH:MM
  (AGE)` for a paused or awaiting-approval run (from `wait_started_at`) and
  `, updated HH:MM (AGE ago)` for any other state (from `updated_at`, which
  for a run in `checks` is when the step began); a time on another local day
  reads `MM-DD HH:MM`; a zero time prints nothing. AGE is `45s`, `4m`, `2h10m`
  or `1d03h`. The wait prints its first line on the row, as `(wait: LINE)`, each
  later line on its own line with a six-space indent, and the `; next: ` suffix
  the daemon adds with the command in backticks, as ``    next: `COMMAND` ``
  (adj 704, S689); terminal controls are removed. A run
  with a `wave` prints `    wave: ID` after the question lines and the `next:`
  line (S553, adj `ui.status-wave-line-order`). After the
  engine rows, `  finding RUN N later: TITLE` followed by ``    file it: `ork file
  RUN N` `` on its own line, or `  finding RUN N owner: TITLE` followed by
  ``    answer it: `ork finding RUN N TEXT` `` (S733), lists each open finding
  that `needs you` counts, in a hidden run too. `--json` is
  the daemon's result and has none of these.
  With no projects, text `status` prints
  `no projects: run ork projects add PATH (or run ork to add one in the TUI)`
  and exits 0. Project commands (`run`, `wave suggest`, `wave start`, and
  `status --project`) report that guide as an error and exit 1. JSON status
  keeps an empty projects array; JSON project errors use the usual error object.
- `projects list`: `{"projects":[...]}`, each as in `projects.json`, except
  that `vendor_env` keeps its keys and prints every value as `***` (S192,
  adj 701).
  *Proposed (S241):* text columns are name, path, then space-joined `adj`,
  `push`, `ui-pass-skills=a,b`, only when set, in that order. With none set,
  the third column is `-`. `notify_command=CMD` still follows when set.
  The notification cell is cleaned to one line without terminal controls.
- `projects show NAME` (S247, *proposed*): every setting of one project, from
  every tool that owns one, in one read through `projects.show`. `--json`
  prints the wire result unchanged, with `vendor_env` keys kept and every
  value masked as `***`, as `projects list --json` prints them (S192, adj
  701). Text has one
  block per owner, in this order, with a blank line between blocks and no
  indent: `ork (projects.json)`, `ork (global)`, `slicer config`,
  `slicer relay-roles` and `adj`. A line is `KEY  VALUE`; an empty string or
  a zero number prints `unset`, while `bell` and `auto_land` print `on` or
  `off` because an absent value means on. `vendor_env` prints a line per
  vendor with the names of its keys and never a value. The matrix is one line
  per row, as `r9 implementer Codex gpt-6.1-sol medium  used as codex`: id,
  role, agent, then the model and reasoning when set, two spaces, and what ork
  does with the row. The matrix block starts with `revision  VALUE` when
  slicer printed one and prints `no rows` when the matrix has none; slicer's
  rules are in `--json` only. A config with no keys prints one line `no keys`.
  The adj block prints `enabled on|off` and `config_file present|absent`. A
  part slicer could not read is one line `unavailable  MESSAGE (CODE)` in its
  block. Strings are cleaned to one line without terminal
  controls. No NAME or more than one is a usage error (exit 2) and calls no
  daemon; an unknown project is `not_found` (exit 1).
- `projects add [PATH] [--name N]`: `{"project":{...},"setup":[...]}`. The name defaults to the
  path's base name. `adj` is true when `PATH/.adjudicate.json` exists. A
  duplicate name, a relative path, or a path that is not an existing
  directory is refused (`projects.add-path`). Text: `added NAME PATH [(adj)]`.
  After registration, `engine.SetupWarnings` supplies advisory lines using
  slicer's `check_command` when set, else the registry's. Text prints each as
  `setup: LINE` after `added`; JSON carries those lines under `setup` (an
  empty array when none apply). The no-check fix names both
  `slicer config check_command CMD` and `ork projects set NAME --check CMD`,
  keeping `--allow-no-check`. The Python marker suggests `--preset python`.
  Warnings keep exit 0 and apply no preset or check settings (adj 474).
  Without PATH, text mode offers the current directory with
  `Add DIR as project NAME? [y/N]: `. Only y or yes accepts, without regard
  to case. Enter, EOF and other answers cancel with exit 1. JSON mode
  requires PATH and never prompts. No marker is required for the CLI offer.
- `projects add --scan DIR [--yes]` (S302, *proposed*): scans DIR with the same
  walk as the TUI checklist (`internal/projscan`; the folder itself, or two
  levels below it; stops at a project; skips hidden folders, `.worktrees`
  and `node_modules`; no symbolic links). DIR must be absolute and an existing
  directory; none found is `not_found`, exit 1. Text mode prints `found N
  projects under DIR:` and a row per candidate: `[x]` tracked and free, `[ ]` a
  plain git repo, `[-]` blocked (the path is registered, or another project
  holds the folder name, or another free row does) with the reason. Only the `[x]` rows are added: it asks
  `Add the N marked projects? [y/N]: ` on standard input (as for the offer
  above), or does not ask with `--yes`. With none to add it prints `nothing to
  add` and exits 0. Each row goes through `projects.add` one by one, named after
  its folder. Text: `added NAME PATH [(adj)]` or `failed NAME: MESSAGE` per row;
  any failure makes exit 1 with `N of M projects were not added`, and the others
  stay added. `--json` needs `--yes` and prints
  `{"root":DIR,"folders":N,"stopped":BOOL,"results":[{"name","path","added",
  "project"|"error"}],"skipped":[{"name","path","reason"}]}`; exit 1 when any row failed. `--scan` takes no
  PATH and no `--name`, and `--yes` is valid only with `--scan` (usage, exit 2).
  A plain git repo is listed and skipped; add it with `projects add PATH`, and
  a line ``[ ] plain git repos are not added; use `ork projects add PATH` `` follows
  the rows when one is listed (owner 2026-11-07: `--yes` stays tracked-only).
  Of free rows with one folder name one holds it and the rest are blocked
  (`name "N" is also found at PATH; add it with ork projects add PATH --name N`,
  PATH being the holder). A tracked row holds the name before a plain git repo,
  and rows of one kind go by path. A registered
  path matches after symbolic links are resolved. Names, paths and errors print
  as one plain line each. The scan quits after 500 folders or 200 projects: text
  mode then prints `stopped after N folders and M projects; scan a narrower
  folder to see more` (a limit hit in a nested folder ends the whole walk), the JSON has `"stopped":true` and `"folders":N` (both always present),
  and the none-found error adds the same words. The scan runs before the
  daemon is asked and is not asynchronous. No wire change: it uses
  `projects.add` and `projects.list`.
  An empty registry is valid; startup writes nothing and never seeds
  (`registry.no-seed`, adj 157). The first add writes projects.json.
  The TUI Welcome add guides registration through this same daemon method;
  its proposed confirmation and error layout is in tui.md.
- `projects rm NAME`: `{"removed":"NAME"}`. Removal is refused with
  *proposed* `project_busy` while any run of the project is not committed or
  stopped. This includes queued, paused, awaiting-approval and running states.
  The message names the run ids. The project stays registered.
  A planned start that loses the race to removal is refused with `not_found`.
- *Proposed (S249):* `projects setup NAME STEP [--dry-run] [--json]` runs
  one owning-tool command in the registered main checkout, leaving changes
  uncommitted. Steps are `slicer-init` (`slicer init`), `relay-roles-init`
  (`slicer relay-roles init --render`), `adj-init` (`adj init`, then enable
  the registry's adj flag), and `adj-off` (disable the flag, no tool call).
  No step passes `--force`. Dry runs print `would run: COMMAND`, run no
  tools and leave the registry unchanged. Successful writes print
  `ran: COMMAND`, with `(adj on)` or `(adj off)` for the adj steps.
  JSON prints `{command, done, adj?}`; `adj` is the current registry flag
  for adj steps, including previews. Adj writes lock the registry then
  runs through the tool call and registry save, refusing unfinished runs
  with `project_busy`. Slicer steps defer refusals to slicer. Successful
  tool writes refresh the cache; a refresh failure does not undo the write.
- `projects set NAME [--push on|off] [--wake-commit on|off] [--file-later on|off] [--wake-refile on|off] [--bell on|off] [--mute on|off] [--auto-land on|off] [--auto-answer on|off] [--auto-answer-routine on|off] [--ui-doc PATH]
  [--ui-pass-skills A,B] [--reviewer-scripts A,B] [--spec-check-rows rNN,rNN] [--ui-pass-rows rNN,rNN]
  [--worktree-pattern P]
  [--branch-pattern P] [--check CMD] [--contract-probe CMD] [--slicer-check CMD] [--round-check CMD] [--no-verify] [--check-minutes N] [--cap N]
  [--budget-minutes N] [--budget-tokens N] [--env-line LINE]... [--ref-bundle PATH]...
  [--preset go|python] [--permission ROLE=read-only|ROLE=]...
  [--allow ROLE=PATTERN]... [--replace-allow]
  [--vendor-env VENDOR:KEY=VALUE]... [--unset-vendor-env VENDOR:KEY]...`
  (*proposed*, S161; the last five groups S174; `--ref-bundle` S1420, adj 1014, decided): one flag per optional
  registry field, as in state.md. A flag that is given sets its field; a flag
  that is left out keeps the value. An empty string or 0 clears a field.
  `--ui-pass-skills` (*proposed*, S209) takes one comma-separated value
  (`a,b`) and replaces the JSON array `ui_pass_skills`. An empty value
  clears the list. The CLI trims whitespace around each name, so `a, b`
  stores `["a","b"]`. The shared validator refuses blank names, commas,
  leading or trailing whitespace, NUL, CR, LF and duplicate names in wire
  calls and on registry load and save. Errors quote the bad name; for a
  blank name they give the item's position, counted from 1. Duplicate errors
  quote the name and give both positions. `a,,b` and `a,` report item 2.
  Text uses `ui_pass_skills="a,b"` or `ui_pass_skills=unset`. `--reviewer-scripts` (*proposed*, S1123, adj 1266) takes the same comma-separated form for `reviewer_scripts`, the project scripts a claude or claude-local reviewer or gate may run as `python3 -I -B`; its text is `reviewer_scripts="a.py,b/c.py"` or `reviewer_scripts=unset`.
  `--spec-check-rows` (*proposed*, S258) takes one comma-separated list of
  matrix row ids (`r16,r24`) and replaces the JSON array `spec_check_rows`;
  an empty value clears it. The CLI trims whitespace around each id; the
  shared validator refuses an id that is not `r` and digits, and a duplicate
  (`bad_params`). Text uses `spec_check_rows="r16,r24"` or
  `spec_check_rows=unset`.
  `--ui-pass-rows` (S344, adj 318) has the same validation, trimming and
  clearing rules, and replaces `ui_pass_rows`. Text uses
  `ui_pass_rows="r36,r14"` or `ui_pass_rows=unset`. Clearing restores the
  rule defaults. Listed rows leave reviewer and gate chains. The setting
  affects new plans; an unfinished run refuses the change as `project_busy`.
  The classification rule phrases `Local spec check row (r35)` and
  `Local UI pass row (r36)` keep the S304 trial rows excluded and labelled
  even when unlisted (adj 341, 342). These phrases do not activate defaults.
  Normal runs keep the cloud rows (adj 296); the trial explicitly lists
  `--spec-check-rows r35,r16` and `--ui-pass-rows r36,r14`, then clears them.
  *Proposed (S311):* `--notify CMD` stores the per-project `notify_command`;
  an empty value clears it. A notify-only call is allowed while runs are
  unfinished (adj 279). `ork projects list` and `ork doctor` show it.
  The whole string is one executable name or path, including spaces, with
  no arguments or implicit shell (adj 358). Relative paths resolve in the
  project directory and plain names use PATH; doctor checks resolution
  without executing it.
  The proposed events are `question`, `awaiting-approval`, `paused`,
  `stopped` and `landed`; `failed` waits for a ledger read, as for `ork wait`
  (owner decision 2026-11-15, notify.failed-event).
  Successful run-record updates enqueue delivery when the effective event
  changes. Delivery runs outside the run-manager lock, independently of the
  TUI and its subscription cache. It reads the current project setting and
  claims the occurrence in the record's `notified` list before calling
  `clirun` with a ten-second timeout. Each fresh transition into a need is
  attempted once, including across restart (adj 359); same-state updates
  and reloads do not repeat it. A later question or approval in the same
  run is a new occurrence. No setting means no
  execution or notification metadata writes. Shutdown cancels and joins
  deliveries. Failed delivery logs one cleaned line and leaves the run
  unaffected; there is no retry. A crash after the claim can lose delivery.
  The command receives `ORK_EVENT`, `ORK_PROJECT`, `ORK_RUN`, `ORK_ITEM`,
  `ORK_STATE`, `ORK_REASON` and `ORK_NEXT` through its environment. The event
  distinguishes a question pause and a landing from raw `paused` and
  `committed` states. Reason and next-command text have terminal controls
  removed and whitespace collapsed to one line.
  `--check` and `--round-check` (*proposed*, S295) are verified before they
  are stored, in the project's folder of the main checkout, which is the
  registry path and the same folder the round check uses in the worktree
  (S293), not the top of the repository. The verification is static
  (`engine.VerifyCheck`) and runs nothing but `sh -n`: the shell must parse the
  command; the first word of each simple command must resolve (`PATH`, or
  relative to the folder; a path built by an earlier step is not looked for);
  and each later word that is a plain path (an extension of letters, or a
  leading `./`, `../` or `/`, or a trailing `/`; no glob, `$` or `~`; not a
  flag, a redirect target, the value of an output flag such as `-o`, a word
  after `-m`, or `./...`) must exist there. The words of `echo`, `rm`, `mkdir`,
  `touch`, `cp`, `mv`, `ln`, `tar`, `make`, `npm`, `git` and a few like them
  are not looked at, because they name files the command makes, and a `cd`
  ends the check. A `$(...)` is one skipped word and the check goes on after it;
  a subshell, a function definition or a here-document ends it (the words
  before a here-document are kept). A command that fails is refused with `bad_params`, in one
  line: `check command cannot run in DIR: PROBLEM (command: CMD); fix it, or
  store it anyway with --no-verify`. `--no-verify` (`no_verify` on the wire; not
  a field, so it alone sets nothing) stores it anyway. A project path that is
  not a directory is not verified (`ork doctor` reports it). `--no-verify` is
  remembered per project (owner decision 2026-11-10, adj
  `check.no-verify-at-setup`): the registry entry gets `no_verify_check: true`,
  and run setup, the implement-step verification and the plan warning skip the
  project's check commands. A call that sets `--check` or `--round-check`
  without `--no-verify` clears the key; a call that sets neither leaves it.
  `ork doctor` runs the same
  check on the stored command, in the project path, and adds the findings for a
  later command's first word and a named file that does not exist.
  S174 flags: `--env-line` repeats and the lines given replace the list (one
  empty `--env-line ""` clears it). `--permission ROLE=read-only` sets the
  role's preset and `--permission ROLE=` removes its entry, so the default
  applies; `ROLE=` also removes a role key that ork does not know when the
  file holds it (a hand-edited typo), while setting an unknown role is
  refused. `--allow ROLE=PATTERN` repeats and, since S265 (*proposed*, adj 190),
  adds the patterns to the role's list, from the built-in default when the role
  has no entry, and skips a pattern already there (the S174 decision made it
  replace the list; `--replace-allow` keeps that behavior). `--replace-allow`
  without `--allow` is a usage error.

  *Proposed (S307, adj 512):* `projects.set` returns `SetProjectResult`:
  `{project,added?,already_listed?}`. The last two maps hold pattern lists
  by role for this call's `allow_add`, after any preset is applied. They are
  transient and are never stored in the registry. Dry runs return the same
  result without saving. The CLI JSON prints this wrapper (and `dry_run: true`
  for a dry run). Text for `--allow` says, for example,
  `implementer: 1 pattern added, 1 already listed`, and names any applied preset.

  `--preset go|python` (S265) sets the implementer's list to the preset with
  the check command of the same call (or
  the saved one); `--allow implementer=...` after it adds, and `--preset` with
  `--permission implementer=...` or with `--replace-allow --allow
  implementer=...` is a usage error. The text line counts the roles changed
  by `--preset` and names the preset applied
  (`implementer:30 patterns (preset python)`, S811). `--vendor-env VENDOR:KEY=VALUE` sets one key (the
  first `:` ends the vendor and the first `=` ends the key) and
  `--unset-vendor-env VENDOR:KEY` removes one key, and the vendor once it is
  empty; an empty value (`VENDOR:KEY=`) is kept as an empty string. A role or a key changes alone, so a second command does not need the
  first one's values. A malformed value, `--permission` and `--allow` for the
  same role, or `--vendor-env` and `--unset-vendor-env` for the same key is a
  usage error (exit 2) before the daemon starts, and a usage error never
  quotes a `--vendor-env` value. The text line names the fields and counts
  (`environment_lines=2 lines`, `permissions=implementer:2 patterns;
  reviewer:read-only`, `vendor_env=codex:A,B`, with `default` for a removed
  role and `codex:(no keys)` for a vendor left with no keys) and never prints
  a `vendor_env` value; `--json` prints the saved project with `vendor_env`
  keys kept and every value masked as `***` (S192, adj 701; the registry
  file keeps the real values and is written at mode 0600). A refusal about a
  role starts with `permissions.ROLE: `, and an unknown role lists the valid
  roles. `--push` takes `on` or `off`. `--bell`
  (*proposed*, S224) takes `on` or `off` too and sets the registry field `bell`
  (`bell` on the wire, a boolean): `on` stores `true`, `off` stores `false`,
  and the text line says `bell=on` or `bell=off`. The TUI reads the setting at
  start, so a running TUI needs a restart to apply it. `--auto-land`
  (*proposed*, S331; adj 281) takes `on` or `off` and sets the registry field
  `auto_land` (`auto_land` on the wire, a boolean): `on` stores `true`, `off`
  stores `false`, an absent field reads as on, and the text line says
  `auto_land=on` or `auto_land=off`. A started run reads it at its gate, so
  the call is refused with `project_busy` while the project has unfinished
  runs, as `--push` is. `--auto-answer` (adj 1270) takes `on` or `off` and sets the
  registry field `auto_answer` (absent means off); the text line says `auto_answer=on`
  or `auto_answer=off`. A started run reads it when a role's report asks the owner
  a question, so the call is refused with `project_busy` while runs are unfinished; the routine flag below is refused the same way.
  `--auto-answer-routine` (S2142; adj 1410) takes `on` or `off` and sets
  the registry field `auto_answer_routine`; the text line says `auto_answer_routine=on`
  or `auto_answer_routine=off`.
  A question that ork answers sends no question notice, in an autopilot project too;
  a question that ork leaves to the owner after its mark was cleared sends one.
  At least one
  flag is required, and an unknown flag, a bad `--push`, `--bell` or `--auto-land` value or a non-number is a usage error
  (exit 2) before the daemon starts. The daemon (`projects.set`) validates the
  values and refuses with `bad_params` (a `ui_doc` that is absolute or leaves
  the project, an invalid `ui_pass_skills` name, an invalid `reviewer_scripts` item, an invalid `spec_check_rows` id, a pattern without `{id}` or
  `{id_lower}`, a negative number) or
  `project_busy` (while runs are unfinished, only for a call that sets a field
  other than `--cap`, `--bell`, `--mute` (S1204, *proposed*), `--file-later`, `--wake-commit`, `--wake-refile`, the budgets and the worktree and branch
  patterns, S265 and S224 *proposed*; owner decision 2026-11-11: a started run
  does not read `bell`; S809, adj 808: a started run does not read `file_later`; the message names the refused flags), and then changes
  nothing. `--dry-run` (S248, *proposed*) takes no value: every check a real
  call runs, including the busy check, still runs, and the call returns the
  project as it would be saved, without saving it; it still needs at least one
  field flag, so `--dry-run` alone is a usage error. JSON: `{"project":{...}}`,
  with `dry_run: true` added on a `--dry-run` call; a real call has no
  `dry_run` key. Text: `updated NAME: FIELD=VALUE, ...` in flag order, with
  `unset` for a cleared field; on a `--dry-run` call the verb is
  `would update`. The text shows the values as saved (a `ui_doc` is cleaned).
  The daemon reads the registry for each start, so a run
  that starts later uses the new values and the daemon needs no restart. A
  start whose plan was read before the change and that is admitted after it is
  refused with `plan changed; run the command again to confirm it`; run
  the command again.
- `projects pin NAME --relay N` and `projects unpin NAME` (S24): the slicer
  contract pin of a registered project, set through slicer
  (`boundary.contract-pin`, adj 97). Neither starts or needs the daemon; both
  resolve NAME in the registry file. JSON: `{"project":"NAME","pinned":N}` for
  `pin` (the `pinned` value that `slicer ai relay --json` prints after the
  set) and `{"project":"NAME","pinned":null}` for `unpin`. Text: `pinned NAME
  at relay vN` and `unpinned NAME`. Exit 2 (usage, before any tool runs): a
  missing `--relay` and `--adj` (`projects pin needs --relay N (v12 or v13) or --adj M (adj-json v1)`), an N
  outside the accepted set, or a wrong argument count. An unregistered NAME
  is `not_found` (exit 1), with a hint to run `ork projects list`.
  Exit 1 also covers when slicer fails the set or unset call (its message is
  shown), or slicer refuses the read-back after the set, for example a pin of
  v12 on a slicer that serves v13. In that case the pin stays set, and the
  message names the project, quotes slicer's error and gives the next step,
  `ork projects pin NAME --relay N` with the version slicer serves or `ork
  projects unpin NAME` (owner, 2026-10-31). On a project with adj on, that
  `unpin NAME` clears the slicer pin and the adj pin, and the message says so.
  `pin` also exits 1 when slicer
  prints no pin after a successful set.
- `projects pin NAME [--relay N] [--adj M]` and `projects unpin NAME [--adj]`
  (*proposed*, S206; adj 97): the adj contract pin, set through adj
  (`adj contract --help`), not by writing `.adjudicate.json` or `projects.json`.
  At least one of `--relay` and `--adj` is required. M outside the accepted set
  (adj-json v1), or `--adj` on a project with adj off, is a usage error (exit 2)
  before any call. With both flags the slicer pin runs first and the adj pin
  only if that call succeeded; ork then reads `adj contract --json` and reports
  the pin, not the version adj speaks. It exits 1 when that pin is not the
  version adj speaks; the pin stays set. Text forms: `pinned NAME at relay vN`,
  `pinned NAME at adj-json v1`, `pinned NAME at relay vN and adj-json v1`,
  `unpinned NAME (adj)`, and `unpinned NAME (relay and adj)`. When adj's call
  fails after slicer's call succeeded, pin says the relay pin stays set and
  unpin says the relay pin was cleared and the adj pin is unchanged (`ork
  projects unpin NAME --adj` remains the way to clear it). `unpin` with no
  flag clears the slicer pin and, when the project has adj on, the adj pin
  (slicer first, adj only if that succeeded). `--adj` clears only the adj pin.
  A project with adj off keeps the slicer-only unpin (`unpinned NAME`). JSON
  adds `adj_pinned` when an adj pin was set or cleared.
- `settings show` and `settings set [--global-cap N] [--local-slot-cap N] [--daemon-idle-minutes N]`
  (*proposed*, S174, owner decision 2026-10-29): the file-level registry
  settings, over `settings.get` and `settings.set`. `show` prints
  `global_cap=VALUE (effective N)`, `local_slot_cap=VALUE (effective N)`
  (S2138, adj 1342) and `daemon_idle_minutes=VALUE (effective N)`, with
  `unset` for a stored 0 and the effective values 2, 2 and 10 when
  unset. `set` needs at least one flag; 0 clears one; a negative number, a
  non-number, an unknown subcommand or flag and no flag are usage errors
  (*proposed*, S314: `--owner NAME` and `--file-answers on|off` also set the
  registry's `owner` and `file_answers`; `show` prints `owner=NAME|unset` and
  `file_answers=on|off` after the three numbers; `--file-answers` takes only
  `on` or `off`)
  (exit 2) before the daemon starts. Text: `updated settings: FIELD=VALUE,
  ...` with the stored value (`unset` for 0). JSON: `{"settings":{...}}` for
  both, with the keys of `settings.get`. Unlike `projects set`, `settings set`
  is not refused while runs are unfinished: the global cap is read for every
  admission and the idle minutes each time the idle clock arms. Raising the
  cap starts queued runs that now fit, with no other event; lowering it
  stops no running run. The per-vendor cap (S169) is built in and is not a
  setting; `ork vendor` shows and sets the vendor memory.
- `roles print [ROLE]`: `{"roles":[{"name","prompt"}]}`. Text: the prompt of
  ROLE as embedded, or all four with a `==== NAME ====` line before each.
- `roles matrix PROJECT` (S168): the `roles.matrix` result as one value. Text:
  slicer's matrix text, a blank line, `## ork`, then one line per row,
  `- ID ROLE: USE`. It reads through the daemon (`print` does not) and writes
  nothing; the matrix is slicer's and stays so. An unknown project is
  `not_found` (exit 1); a missing or extra argument is a usage error (exit 2).
  A Gate row is marked `used as claude`, `used as codex` or `used as grok`,
  or `skipped: no adapter for AGENT` when the agent has none. The TUI pane shows the same lines with the `## ork` section
  first, then slicer's text (owner, 2026-10-29).
- `roles matrix apply PROJECT (--file PATH | --stdin) [--dry-run] [--json]`
  (*proposed*, S250): reads a JSON change set and calls `matrix.apply`.
  Exactly one input source is required. Text prints `dry run: nothing
  written` first when `--dry-run` is set, then one line per slicer step,
  `OP ID: changed` or `OP ID: unchanged`, then each adapter warning. A result
  with no steps prints `no steps: matrix unchanged` in place of the step lines.
  JSON prints the entire wire result, including slicer's extra fields.
  A dry run asks slicer to validate without writing or rendering.
- `roles matrix copy FROM (TO... | --all) [--dry-run] [--yes] [--json]`
  (*proposed*, S261): copies FROM's role matrix to each TO, or to every other
  registered project with `--all`, through `matrix.copy`. A missing FROM, no
  TO and no `--all`, or both TO and `--all` is a usage error (exit 2). It
  always previews first with a dry run: one block per project, `PROJECT:
  would change (N steps)` with one indented `OP ID` line per slicer step
  (`OP ID: unchanged` when slicer reports no change) and one `warning: TEXT`
  line per warning, `PROJECT: unchanged`, `PROJECT:
  skipped: MESSAGE` or `PROJECT: failed: MESSAGE (CODE)`. `--dry-run` stops
  there. Failure and skipped status lines wrap at 80 columns with a two-space
  continuation indent. Set steps append only changed row fields from ork's
  planned set, compared with the target's current row, as `key=value` in the
  order role, when, agent, vendor, model, reasoning, note. Empty values and
  values containing whitespace are quoted; conditions use compact JSON.
  A failed check prints `nothing written`, asks nothing and exits 1.
  Otherwise each project's preview is immediately followed by
  `Copy FROM's matrix to PROJECT? [y/N] ` for each project
  that would change (Enter, `n` and closed input are no; with no yes it
  prints `nothing copied`), unless `--yes`, and sends one write for the
  projects answered yes, each bound to the steps its preview showed (the
  write's `expect_steps`, S548, owner decision `matrix.copy-bind-preview`)
  and to the rows it planned (the write's `expect_rows`: the preview's
  per-project `digest`, a SHA-256 of the planned rows and rule text, S558,
  owner decision `matrix.copy-bind-content`). The daemon dry-runs and plans each such
  project again and refuses one whose steps or digest differ, as when a source
  row's content or copied rule text was edited after the preview and the steps
  stayed the same,
  with `failed: ... (stale_preview)`, writing nothing to it and going on
  to the others. It then prints `written:` followed by the results
  (`PROJECT: changed (N steps)` or `PROJECT: failed: ...`), without repeating
  the changed projects' steps or warnings. Different add ids between dry runs
  fail with `add_id_mismatch`, comma-separated id lists, a statement that
  nothing was written to the project and a `preview again, then copy` hint.
  The `matrix-copy-preview`, `matrix-copy-ask` and `matrix-copy-stale-preview`
  CLI render fixtures exercise the preview, questions and refusal.
  It exits 1 when a project failed,
  including after the write; a skipped project is not a failure. With
  `--json` the questions go to stderr and stdout holds the last
  `matrix.copy` result as one value. The change is left uncommitted in each
  project, and each project keeps its own spec check and UI pass rows (rule
  named, settings listed and Local trial rows) and the rules that name them
  (owner decisions 2026-11-25 and 2026-11-24).

- `roles matrix pin P` and `roles matrix unpin P` (*proposed*, S2210; adj
  1455): call `matrix.set-pin`. Pin prints `P: role matrix pinned to ork's`,
  then `  if it differs from ork's now, run: ork roles matrix resync P`; unpin
  prints `P: role matrix unpinned; ork no longer syncs it`. Both refuse the
  project `ork`, and both clear the mark and the drift.
- `roles matrix resync P [--yes] [--json]` (*proposed*, S2210; adj 1457):
  previews through `matrix.resync` with a dry run, printing the steps as
  `roles matrix copy` does, then `committed first: PATH` for each matrix file
  with uncommitted edits. A change, or uncommitted matrix files, asks
  `Overwrite P's role matrix with ork's? Its own spec check and UI pass rows
  stay. [y/N] `, or `Commit P's matrix files? [y/N] ` when the matrix already
  matches. Enter, `n` and closed input are no; `--yes` does not ask. A yes
  writes with the preview's digest as `expect`, and the daemon refuses a
  digest that no longer matches. A changed write prints `P: changed (N steps)`
  after its `committed first:` lines, without the steps again. A matching
  matrix is written too: it stores the mark, clears the drift and prints
  `P: role matrix matches ork's; drift cleared`. With `--json` the question
  goes to stderr and stdout holds the result.
- The role matrix sync (S2210; adj 1455, adj 1457; no command of its own):
  `run.plan` and `run.start` sync before they plan, a wave syncs once before
  its first member is planned, and an autopilot pass syncs each project it
  runs before it lands. Only pinned projects other than `ork` are synced. The
  sync takes the spec lock and the main checkout lock without waiting. It
  skips with a reason when the spec lock or the main lock is held, a run of
  the project is landing, or the checkout is not on main with a merge in
  progress. The reason is the note on the plan or the start reply, and the
  launch goes on. The sync dry-runs ork's matrix against the project's. A
  change is written only when the stored mark is the matrix's current mark;
  otherwise the project is marked drifted and nothing is written. A written
  change applies with the dry run's revision as `expect`, stores the new mark,
  and commits the two matrix files and any other path that was clean before
  the write, as `Sync the role matrix from ork`. The mark is the digest of the
  rows and rules that came from ork: the project's own spec check and UI pass
  rows, and the rules that name them, are left out. A project with no matrix
  is initialised first, and a failed write removes that example matrix. A
  resync commits uncommitted matrix files first, as `Tracking edits on main
  before matrix re-sync of P`, and only then applies the sync.

- `doctor`: `{"ok","tools":[{"name","required","present","path","version",
  "ok","error"}],"contract":{"accepted":[10,11],"found","ok","error",
  "projects":[{"project","pinned","found","ok","error","adj_pinned","adj_found","adj_error"}]},"binary",
  "projects":[{"name","path","findings":[]}],"registry_error"?}`,
  where `binary` is the path of the running ork binary (empty when it cannot
  be read). Text: one `[ok]`, `[--]`, `[WARN]` or `[FAIL]` line per check, and
  the first line is `[ok] ork  PATH`, or `[--] ork  path unknown: ERROR`
  when the path cannot be read. In `contract`, `found` is `Contract: ` plus
  the `contract` string from `slicer ai relay --json --root ROOT`, where
  ROOT is the directory doctor runs in ("Contract: relay vN"), and `ok` is
  false when the global check or any project entry fails. Each
  `contract.projects` entry is a registered project asked with its own
  `--root`: `pinned` is the pin or null when the project is unpinned or when
  slicer refused (the `error` then names the pinned and the served version),
  and `found` is the bare contract string ("relay vN"). Both formats are
  kept on purpose. A failed project's text line ends with ork's next step.
  For a refused slicer pin it is ``run `ork projects pin NAME --relay N` with
  the version slicer serves, or `ork projects unpin NAME` ``. For a slicer pin
  outside the accepted set (S234, *proposed*) it names one backticked
  `ork projects pin NAME --relay V` per accepted version, joined by `or`, then
  `, or` and the backticked unpin command. On a
  project with adj on, that `unpin NAME` clears the slicer pin and the adj
  pin. An adj failure ends with run, then one backticked
  `ork projects pin NAME --adj V` per accepted adj version, joined by `or`,
  then `, or` and the backticked `ork projects unpin NAME --adj`
  (`internal/cli/pin.go`, `adjPinOrUnpin`).
  Projects have one `project NAME  PATH` line each, with
  findings indented below. Every finding is stored on one line.

## Testing

`testing.strategy`:
- The state machine runs against fake `claude`, `codex` and `grok`
  executables that replay fixture JSON: success, FAIL verdict,
  rate-limited, auth error, a crash, and a read-only role that edits.
- The slicer and adj adapters are tested against recorded CLI output,
  refreshed per tool release.
- TUI models are tested as pure update functions.
- Real runs are covered by a manual checklist per vendor.

## Build order (proposed)

Each step is usable or testable on its own:

1. **Vendor spike.** Fill in the capability table with real runs on a
   throwaway repo. Capture fixtures.
2. **Core.** Registry, slicer and adj adapters, read-only TUI
   (Overview, Roadmap, Decisions, external relays). Cut into three
   slices (`plan.s02-cut`): S02 core and adapters, S11 TUI shell and
   Overview, S12 Roadmap and Decisions. Before the daemon, the TUI calls
   the adapters directly behind one interface (`dash.pre-daemon`) and
   polls them (`dash.refresh`).
3. **Daemon, socket and CLI.** `ork status`.
4. **Engine for a single implementer.** setup → implement → checks →
   review → gate → approve → commit, on one vendor, with the ledger.
   Cut into three slices (`plan.s04-cut`): S04 engine core on a fake role
   runner, S16 the Claude adapter, and S17 the CLI to run, approve, answer
   and stop one slice (`engine.owner-surface`). A role left running by a
   crashed daemon is marked lost and its slice paused (`engine.restart`).
   An implementer with no registry allowlist gets a narrow built-in one
   (`launch.default-allowlist`).
5. **Waves and caps.** Several items, queueing, failure isolation.
6. **Three vendors, fallback, fingerprint, budgets, owner questions.**
7. **Live role detail.** S07 adds stage bars, a stream-event sparkline and
   4 fps animation while a run is visible. S99 adds live assistant output and
   usage detail.
8. **Architect on size L, split, slivers.**
9. **Landing help.** Ready-to-land list and merge detection.

### Relay board information (S97, proposed)

Running rows and the run pane show slicer's relay board information
(`slicer/docs/tui.md:183-270`). The compact row pipeline marks the running
role in brackets and adds last heard beside the bar with `!` after 10 minutes and `!!`
after 30 minutes (the stale cutoff) or for stale runs. Stale runs stay visible and freeze elapsed time at their
last event. The pane keeps the S55 tree and adds the colored role pipeline,
implementer round count, last heard, waiting roles, repeated role counts,
and failed-gate reasons. Engine-only panes derive these from role records.

The proposed `source.Snapshot.BoardRuns` and snapshot wire `board_runs`
carry stale and recently ended ledger runs. A second `RelayRuns` read uses
`active=false`; the active read and `ork status` output stay unchanged.
This read is not a new cached Part. Direct snapshots and daemon snapshot
requests read it separately; status makes no board read. The adapter bounds the payload to stale runs
and ended runs updated within an hour of read time. Recent applies the
exact hour cutoff with the injected render clock, sorts newest first,
and sits between Running and Ready to land in the cursor order. It shows
outcome, items, wall time, ended age, and role counts. Enter opens
a read-only ended-run pane. Run duration and ended age use `begun_at` and
`updated_at`; the ledger has no ended timestamp. The first duration is wall
time, including waits. The parenthesised figure is active time: the union
of `begun_at` to `updated_at` intervals for done or failed implementer,
reviewer, gate and architect steps. A completed step's `updated_at` is its
end time. Overlaps count once; orchestrator and still-running steps are
excluded. Wall time appears alone when no completed worker step has usable
times. Recent counts all recorded
steps of each role, including nested steps and repeated rounds. Review and
gate show a dash when no step of that role is recorded, also for relays
started elsewhere. The dash makes no claim about unrecorded work.

The proposed `source.Snapshot.EngineRunsError` and snapshot wire
`engine_runs_error` (omitempty; adj 703, S234) carry the text of a failed
run-store list, and are absent when the read worked. The snapshot still lists
the runs it could read. A reading with the field set neither rings the bell nor
takes the engine-run baseline, so a failed first read does not make every old
run ring on the next good read. `ork status` is unchanged.

### Live role activity (S07)

The Overview puts the ASCII stage bar after elapsed time. Narrow rows drop
tokens, pipeline, role details, heard, then the bar. The pane puts the bar above the
pipeline, with last heard on the bar's line, and the ten-cell activity sparkline below. The bar measures
completed roles, with an architect cell when present; a fix round resets roles
whose latest steps precede the new implementer step. A running cell pulses
through `~~`, `~=`, `==`, `=~`; stopped, paused, stale and ended runs freeze at
`~~` and omit activity. Sparkline levels scale to the window maximum, using
blocks in UTF-8 locales and `._-=+#` otherwise. An all-zero window is flat.

A separate `Config.FrameAfter` seam sends `frameMsg` every 250 ms while an
Overview Running row, live ledger row or live run pane is visible. One timer
is armed at a time and the next frame disarms it when nothing qualifies.
`treeFrame` advances only on frames. The one-second schedule ticker is
unchanged. There is no S07 bell, budget bar or write action.


## Self-hosting (engine.self-host, adj 166)

The daemon keeps running the binary it started from. Relay worktree builds
never replace it. A project is self-hosted when the daemon's VCS build
revision is a commit in that repository (`git cat-file -e REV^{commit}`).
Development builds without a revision and unknown revisions do not match.
There is no registry setting for self-hosting.

A wave may contain at most one slice whose Files touch `internal/engine`,
`internal/daemon` or `cmd`. The daemon refuses a conflicting wave before
starting any member and names both slices. Waves marks the conflict before
launch. One such slice may run with other slices.

*Proposed (S218):* `wave.suggest` and `ork wave suggest` put a second such
slice in a wave of its own after the first, so every suggested wave can be
launched as shown. In each of slicer's parallel sets the first slice whose Files
`EngineSlice` flags stays; every further one moves, alone, into a new wave
right after that wave, with the reason `engine: ID` naming the slice kept.
The waves are renumbered 1 to n, so a slice that waited on a deferred one
still comes after it. ork reads each placed item's Files with `slicer show`,
at most eight at a time, and skips the reads when no wave holds two items.
A read that fails leaves that item as a plain slice and the suggestion still
succeeds; the refusal at `wave.start` stays the guard. A deferred slice runs
alone unless the owner adds another slice by hand. This is an exception to
showing slicer's suggestion as is (`wave.selection`; owner decision
2026-11-07). `--next` narrows this engine-safe result to the selected
planned wave and its first parallel set within the cap (adj 692), so
filtering never recombines engine slices that the rule separated.

*Proposed wire fields:* each status project carries `self_host` and
`behind_main`. A self-hosted daemon is behind when its build revision differs
from the tip of the branch the main checkout is on and is an ancestor of
that tip. Detached HEAD, an unborn branch or a failed Git read does not
establish that it is behind. The notice and wire field still say `main`.

*Proposed (S131):* each snapshot or status read checks the checkout with one
`git rev-parse HEAD --symbolic-full-name HEAD`. The daemon caches the result
by project path, build ID, tip and ref, with at most one entry per registered
path. A changed key replaces the entry; failed reads are not cached.

*Proposed behavior and wording:* `daemon behind main: restart with ork daemon restart`.
It fires on any landing on the base branch, not only engine landings, while
no run is active. In the status line it replaces the stale-build marker while shown;
otherwise the stale marker still shows for a differing build. Text doctor
prints `[WARN] daemon behind main: restart with ork daemon restart` on stdout.
Doctor also shows it while roles run, adding the indented line
`roles are running; restart waits` below it. `ork daemon status` shows behind-main
while roles run too; neither command starts a daemon for this read.
Status prints `ork: warning: daemon behind main: restart with ork daemon restart`
on stderr. ork never restarts the daemon on its own.

*Proposed (S315; adj 231, 232):* a project's optional `build_command`
is set or cleared with `ork projects set NAME --build CMD`. Status carries
the command with the self-host flags. When it is set, status, doctor and the TUI status line use
`daemon behind main: restart with ork daemon restart --rebuild`. The TUI's
landed action line offers the same command after reading the post-landing
snapshot, only for a self-host project that is behind and has the command.
Without a command the notices keep the plain restart hint.

`ork daemon restart --rebuild` reads status before building. It refuses if a
relay or engine run has a role running, naming that run, even with `--force`.
An unknown or unreadable status fails closed. A non-self-host project is
refused; a missing command names `ork projects set NAME --build CMD`.
The CLI runs the command through `sh -c` in the registered project directory,
with a ten minute timeout and clirun process-group cleanup. A build failure
prints its last twenty output lines and `daemon not restarted`; the old
daemon stays running. Only a successful build reaches the existing stop and
restart path, whose busy check still applies if work started during the build.
Before stopping, the CLI validates and captures an on-disk executable for
the restart. A deleted-executable suffix is removed before validation. If
the installed file is missing, it says `daemon not restarted` and keeps the
old daemon running. A build that cannot start includes its underlying
start error when there is no captured output.
A project does not rebuild on its own unless it opts in (next section). For ork use
`ork projects set ork --build 'sh ./build-only-in-home-dir.sh'`.
This writes outside the workspace to `~/.local/bin/ork`, so the owner or a
session with approval must run it. `build-in-home-dir.sh` stays available
for manual build and restart. Doctor checks the build command without running it.

*Proposed (S431; adj 464 `selfhost.auto-rebuild`, which supersedes adj 232;
adj 465 `selfhost.auto-rebuild-restart`):* a self-host project that sets
`ork projects set NAME --auto-rebuild on` lets the daemon rebuild and restart
itself. The registry field is `auto_rebuild`, off by default; the daemon
refuses `on` without a `build_command` or for a project that is not self-host,
and refuses clearing the command under it. A started run does not read it.

- **Trigger.** The daemon looks after a landing (the run record gets its
  landing time), when it starts, and when `auto_rebuild` is set on. It acts
  when the project is self-host, behind main, opted in and has a build command.
  One project drains at a time. By S721 (adj 761
  `selfhost.rebuild-skip-inert`) it starts no drain, holds no role and builds
  nothing when every file that differs from the running build to main is inert.
  The inert files are `*_test.go` files, files under `docs/`, `decisions/`,
  `landed-changed/`, `.slicer/` or a `testdata/` directory, and `*.md` files in
  the repository root. Any other file, such as `go.mod`, a script, a non-test
  `.go` file or an `.md` file embedded in the binary (`internal/roles/prompts/`,
  `internal/cli/ai_instructions.md`), drains. So does a diff that cannot be read,
  an empty diff and a daemon build id that ends in `+modified=true`. The diff
  turns off rename detection (`--no-renames`), so a file moved to an inert path
  still lists its old path. It runs from the running build, not from the last
  landing, so a later landing
  that changes code drains and the skipped files go into that rebuild. The
  daemon is still reported behind main.
- **Build (S777).** The daemon sets the hold when the drain starts, before the
  build (*proposed*, S1638: the owner decision of 2026-12-09 replaces the
  build-first timing of adj 797 and adj 798), and builds while roles run:
  through the same code as
  `ork daemon restart --rebuild` (`daemon.RunBuild`: `sh -c`, in the project
  directory, ten minute timeout, process-group cleanup), writing the installed
  path the command writes. It then validates the executable as the CLI restart
  does (`daemon.PrepareRestartExe`, moved from `cmd/ork/start.go`). The build
  takes the project's landing slot (`Landings.Acquire`), so a landing in
  progress finishes first and a landing that wants to start waits for the build
  to end. Status says `rebuild pending: building` meanwhile. A failed build
  releases the hold and starts the queue at once, with the current build
  (*proposed*, S1638). A landing that waits for the slot
  reports the memory-only wait `landing waits for daemon build` (S784;
  `engine.LandBuildReason`, in `EngineRun.Wait`, no run-record or wire field).
  The text shows once the build holds the slot: the status state `building` also
  shows while the build waits for a landing in progress, and a landing that waits
  behind that landing shows no wait text. The hold wait has priority when both
  apply.
- **Drain.** From the start of the drain, before the build, the daemon holds
  every new role start: an engine run's role (before it takes its vendor slot, and again after it), but
  no spec check role (S1365; adj 997: it would keep the spec lock). The hold
  only blocks a start; no drain code path cancels a role. A running role, a
  check or a landing finishes. A held run reports the wait
  `waiting for daemon rebuild`, which does not include the build time. Status,
  `ork status` and the TUI status line say
  `rebuild pending: waiting for N roles` while roles run. A queued run, a pause
  and an approval wait count as nothing: none has a role. A run counts as held
  only when a start waits at the hold and none of its roles or checks runs.
  While the hold is set a new run queues and no queued run starts (*proposed*,
  S1638); queued runs start in their old order on the new daemon. After 20
  minutes from the end of the build
  (`daemon.RebuildHoldLimit`; S1365, adj 997 `selfhost.rebuild-drain-limit`) the
  daemon releases the hold: held starts and the queue go on with the current build, status
  says `rebuild pending: hold released; restarts when no role runs`, and the
  daemon restarts at the first moment no role, check or job runs. Once a limit has passed since the release and no implementer or split part role of a local vendor runs, the drain sets the hold again, and the next limit releases it again; this repeats until the daemon ends (S2192, adj 1436).
- **Restart (adj 465).** The daemon closes admission under the manager lock and
  ends. Once `Run` has joined its runs, and before it releases the lock, it
  starts `ork daemon run` from the new executable, detached, in its own session
  and with stderr in `daemon.log` (`daemon.StartExe`, the CLI's start code).
  The successor retries the lock for two seconds, takes it and recovers the
  runs. Before ending, the old daemon sets `rebuild_resume` in the record of
  each run whose role start is waiting at `Engine.HeldForRebuild()`. Only these
  held runs are marked: queued runs, owner pauses (including earlier interrupts)
  and approval waits keep their existing behavior. After recovery pauses the
  interrupted runs, the successor uses the ordinary retry path to resume each
  marked run, including waiting for a cap slot. It consumes the marker before
  attempting the retry, so a failure is not retried at the next startup. No
  owner command is needed (S439; adj 467 `selfhost.auto-rebuild-resume`).
  Marker writes are best-effort: a failed write is logged and the daemon still
  exits; that run falls back to the ordinary interrupted pause.
- **A failed build or an unusable executable.** The old daemon keeps running and
  the hold is released, so held runs go on with the old build. Status carries
  `daemon not rebuilt: build failed (exit 1)` and the last twenty output lines
  (`rebuild.output`). The daemon does not try again until main moves; a later
  landing clears the failure and may start a new drain.
- **Off (the default).** Nothing is held or built. The behind notice and
  `ork daemon restart --rebuild` stay as above.

A successor that cannot start leaves no daemon; the next `ork` command starts
one from the installed file, which is the new build. A build that leaves the
daemon's own executable at the running revision (read with `debug/buildinfo`)
is a failed rebuild too: the daemon stays, because the successor would start
the same build and rebuild again with no end. During a drain a held run still
counts as active work, so `ork daemon stop` is refused and an idle exit cannot
fire; `ork daemon stop --force` ends the drain, releases the hold and cancels any
role that runs.

### Live role output and usage (S99)

`Request.OnEvent func()` still counts stream events. Its sibling
`OnLive func(Live)` carries assistant text and token increments. The engine
keeps a UTF-8-safe 2048-byte tail and a token counter beside the activity
ring under the same mutex. Hooks capture the attempt generation; old hooks
cannot update a newer attempt. Each attempt resets the data; after it ends
the live read is empty. Nothing in this buffer is written to the run record
or report files.

The daemon adapter masks qualifying run-environment values before invoking
OnLive (the rule is in tui.md). It buffers possible secret prefixes
across text events, masking an unfinished prefix at final flush. Claude
message-start usage establishes the new message's
input, output and cache counts. Message-delta usage replaces cumulative
counts for that message, emitting only the difference. The measured stream
fixture's final message total and result total both equal 23763 tokens;
message-start usage is provisional and must not be added a second time.
Codex assistant text comes from completed agent-message items. Its usage
arrives at turn completion, with input plus output tokens. The measured
Codex fixtures contain no per-item usage to compare with the turn total.

Final Result tokens and cost still populate RoleRecord. The proposed
`engine_runs[].tail` is transient text; `tokens` sums recorded roles and live
usage, and `cost_usd` sums recorded costs only. Proposed role `tokens` and
`cost_usd` display fields carry recorded values. The pane joins engine roles
to linked ledger nodes by step ID, retaining the ledger's tree. Source-less
ledger runs have no engine output or usage.

The proposed snapshot flags `usage_known` and `live_usage_known` distinguish
available run usage from current-attempt usage, including reported zero.
The live hook marks a usage event with `Live.UsageKnown`; text alone does
not mark usage. The proposed `tail_truncated` flag records memory-cap cuts
so the pane can mark the first wrapped tail row. These flags stay in memory
and add no persisted record fields. *Proposed* (S129): a finished role has
recorded usage when its tokens or cost is non-zero, and a known cost when
`cost_usd` is non-zero, regardless of vendor. Zero tokens with zero cost
show `tokens -  $-`.

*Proposed* (S129): a round writes final usage before ending its live attempt.
The daemon reads active live usage by role before reading the run record.
It adds live tokens only for role names still running in that record, once
per name. A role that ends between the reads contributes its recorded tokens
only, so the total neither dips nor counts that role twice.
