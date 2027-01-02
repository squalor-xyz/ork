---
{
  "id": 1642,
  "title": "Spec draft of S1940 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1940-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: With --with-rules, what happens to the target's own check rows and the rules that name them?\nContext: adj 537 and adj 545 say a copy keeps each target's spec check and UI pass rows and rules. Replacing them drops any row or rule the target tuned for itself, including its Local trial rows and Spec draft rule. The slice does not say whether the flag overrides those decisions.\nOptions:\n1. take-source: the target takes the source's check rows and all its rules; only rows listed in the target's spec_check_rows and ui_pass_rows settings are kept by id\n2. fill-missing: a target that has its own Spec check rule keeps its check rows and rules; only a target without one takes the source's, as the role matrix sync does\nRecommend: 1 - it matches the hand copy the slice describes, which stripped ids and applied the whole source matrix\nDecision key: matrix.copy-with-rules-keep",
  "refs": [
    "S1940"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
