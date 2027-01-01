---
{
  "id": 1558,
  "title": "Spec draft of S1772 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1772-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Where should the suggested fixture name appear?\nRoutine: yes\nS1372 already names a candidate fixture case in the UI brief, without a name. S1767 was retired as covered (adj 1555), which left any earlier flag to the implementer as new behavior.\nOptions:\n1. UI brief only: add the name to the existing candidate sentence, and the pass carries it into its `[later]` finding.\n2. Also the fix round: repeat the name in the implementer's fix brief when a run has one, which needs new wiring and does not help a run with no fix round.\n3. Retire as covered: change no code, because S1372 already names the candidate case.\nRecommend: 1 - it adds the missing name with a small change and reaches the role that reported the gap.\nDecision key: ui.cli-fixture-suggested-where\n\nQuestion: How should ork build the suggested fixture name?\nRoutine: yes\nOptions:\n1. File name: the changed file's name plus `-output`, such as `ai-output`, with a number when that name is taken.\n2. File and string: the file name plus words from the first added string, such as `ai-holds-a-different`, which says more but is longer and changes when the string changes.\nRecommend: 1 - it is short and predictable, and the implementer can still pick a better name.\nDecision key: ui.cli-fixture-suggested-name",
  "decision": "ui.cli-fixture-suggested-where: 1 - UI brief only\nui.cli-fixture-suggested-name: 1 - File name",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1772 needs an owner answer",
  "refs": [
    "S1772"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---
