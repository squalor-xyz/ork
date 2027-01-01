---
{
  "id": 1582,
  "title": "Spec draft of S1843 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1843-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: S1830 already added the settings render fixture; what should S1843 do?\nRoutine: yes\nS1830 covered adj 1147. Its fixture starts a daemon, and it skipped without writing a file under this role's long TMPDIR.\nOptions:\n1. Fix the fixture: make it need no daemon or socket, and add the refused increase.\n2. Close as duplicate: drop S1843 because S1830 delivered the fixture, and leave the skip as it is.\nRecommend: 1 - the title's goal is that settings slices get renders, and the current fixture can fail to give one.\nDecision key: scope.settings-render-fixture",
  "refs": [
    "S1843"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
