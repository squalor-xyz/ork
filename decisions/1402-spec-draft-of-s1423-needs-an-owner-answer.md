---
{
  "id": 1402,
  "title": "Spec draft of S1423 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1423-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-21",
  "context": "Question: How should an implementer round read a cited directory such as python-ref?\nOptions:\n1. Copy into temp: stageCitedCopies copies the files under a cited directory into the round's temp directory, the same as a cited file. This reverses what TestCitedDirIsNotCopied pins today. A large directory is copied again each round.\n2. Fixed path: ork names one fixed readable path for the directory in the brief, and grants it to non-Claude vendors. This is a new grant surface and needs a design.\n3. Both: copy small directories, and name a fixed path above a size limit.\nRecommend: 1 - it reuses the adj 1079 mechanism and needs no new grant.\nDecision key: roles.cited-dir-copy\n\nThe sections above follow option 1. If the owner picks 2 or 3, Files, Implement and Failing tests change.",
  "refs": [
    "S1423"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    }
  ]
}
---
