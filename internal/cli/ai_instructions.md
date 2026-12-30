# Driving ork from the command line

The ork tool runs slicer slices as relays across projects: a worktree, an
implementer, checks, a reviewer, a gate, then a landing. Every command takes
--json. For the relay contract itself, run slicer ai relay; this guide does
not repeat it.

## Check first

- ork doctor: slicer, adj, the vendor CLIs and each project's pin. Exit 1 means
  fix that before anything else.
- ork status --project P: runs, what needs you, open spec questions.
- A command starts the daemon when none answers. After a new ork build, a
  daemon restart is the owner's step; commands warn while the build differs.

## Launch

- ork run P ID --yes: print the plan, run the spec check, start one slice.
  Without --yes it asks Start this slice? [y/N]. Input that is not a terminal
  is never read for answers.
- ork run P ID --questions: print every open spec question and start nothing.
  Exit 3 means questions are pending.
- ork run P ID --yes --answer KEY=LABEL: answer every question and start. A
  question with no key is #N.
- ork wave start P ITEM... --yes: the same for several items; an answer is
  --answer ITEM:KEY=LABEL.
- Read the plan before you confirm. A project with no check command is
  refused, unless --allow-no-check.

## Ids

RUN is the ork- id that starts a run's row in ork status. The run- id of a
relay row is slicer's, and the commands refuse it. A wave id starts with wave-.

- ork answer, ork retry, ork fix, ork approve, ork check, ork dismiss,
  ork file, ork finding, ork show take RUN.
- ork stop and ork approve take RUN or a wave- id.
- ork check RUN N marks human check N. ork file RUN N files finding N as a
  slice. When file_later is on, ork wait --wake files every open later
  finding the same way.
- ork wait takes RUN, several RUN, or none (every unfinished run of P).

## Steer

- ork answer RUN TEXT [--read PATH]: answer a run paused on a question. It returns once
  the run has resumed; --wait waits until it rests. --read PATH grants read-only access for the rest of the run; TEXT grants nothing.
- ork finding RUN N (accept | TEXT): answer owner finding N, which never pauses
  the run. accept takes the finding's recommended option; TEXT is a free-text
  answer. ork status names the command under each owner finding.
- ork retry RUN [TEXT]: run the paused role or step again, with an optional
  note. It returns like answer. It also resumes a stopped run. A retry keeps the
  vendor row the role was on; ork retry RUN --restart-chain restarts the role's
  vendor chain at its first row, skipping a vendor still out. ork retry RUN
  --merge-main fast-forwards the run's branch to main first (a paused run with
  no commit of its own) and keeps its uncommitted work. It takes no TEXT at a
  rounds pause: the checks then run before the next implementer round, and the
  note goes with a later retry. At another pause the step the pause names runs
  as usual. Git refusing the merge refuses the retry and changes nothing.
- ork fix RUN TEXT: send a fix note to a run at its approval card. It returns
  when the run rests again.
- ork stop RUN: stop a run. ork dismiss RUN: clear a stopped run from Needs you.
- ork show RUN: why a run is paused, its reports and checks. ork show RUN NAME
  prints one report or log.
- A pause with no question, such as lost or interrupted, takes ork retry. ork
  answer and ork fix do not work on it.
- A pause that reads "hung: no output for 30m" means ork killed a role that
  sent nothing for 30 minutes. Detected machine sleep is excluded from that
  time, so a wake alone does not cause it. ork does not retry for you. Read the
  reason, then run ork retry RUN: the same role runs again and is told the
  earlier process was lost.

## Owner-only steps

These steps are the owner's alone: ork approve (and ork check, which marks a
human check), adj answers (ork adj answer), and scope or design questions from
a spec check or a role. A run that passes the gate with no owner finding and a
green check lands by itself, unless the project turned auto-land off, so
approve is rare. Ask the owner in an interactive question. Relay the owner
pick from an interactive question only. Do not guess an answer or pipe stock
answers.

## Tool feedback

One entry format is shared by ork, slicer and adj.

- ork ai feedback: print it (fields, kinds, key rule, report line).
- ork feedback P --tool T --kind K --proposal TEXT --evidence TEXT --by NAME [--item ID] [--run RUN]: stage an entry from outside a run in the feedback inbox, with a role's key and routing; nothing is published until accepted.
- ork feedback inbox: list the staged entries, each showing its run count. Accept an entry that shows 2 or more runs; an entry with fewer stays in the inbox, though the owner may still accept it. ork feedback accept KEY: publish one after the owner answers y. ork feedback merge KEY INTO; ork feedback drop KEY.
- ork feedback consolidate P [--apply KEEPER]: group likely duplicates; --apply retires one group into its keeper.

## Watch without polling

- ork wait RUN --until awaiting-approval,paused,stopped,landed --timeout 30m
  blocks until the run changes and prints it. A pending question always ends
  the wait.
- ork wait --project P --wake --until question,stopped,landed --timeout 1h prints a short status and, when the project settings say so, commits tracking files and pushes, before the wait and again after it; with wake_refile on it also re-files a clash with origin. ork refile P does that by hand.
- Exit codes: 0 changed, 3 question pending, 4 nothing active, 5 timeout,
  6 a role round ended (only with --stage).
- ork status shows each run's row with when its state began, as waiting
  since or updated, so a changed state shows in that line.
