---
{
  "id": 959,
  "title": "Where run reference copies (python-ref) live and how roles read them",
  "status": "decided",
  "key": "roles.reference-copies",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S1223 spec subagent found ork has no staging; later rounds and the reviewer cannot read the implementer-1 temp dir (S1153 evidence).",
  "options": [
    {
      "label": "run-dir",
      "summary": "One read-only refs dir per run (RoleTempRoot(run)/refs), named in every implementer and reviewer brief, added with --add-dir as a read-only grant"
    },
    {
      "label": "copy-per-round",
      "summary": "ork copies the run's refs into each role round's own temp dir; no new grant"
    },
    {
      "label": "brief-only",
      "summary": "Name only the implementer-1 path in the brief"
    }
  ],
  "recommendation": {
    "label": "copy-per-round",
    "reasoning": "No new sandbox read grant; reviewer and later rounds can read their own copy."
  },
  "decision": "run-dir",
  "rationale": "Jon chose 'Run-level refs dir (A)' in the question prompt, session 1783f04d, 2026-12-05. This approves the new read-only --add-dir grant for the refs dir.",
  "refs": [
    "S1223"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
