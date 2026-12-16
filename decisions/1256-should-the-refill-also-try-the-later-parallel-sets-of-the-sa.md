---
{
  "id": 1256,
  "title": "Should the refill also try the later parallel sets of the same planned wave when the first set starts nothing? Today one slice that is not ready in the first set leaves the rest of its planned wave idle, with every slot free.",
  "status": "decided",
  "key": "launch.autopilot-refill-later-sets",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: Should the refill also try the later parallel sets of the same planned wave when the first set starts nothing? Today one slice that is not ready in the first set leaves the rest of its planned wave idle, with every slot free.\nOptions:\n1. all sets: later-set slices of a group become candidates too, still one parallel set per pass\n2. first set only: a group offers its first parallel set and its cap-deferred rows, as step 4 says\nRecommend: 1 - the owner asked to keep queuing available work unless something blocks it, and the one-set lock already keeps conflicting slices apart",
  "decision": "all sets: later-set slices of a group become candidates too, still one parallel set per pass",
  "rationale": "Answered in ork on 2026-12-16: Should the refill also try the later parallel sets of the same planned wave when the first set starts nothing? Today one slice that is not ready in the first set leaves the rest of its planned wave idle, with every slot free.",
  "refs": [
    "S1984"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
