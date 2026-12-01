# Manual steps and failures

The steps the outer session or the owner does by hand in a slice relay today,
and the failures seen in relay trials. Each row names its source and the
ork capability that addresses it. Since the 2026-10-18 interview, the ork
engine replaces the outer session and the orchestrator agent outright
(`launch.mode`), so every row in "Still manual" is in v1, except changelog
conflicts, which have the *proposed* S180 resolver in v1.1. Landing after
approval is in v1
(`landing.in-ork`, #162, which supersedes `landing.v1`; S119). The harness
failures at the end no longer apply to ork runs, because no role spawns or
hands back to an agent. Paths are in the sibling repos under
`squalor-xyz/`.

Short sources used in the tables (deleted from the agents repo on 2026-11-30;
read them with `git -C ../agents show d7f869f:PATH`):
- `playbook`: `multi-agent-workflows/playbooks/slice-relay.md`
- `trial`: `multi-agent-workflows/info/2026-10-15-nested-relay.md`

## Already handled by slicer

The 2026-10-16 outer-session wishlist became slicer s322-s329, and all of them
are done. ork should call these commands and not rebuild them.

| Former manual step | slicer now | Item |
|---|---|---|
| Hand-assembled orchestrator briefs | `slicer ai relay-brief` | s322 |
| Open owner decisions kept in prose | `needs-owner` hold, `slicer decide` | s323 |
| Parallel pairs chosen by regex | `next --batch` with disjoint files | s324 |
| Stale render after every landing | `check` names a stale render | s325 |
| Closing the steps by hand at run end | `relay-run end --close-steps` | s326 |
| About seven hand-run steps per landing | `slicer land` | s327 |
| Filing with eight flags plus promote | one `import` | s328 |
| No retire command | `slicer retire` | s329 |

Source: `slicer/.slicer/render/ROADMAP.md`, rows s322-s329.

Wave planning by hand became s376 (`slicer plan-parallel`), done on
2026-10-18.

## Filing requests in ork

S170 handles filing a thin slice from an owner request: `ork new PROJECT
TITLE --why TEXT`, or `n new slice` on the Roadmap. From an existing note,
use `ork new PROJECT TITLE --from ITEM --from-note N` (CLI only). ork calls
slicer's add and promote commands, with a stable key for retries. Completing
the remaining spec sections stays manual (S179).

## Still manual

| Step or failure | Source | Candidate ork capability |
|---|---|---|
| Setup per slice: read the size, run `relay-roles recommend`, confirm the lineup with the owner | `slicer ai relay` Setup | Gather the inputs and present one confirmation per wave |
| Create the worktree and branch, run `relay-run begin`, then spawn the orchestrator, in that order | `slicer ai relay` Order | Run the deterministic prefix in order, with absolute paths and `git -C` |
| Copy the environment lines verbatim into every brief | trial, table of failures | Read them from the project's AGENTS.md and inject them |
| Check each run report: the first line, and a last line of `nothing left running: yes` | `slicer ai relay` Order | Parse and validate the report shape |
| File each report's later notes on the affected items | `slicer ai relay`; playbook Lessons | File them through `slicer note` after owner review |
| Forward a role report that reached the outer session to its orchestrator | playbook, Claude Code specifics | Route reports by the `.relay/<id>/<role>-report.md` file |
| Save mailbox stats before removing a worktree; the mailbox goes with it (the ledger moved to the git common dir in slicer s298) | `agents@d7f869f:multi-agent-workflows/README.md:114`; trial | Keep the stats before cleanup (`relay-stats.sh`, which did this, was deleted with the agents repo's relay scripts) |
| Land passed branches one at a time, which is the bottleneck | playbook Lessons | Batch the merges, then run one suite on main |
| Turn on pushing after a landing for the ork project (S119): run `ork projects set ork --push on` (S161; it is refused while the project has unfinished runs). It is off by default. Reopen the dashboard, then the approval card says it pushes ("Approve lands and pushes it, then removes its worktree and branch.") | adj 162 (`landing.in-ork`), owner decision 2026-10-26 | `ork projects set NAME --push on` (S161) |
| Change the global run cap or the daemon idle time: edit `global_cap` or `daemon_idle_minutes` in `projects.json` | `docs/state.md` (projects.json) | *Proposed (S174):* `ork settings set --global-cap N --daemon-idle-minutes N` (`ork settings show` prints both, stored and effective) |
| Change a project's environment lines, a role's permissions or a vendor environment variable: edit `environment_lines`, `permissions` or `vendor_env` in `projects.json` | `docs/state.md` (projects.json) | *Proposed (S174):* `ork projects set NAME --env-line LINE`, `--permission ROLE=read-only`, `--allow ROLE=PATTERN`, `--vendor-env VENDOR:KEY=VALUE` and `--unset-vendor-env VENDOR:KEY`; a role or a key changes alone |
| Changelog conflict on every merge | playbook Lessons | *Proposed (S180, S238):* landing resolves a conflict in root `CHANGELOG.md` with an entry-aware merge in Go, branch additions first, even when other files conflict; ork commits the merge itself. Other conflicts pause the run with a one-line message: resolve them in the worktree, then `ork retry RUN` |
| Limit parallel relays to about four on 8 cores; suite takes 20-40 min under load | playbook Lessons | Throttle a wave and put realistic suite times in the brief |
| Catalog ID collisions between parallel slices; decisions filed at landing | `adjudicate/.slicer` slice S38 Git section | Queue catalog filings and apply them at landing |
| Relay contract copies drift between repos | slicer s373 | Check the contract version, keep no copy |
| Upgrade slicer, adj and ork by hand, then check `ork doctor` | `docs/orchestrator-parity.md` row 7.5 | *Proposed (S178):* `ork doctor --upgrade` prints the commands for the owner to run; ork runs none of them |

## Failures that point at harness behavior

ork cannot fix these. They constrain any design that spawns or waits on
agents.

| Failure | Source |
|---|---|
| One session across a queue grew to about 256k context; a model cannot compact itself | trial |
| Sleep loops and Monitor keepalives left running after a report | playbook, Claude Code specifics |
| Hand-back not delivered once; orchestrators idle without reporting | trial, Open |
| Orchestrator launched without effort had to be relaunched | playbook, Claude Code specifics |
| A `cd` in the outer session moved the directory under running agents | playbook, Claude Code specifics |
| Permission prompts from depth-2 agents never tested outside auto mode | trial, Open |
