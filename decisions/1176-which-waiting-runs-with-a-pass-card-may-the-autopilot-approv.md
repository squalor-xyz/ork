---
{
  "id": 1176,
  "title": "Which waiting runs with a PASS card may the autopilot approve?",
  "status": "decided",
  "key": "autopilot.land-scope",
  "decided_by": "Jon Robbins",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Question: Which waiting runs with a PASS card may the autopilot approve?\nOptions:\n1. qualifying: approve only runs that now pass the engine's auto-land conditions (`auto_land` on, not stop-after-commit, checks read and green, no unanswered owner finding, no unapplied change answer), marking open human checks later as the gate does; all others keep waiting for the owner\n2. all-pass: approve every PASS card except stop-after-commit, as written; this overrides `auto_land` off and lands over unanswered owner findings, unapplied change answers and red checks, and a run with open human checks is refused on every pass\nRecommend: 1 - the gate already auto-approves qualifying runs (`internal/engine/states.go`, `gatePassed`), so most runs left waiting were held on purpose, and `Engine.Approve` refuses only open human checks\nDecision key: autopilot.land-scope",
  "options": [
    {
      "label": "qualifying",
      "summary": "approve only runs that now pass the engine's auto-land conditions (`auto_land` on, not stop-after-commit, checks read and green, no unanswered owner finding, no unapplied change answer), marking open human checks later as the gate does; all others keep waiting for the owner"
    },
    {
      "label": "all-pass",
      "summary": "approve every PASS card except stop-after-commit, as written; this overrides `auto_land` off and lands over unanswered owner findings, unapplied change answers and red checks, and a run with open human checks is refused on every pass"
    }
  ],
  "recommendation": {
    "label": "qualifying",
    "reasoning": "the gate already auto-approves qualifying runs (`internal/engine/states.go`, `gatePassed`), so most runs left waiting were held on purpose, and `Engine.Approve` refuses only open human checks"
  },
  "decision": "qualifying",
  "rationale": "Jon's standing delegation (2026-11-29): take the recommendation on gate semantics; recorded by Claude in session 2026-12-14",
  "refs": [
    "S1897"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---
