---
{
  "id": 1451,
  "title": "Spec draft of S2142 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2142-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, ork orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: Which run questions may auto_answer_routine answer?\nThe existing auto_answer setting (adj 1270) never takes a [change] recommendation or a question with a decision key. Many wording and test-shape recommendations are [change].\nOptions:\n1. both-checks-only: any recommendation, with or without a decision key, when the role tag and the key rules both say routine\n2. keyed-keep: keyed questions too, but only a [keep] recommendation\n3. adj-1270-limits: only a [keep] recommendation with no decision key, now filed in adj\nRecommend: 1 - it matches the delegation you gave, and the two checks of adj 1410 are the guard; a [change] answer costs one fix round.\nDecision key: autopilot.routine-limits\n\nQuestion: What happens to a spec draft with both routine and major questions?\nork files one adj record for all the questions of a draft.\nOptions:\n1. wait-all: ork decides nothing, and you answer the whole record\n2. split: ork files and decides the routine questions in one record and files the major ones in another\nRecommend: 1 - it keeps one record per draft, and the draft cannot be redrafted until the major answer arrives anyway.\nDecision key: autopilot.routine-draft-mix",
  "decision": "autopilot.routine-limits: 1 both-checks-only: any recommendation, with or without a decision key, when the role tag and the key rules both say routine. autopilot.routine-draft-mix: 1 wait-all: ork decides nothing on a draft that also holds a major question.",
  "rationale": "routine-limits: Jon, 2026-12-29: 'Any routine one (Recommended)'. routine-draft-mix: not put to Jon; routine, recommendation taken under the standing delegation.",
  "refs": [
    "S2142"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---
