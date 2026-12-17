---
{
  "id": 1270,
  "title": "Spec draft of S1899 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1899-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "The draft fixes one rule that the slice text does not state: a question with a decision key is never auto-answered. It is treated as a design question.\n\nQuestion: How does ork tell that a keep question is routine, not design, allowlist, cross-repo or a reversal?\nOptions:\n1. opt-in-mark: the role marks a question block as routine, and only marked questions with a keep recommendation and no decision key are answered\n2. opt-out-mark: every keep recommendation with no decision key is answered unless the role marks the block as needing the owner\n3. keep-only: every keep recommendation with no decision key is answered, with no new mark, so ork cannot check the three excluded cases\nRecommend: 1 - it fails closed, since a missing or forgotten mark leaves the question with the owner\nDecision key: questions.routine-mark\n\nQuestion: Which questions may ork answer by itself?\nOptions:\n1. run-questions: non-blocking owner findings, blocker findings and role questions that pause a run\n2. findings-only: only non-blocking owner findings; anything that pauses a run still waits for the owner\n3. all: run questions plus spec-check and spec-draft questions, whose options carry no tags today\nRecommend: 1 - it removes the stops the slice describes and leaves spec design with the owner\nDecision key: questions.auto-answer-scope\n\nQuestion: Where does the owner see the answers ork applied?\nOptions:\n1. show: ork show lists every applied answer, including those to pausing questions, marked as ork's\n2. show-and-summary: the same, plus a count of applied answers in the S1985 morning summary\n3. findings-only: ork show marks applied findings; applied pausing questions stay only in the run record\nRecommend: 1 - the record is visible on demand and adds no notification\nDecision key: questions.auto-answer-record",
  "decision": "questions.routine-mark = 1, opt-in-mark: the role marks a question block as routine, and only marked questions with a keep recommendation and no decision key are answered. questions.auto-answer-scope = 1, run-questions: non-blocking owner findings, blocker findings and role questions that pause a run. questions.auto-answer-record = 1, show: ork show lists every applied answer, marked as ork's. The per-project setting stays off by default.",
  "rationale": "Owner answer (Jon Robbins, ork session 2026-12-16, chat): \"Yes\", to the S1899 proposal as put to the owner with these three recommendations.",
  "refs": [
    "S1899"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
