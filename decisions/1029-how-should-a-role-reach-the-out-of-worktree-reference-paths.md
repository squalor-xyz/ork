---
{
  "id": 1029,
  "title": "How should a role reach the out-of-worktree reference paths a slice cites (S1487, S1488, S1489)?",
  "status": "decided",
  "key": "roles.cited-reference-paths",
  "tags": [
    "roles"
  ],
  "asked_by": "Claude (spec subagent)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion answer in the ork orchestrator session, 2026-12-07 03:2x ET",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Three ork slices filed 2026-12-07 from slicer-go runs: S1487 (S31 implementer: Read, Glob, ork api outline and the SLICER_PY_SRC parity Check on /home/jon/code/squalor-xyz/slicer denied; 'permit them or fail the run before the implementer starts'), S1488 (S37 cites ../slicer/docs/tui.md; the brief's Workspace limit allows only the worktree, temp dir and report path) and S1489 (check before a role starts that each cited path is readable under its hook). Older open slices ask the same: S1112, S1126, S1138, S1140, S1241. Today a role reads outside the worktree only in the run's refs dir (adj 959, a read-only --add-dir grant) filled from the project's fixed ref bundle (adj 1014, files by base name); the brief says the sandbox denies the originals (internal/engine/brief.go, Reference copies). ork itself runs Check lines at the gate outside the sandbox, so only in-round reads and in-round Check runs fail. A run-failing preflight alone would stop every slicer-go slice whose Check sets SLICER_PY_SRC to a directory, since the bundle holds only files.",
  "options": [
    {
      "label": "grant-cited",
      "summary": "ork finds each existing path outside the worktree that the slice text cites (a ../ or absolute path, or an env value in a Check line), grants it read-only (Claude --add-dir with no Edit or Write rule, hook read root, codex/grok equivalents), names it in the Workspace limit, and admits the slice's own env-prefixed Check lines; a cited path that does not exist fails the launch",
      "tradeoffs": "Covers S1487, S1488, S1489 and the five older slices in one L slice; Check lines run verbatim in-round; narrows adj 959 (originals readable when cited); widens the sandbox per slice, read-only"
    },
    {
      "label": "stage-cited",
      "summary": "at launch ork copies each cited file (and cited directory) outside the worktree into the run's refs dir, like the bundle of adj 1014, and the brief maps each cited path to its copy; a missing path fails the launch",
      "tradeoffs": "No new grant, keeps adj 959; size M; a Check line that sets SLICER_PY_SRC to the original still cannot run in-round (only at the gate); copies of a source tree per run"
    },
    {
      "label": "preflight-fail",
      "summary": "no new access; before round 1 ork fails the run, naming each cited path that is not in the refs dir and the ork projects set --ref-bundle fix",
      "tradeoffs": "Size S, no sandbox change; stops parity slices whose Check names a directory such as SLICER_PY_SRC until their spec changes; S1126, S1241 and S1112 stay open"
    }
  ],
  "recommendation": {
    "label": "grant-cited",
    "reasoning": "Eight feedback slices ask for in-round reads or the slice's own Check; copies cannot run a Check that names the original directory, and a read-only grant is the same kind the owner approved in adj 959."
  },
  "decision": "grant-cited",
  "rationale": "Jon chose grant-cited (the recommendation) for how a role reaches out-of-worktree reference paths a slice cites.",
  "refs": [
    "S1487",
    "S1488",
    "S1489",
    "S1126",
    "S1241",
    "S1112",
    "S1138",
    "S1140"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---
