---
{
  "id": 1383,
  "title": "Spec draft of S1391 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1391-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: S1391 duplicates S1390 (adj 1002 brief-line): retire it, or extend the option to ork api spec?\nOptions:\n1. Retire: close S1391 as done by S1390, since the spec draft and spec check briefs already show \"decided: OPTION\" and adj 1002 chose to leave `ork api spec` alone.\n2. Api text only: `ork api spec` text prints the same \"decided: LABEL\" line (`specTextCited` calls `lines(true)`), and the JSON shape stays as it is. This needs a CLI golden update and a UI pass.\n3. Api text and JSON: as option 2, and `SpecKey` in the JSON gains a decision field. This changes the S805 JSON shape, and a UI pass is needed.\nRecommend: 1 - adj 1002 already decided `brief-line` for this feedback, and the spec roles read the brief, so the S1354 gap is closed.\nDecision key: roles.spec-api-cited-option",
  "decision": "1 retire",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1391"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---
