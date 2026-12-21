---
{
  "id": 1375,
  "title": "Should a draft with the rewrap-phrase warning still be held?",
  "status": "decided",
  "key": "checks.rewrap-draft-blocks",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Should a draft with the rewrap-phrase warning still be held?\nOptions:\n1. [change] Advisory in the draft too: the rewrap warning does not block applying a draft and shows as a note. Needs changes to the engine draft problem type and to the daemon, CLI and TUI draft views, outside this slice's Files list.\n2. [keep] As built: the draft check reports it as a problem, so the draft cannot be applied (internal/daemon/specdraft.go:380) and spec-ahead skips it (internal/daemon/specahead.go:441), as Implement step 3 specifies.\nRecommend: 1 - adj 1370 made the warning non-blocking, and refusing a draft for the same heuristic goes against that decision.\nDecision key: checks.rewrap-draft-blocks",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-21: Should a draft with the rewrap-phrase warning still be held?",
  "refs": [
    "S1312"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
