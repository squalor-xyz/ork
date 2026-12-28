---
{
  "id": 1431,
  "title": "Spec draft of S1446 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1446-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "S1446 duplicates the done slice S1433. I recommend closing it rather than running a slice with nothing to implement. The sections above describe that no-change outcome. If you choose option 2, they need to be redrafted.\n\nQuestion: S1446 repeats the done slice S1433; close it or add per-test marking?\nOptions:\n1. Close as duplicate: S1433's advisory sentence is enough, so drop S1446 with no code change.\n2. Mark tests: add detection that flags the individual test lines that replace a seam, which goes beyond S1433's \"no new detection\" default and needs a new spec.\nRecommend: 1 - the sentence is on main and tested, and I found no later evidence in this slice that it was not enough.\nDecision key: engine.base-overlay-seam-mark",
  "decision": "1 Close as duplicate",
  "rationale": "Routine; delegate took the recommendation. S1433 landed the advisory sentence in internal/engine/baseoverlay.go, with no new detection by the owner default of 2026-12-11.",
  "refs": [
    "S1446"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
