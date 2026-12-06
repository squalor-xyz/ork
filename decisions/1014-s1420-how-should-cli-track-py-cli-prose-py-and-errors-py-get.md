---
{
  "id": 1014,
  "title": "S1420: how should cli_track.py, cli_prose.py and errors.py get into a port run's python-ref copies?",
  "status": "decided",
  "key": "roles.reference-bundle",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~00:10 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "adj 1012 filed S1420 (slicer-go S56 reviewer could not check config mutates or whether RenderError is a StateError). ork has no staging code: runrec.RunRefsDir says ork never creates or writes the refs dir and the orchestrator stages copies by hand (adj 959, roles.reference-copies); round.go only lists what is there. So the fix is either orchestrator practice or a new ork capability that writes the refs dir, which changes adj 959's 'ork never writes it'. Spec-ahead writer 2026-12-06 did not choose.",
  "options": [
    {
      "label": "project-bundle",
      "summary": "ork projects set NAME --ref-bundle PATH... names reference files that ork copies read-only into every run's refs dir at launch, beside any the orchestrator stages",
      "tradeoffs": "Deterministic, no per-slice judgment; size M; ork starts writing the refs dir (narrows adj 959); copies a few files into every run"
    },
    {
      "label": "launch-flag",
      "summary": "ork run and ork wave start take --ref PATH (repeatable); ork copies those files into the run's refs dir",
      "tradeoffs": "Per-run choice; size M; the orchestrator still picks the files each time"
    },
    {
      "label": "orchestrator-practice",
      "summary": "No ork code; the orchestrator's staging step always adds the three files; S1420 is closed as not ork's",
      "tradeoffs": "No code; stays a manual step, against deterministic-by-code"
    }
  ],
  "recommendation": {
    "label": "project-bundle",
    "reasoning": "A fixed per-project list removes the judgment of which slice is dispatcher-wide and turns a recurring hand step into code."
  },
  "decision": "project-bundle",
  "rationale": "Jon chose 'Project bundle (Recommended)' for adj 1014.",
  "refs": [
    "S1420",
    "S1223"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
