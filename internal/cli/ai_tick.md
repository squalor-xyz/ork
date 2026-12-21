ork wave tick P --json

Act on its next list in order.

Check CI. Treat a red main as the first job before other tick work.
Land each landable run, then push main.
For routine owner questions, take the recommendation.
Batch architectural or design questions into one question to the owner.
Refill free slots up to the configured cap.
When ready is below the threshold, spawn a strong-model subagent to spec ahead:
ork wave spec-ahead P

Rebuild the daemon only when it is behind main and idle:
ork daemon restart --rebuild

File tool friction as slices. Follow the shared feedback entry:
ork ai feedback

Never move a run from a local model to cloud without first fixing why the
local run failed. Keep each tick report to a few lines.

Before a --yes reconfirm of a changed plan, read `ork run P ID --questions`
and the spec-check findings. In Claude Code, the guard that
`ork ai hook --install` adds denies a blind --yes while spec questions remain
open.

Land, then push main. On an index.lock or push race, retry; do not force.

Commit tracking edits promptly. Uncommitted edits on main block landings.

A stopped run's reused worktree blocks setup. Name it, and ask the owner
before you remove it.

Before you file a finding, check that no other process has filed it already.
Run `ork feedback inbox` for tool feedback, and `slicer find TEXT` for a slice.

Spec-ahead: when fewer slices are ready than the threshold, run the spec-ahead
step above.

Watch local runs with `ork wait`. Answer only read-only permission asks
yourself; send every other permission ask to the owner.
