---
{
  "id": 1664,
  "title": "Spec draft of S1972 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1972-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork know which template text a slice removes or rewrites?\nRoutine: yes\nThis is a trade-off. With option 1, most lines repeat what \"Tests outside Files on changed constants and strings\" already lists from the same phrases. This list only adds which template holds the phrase. A spec that omits its removed-phrases line gets nothing from either list.\nOptions:\n1. Removed-phrases line: match only the phrases quoted on that line that occur in a listed template.\n2. Implement wording: keep the backticked spans, but only from Implement lines that say remove, replace, rename or rewrite.\n3. Retire the list: delete this section and rely on the outside-tests section.\nRecommend: 1 - it is the spec's declared record of removed and rewritten text, so it needs no guessing from prose.\nDecision key: brief.template-tests-source\n\nQuestion: Which strings count as common words that the template list skips?\nRoutine: yes\nOptions:\n1. Bare word or long flag: skip a string that is only letters, or `--` and only letters, such as project, command and --json.\n2. Fixed stop list: skip only project, command and --json, and add words as they are reported.\n3. Frequency: skip a string that occurs in more than a set number of test files.\nRecommend: 1 - it covers every reported word with no list to maintain and no threshold to tune.\nDecision key: brief.template-tests-common-words",
  "decision": "brief.template-tests-source: 1 - Removed-phrases line\nbrief.template-tests-common-words: 1 - Bare word or long flag",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1972 needs an owner answer",
  "refs": [
    "S1972"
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
