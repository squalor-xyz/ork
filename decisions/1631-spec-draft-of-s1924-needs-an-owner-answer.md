---
{
  "id": 1631,
  "title": "Spec draft of S1924 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1924-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: What should the refusal say when a report has none of its required lines?\nRoutine: yes\nOptions:\n1. One no-report problem: replace the missing-line list with one problem that says no report was found and quotes the first line of the text ork read.\n2. List plus first line: keep the missing-line list and add the first line of the text ork read to every missing-line refusal.\n3. Leave as is: change no code and retire the slice, since each listed line really was missing.\nRecommend: 1 - it names the likely real problem and leaves the refusal of a partly shaped report unchanged.\nDecision key: role.report-refusal\n\nOne command was blocked: `ork show ork-20261213-191432-37326ac3`, which I ran to read the refused S1635 report. The denial said: \"Permission for this tool use was denied. It requires approval, and this session has no approval surface — nobody can answer a permission prompt here — so it was denied automatically. The action was NOT performed; do not claim it succeeded, and do not retry it: this action, and anything else that requires approval, will be denied the same way for the rest of this session. Tell the user what was blocked and why you needed it, then continue with the parts of the task that do not require approval. What required approval: This command requires approval\". I did not retry it.",
  "decision": "role.report-refusal: 1 - One no-report problem",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1924 needs an owner answer",
  "refs": [
    "S1924"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
