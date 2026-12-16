---
{
  "id": 1240,
  "title": "Where does ork get the owner-granted reference paths?",
  "status": "decided",
  "key": "roles.reference-path-source",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Where does ork get the owner-granted reference paths?\nOptions:\n1. Project setting: a new per-project list of absolute paths, set with a repeatable `ork projects set --reference-path` flag, which adds registry, wire, CLI and docs work\n2. Defer to AGENTS.md: no new data; the Workspace limit also allows read-only paths that the project's AGENTS.md grants, without naming them\n3. Cited paths only: spec check, draft and carve briefs name the paths the slice cites (adj 1029), which would miss an uncited file such as vcs.py in S10\nRecommend: 1 - it is the only option that names a standing grant exactly and lets code check it\nDecision key: roles.reference-path-source",
  "decision": "Cited paths only: spec check, draft and carve briefs name the paths the slice cites (adj 1029), which would miss an uncited file such as vcs.py in S10",
  "rationale": "Answered in ork on 2026-12-16: Where does ork get the owner-granted reference paths? (S1110)",
  "refs": [
    "S1110"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
