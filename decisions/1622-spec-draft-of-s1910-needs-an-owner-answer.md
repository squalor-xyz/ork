---
{
  "id": 1622,
  "title": "Spec draft of S1910 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1910-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which changes count as a changed condition?\nRoutine: yes\nOptions:\n1. Branch conditions: `if` and `for` conditions, `switch` tags and `case` lists\n2. Also boolean expressions: option 1 plus comparisons and `&&` or `||` in returns and assignments\n3. Any body change: list the citing paragraphs of every function whose body changed\nRecommend: 1 - it matches the slice title, covers the S1894 style of `if` change and keeps the list short\nDecision key: review.changed-condition-scope\n\nQuestion: Which briefs get the list of citing paragraphs?\nRoutine: yes\nOptions:\n1. Reviewer and gate: the same pair that gets the other advisory branch checks\n2. Reviewer only: the gate gets no section\nRecommend: 1 - it follows the stale doc references section, and the gate also judges doc accuracy\nDecision key: review.changed-condition-docs-roles",
  "decision": "review.changed-condition-scope: 1 - Branch conditions\nreview.changed-condition-docs-roles: 1 - Reviewer and gate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1910 needs an owner answer",
  "refs": [
    "S1910"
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
