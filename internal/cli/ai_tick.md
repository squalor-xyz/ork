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
