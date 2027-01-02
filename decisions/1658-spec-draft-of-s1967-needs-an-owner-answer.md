---
{
  "id": 1658,
  "title": "Spec draft of S1967 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1967-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How strongly should ork flag `go test` and `go vet` Check lines when there is no go.mod?\nRoutine: yes\nA held item in a new Go project stays held until go.mod has landed, unless its own Files lists go.mod.\nOptions:\n1. spec-finding: the spec check holds the item with a finding, as it does for a bare `ork` Check line; run start is unchanged\n2. plan-warning: an advisory warning in the run plan only, which holds nothing\n3. block-start: the spec check holds the item and run start is also refused\nRecommend: 1 - it flags the problem before a wave, which is what the slice asks, without adding a new refusal at run start.\nDecision key: launch.check-line-no-gomod",
  "refs": [
    "S1967"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
