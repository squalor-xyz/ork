---
{
  "id": 1210,
  "title": "Spec draft of S1818 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1818-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: Where do a slice's Check rows run besides the gate?\nOptions:\n1. Round check runs the rows: the checks state runs the slice's Check rows after the round command and full check, and the gate reuses the green batch.\n2. Gate only, tell the project: keep ork as it is and have the project's `--round-check` command carry `dotnet test` and `adj lint`.\n3. Rows replace the round command: the checks state runs only the Check rows when the slice has any, and the round command otherwise.\nRecommend: 1 - a red Check row is caught one round earlier, and the existing check cache keeps the gate from running a row twice.\nDecision key: checks.slice-rows-in-round-check\n\nNote: the spec text above follows option 1 only as a working draft. It must be reworded if the owner picks another option.",
  "rationale": "Superseded: the draft's question was settled by adj 1217, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1818"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "withdraw"
    }
  ]
}
---
