---
{
  "id": 1453,
  "title": "Spec draft of S2142 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2142-draft-2",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, ork orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: How many times may ork decide a slice's draft questions by itself?\nEach decided draft record starts one redraft (S1954), and a redraft can ask again under the next key (adj 1235). With no owner in the loop, this can repeat and spend model rounds.\nOptions:\n1. once: ork decides one draft record per slice, and later draft questions of that slice wait for you\n2. twice: ork decides up to two draft records per slice\n3. unlimited: ork decides every routine draft record, with no limit\nRecommend: 1 - it removes the first wait, and a slice that asks a second time likely needs your eye.\nDecision key: autopilot.routine-draft-cap",
  "decision": "autopilot.routine-draft-cap: 1 once: ork decides one draft record per slice, and later draft questions of that slice wait for the owner.",
  "rationale": "Routine; delegate took the recommendation, the most limited option.",
  "refs": [
    "S2142"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---
