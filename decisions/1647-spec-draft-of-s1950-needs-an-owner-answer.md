---
{
  "id": 1647,
  "title": "Spec draft of S1950 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1950-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should the SLICER_BENCH_ROOT measurement forms get past the hook's outside-path rule?\nThis widens what an allowlist entry can admit, so it is yours to decide. The draft follows option 1.\nOptions:\n1. pinned-entry: an allowlist entry that starts with NAME=/absolute/path words admits those exact words for commands it matches; you add the slicer-go entry yourself, and any count or pgo value works\n2. cited-path: no entry needed; a leading NAME=VALUE word passes when VALUE is a path the slice cites and the rest of the command is already allowed\n3. check-lines-only: no code change; each measurement command is written word for word as a Check line, which adj 1029 already admits, and this slice is closed\nRecommend: 1 - it matches the title's request for allow-list forms, and only a path you wrote into an entry gets through.\nDecision key: launch.pinned-env-path",
  "refs": [
    "S1950"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
