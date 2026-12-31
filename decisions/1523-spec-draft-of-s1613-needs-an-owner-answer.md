---
{
  "id": 1523,
  "title": "Spec draft of S1613 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1613-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: Which backticked non-commands in a Check section should block a run?\nThe S1610 spans sit in the `Acceptance criteria:` block, which ork's lint skips. adj 448 keeps those lines from running, and its reasoning says \"criteria keep code formatting\". Option 1 ends that for names that are not commands. I did not read slicer's source, so its exact warning rule is unverified.\nOptions:\n1. Every span: any non-runnable span in Check blocks, including acceptance criteria, prose and expected output; HUMAN CHECK and AFTER LAND lines stay exempt.\n2. Outside criteria: prose and expected-output spans block, but the acceptance block keeps its formatting, so the S1610 case still passes.\n3. Slicer's warnings: the spec check and run start hold on slicer check's \"is not a command\" warnings for the item; this depends on its message text and cannot check an unsaved draft.\nRecommend: 1 - it covers the S1610 case with ork's own runnable test in all three gates and matches the spec-draft prompt rule.\nDecision key: checks.prose-backticks",
  "refs": [
    "S1613"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
