---
{
  "id": 1623,
  "title": "Spec draft of S1911 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1911-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which slices get the Grok strip phrases in Files resolution?\nRoutine: yes\nThe draft assumes option 1. In every option the worktree must declare `apiChangedSentence`, so other projects never see the note. Option 1 misses a Go brief file that the slice creates, because it cannot be read yet.\nOptions:\n1. Brief-writing files: Files names a role prompt, or an existing non-test engine Go file that contains BriefSection.\n2. Spec text: the Failing tests or Implement section mentions `ork api`, whatever Files names.\n3. Any engine file: Files names any non-test Go file in internal/engine or any role prompt.\nRecommend: 1 - it follows the title's \"adds text to a brief section\" and also fires when the spec does not yet mention the command.\nDecision key: brief.grok-strip-trigger",
  "decision": "brief.grok-strip-trigger: 1 - Brief-writing files",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1911 needs an owner answer",
  "refs": [
    "S1911"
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
