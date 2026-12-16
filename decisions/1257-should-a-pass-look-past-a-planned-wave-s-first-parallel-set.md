---
{
  "id": 1257,
  "title": "Should a pass look past a planned wave's first parallel set when that set has nothing startable?",
  "status": "decided",
  "key": "autopilot.refill-same-wave-sets",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Context: S1 and S2 share planned wave v1.4 wave 1 and sit in two plan-parallel sets. S1 has no spec. With free slots, the pass starts nothing and reports S1 (no spec) and S2 (later parallel set), because the group's candidates are its first parallel set only (`narrowWave`, internal/daemon/wavenext.go:134-157; Implement step 4). The reviewer reproduced this with a probe; I traced the code and did not re-run the probe. While S1 stays unready in the first set, later passes repeat the same result.\n\nQuestion: Should a pass look past a planned wave's first parallel set when that set has nothing startable?\nOptions:\n1. [change] Walk later sets: a group's next parallel set becomes a candidate set once the first set has nothing startable; one set per pass still holds.\n2. [keep] Keep the first set only: a later set of the same planned wave waits until the first set's slices start or leave the plan.\nRecommend: 1 - the owner asked for available work to keep queuing while nothing blocks, and an unready first-set slice currently holds back the whole planned wave.\nDecision key: autopilot.refill-same-wave-sets",
  "decision": "Option 1, all sets (adj 1256, launch.autopilot-refill-later-sets): when a planned wave's first parallel set starts nothing, its later-set slices are candidates too, still one parallel set per pass. This replaces the first-set-only wording in Implement step 4. Update the code, tests and docs to match.",
  "rationale": "Answered in ork on 2026-12-16: Should a pass look past a planned wave's first parallel set when that set has nothing startable?",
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
