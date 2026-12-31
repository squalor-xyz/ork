---
{
  "id": 1520,
  "title": "Spec draft of S1595 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1595-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: S1511 already covers most of S1595. Keep S1595 as a list form, or retire it?\nS1511 is open, with code in its worktree that is not landed. It does one edit per call and restores the file, which fixes the failed revert in S1595's evidence. Its Why says S1595 reports the same need. S1600 is a third open slice on this need. If S1595 is kept, it should depend on S1511; I wrote no tracking.\nOptions:\n1. list-form: keep S1595, narrowed to `ork mutate --list FILE` on top of S1511.\n2. retire: close S1595 as a duplicate of S1511, and drop these sections.\nRecommend: 1 - the title asks for a list, and one call saves a call for each of the 30 or more checks in a round.\nDecision key: roles.mutate-list\n\nQuestion: What does the mutation list file look like?\nRoutine: yes\nThe edit itself stays a line range with optional new text (adj 1472). In both options every entry runs, and a green one does not stop the list.\nOptions:\n1. json: a JSON array of objects with `at`, `new`, `run` and `pkg`.\n2. args: a text file with one line per entry, holding the same arguments as the single form.\nRecommend: 1 - new text with newlines or quotes needs no quoting rules of ork's own.\nDecision key: roles.mutate-list-format",
  "refs": [
    "S1595"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
