---
{
  "id": 1546,
  "title": "Spec draft of S1721 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1721-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Should the report check accept a note after the counts on a Tests line?\nRoutine: yes\nThe prompts and the brief checklist already say nothing may follow the counts, and the S1718 report still did it. The slice does not quote the trailing text, so option 1 helps only if that text was in parentheses.\nOptions:\n1. parenthesized-note: accept one note in parentheses after the counts; other trailing text is still refused.\n2. any-note: accept any text after the counts when a space, comma or semicolon sets it off.\n3. stay-strict: leave the check as it is and rely on the existing prompt text.\nRecommend: 1 - it covers the usual \"(race)\" or \"(sandbox)\" note without reading text such as \", 2 errors\" as harmless.\nDecision key: gate.tests-line-note\n\nQuestion: How should ork handle an Outcome line written as a heading?\nRoutine: yes\nThe title names only the Tests line, but the same refused report also wrote \"## Outcome:\".\nOptions:\n1. say-in-prompt: keep the check and tell both implementer prompts that the Outcome line is never a heading.\n2. accept-heading: also accept \"## Outcome: text\" on one line as the Outcome line.\n3. leave-out: change nothing for Outcome in this slice.\nRecommend: 1 - the line becomes the closing note, so one exact form is worth keeping and a sentence is cheap.\nDecision key: report.outcome-heading",
  "decision": "gate.tests-line-note: 1 - parenthesized-note\nreport.outcome-heading: 1 - say-in-prompt",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1721 needs an owner answer",
  "refs": [
    "S1721"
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
