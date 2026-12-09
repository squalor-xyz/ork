---
{
  "id": 1059,
  "title": "Which row does a gate-FAIL escalation move to (S1530)?",
  "status": "decided",
  "key": "engine.gate-fail-escalation-ladder",
  "tags": [
    "engine"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-07",
  "decided_at": "2026-12-08",
  "context": "Rule u8 text (ork roles matrix ork, 2026-12-07) gives the piece ladder as codex-local -> haiku high -> terra medium -> sonnet high, but the row notes say r27 (terra medium) and r41 (codex-local) go to haiku high, and r8 (haiku high) goes to sonnet high. The sliver and split-part rows are in matrix order r27 terra, r41 codex-local, r8 haiku, r42 sonnet (and r29, r43, r4, r44), which is the lineup order ork walks for vendor-out fallback in currentEntry (internal/engine/engine.go). Whole slices: u8 says next cloud row, then sonnet high, then opus medium at effort 3, which matches the whole-slice row order.",
  "options": [
    {
      "label": "next-up",
      "summary": "A gate-FAIL escalation moves to the next lineup row, skipping local rows (never down). Pieces: terra -> haiku -> sonnet; codex-local -> haiku -> sonnet. Whole slices: next cloud row -> sonnet high -> opus medium. One order, the lineup, for both fallback kinds.",
      "tradeoffs": "No second list to keep in step with the matrix; haiku never escalates to terra."
    },
    {
      "label": "u8-ladder",
      "summary": "Pieces follow the u8 text in code: codex-local -> haiku high -> terra medium -> sonnet high, apart from the lineup order; whole slices as next-up.",
      "tradeoffs": "Follows the u8 sentence; ork keeps a ladder separate from the lineup, and the row notes need rewording."
    }
  ],
  "recommendation": {
    "label": "next-up",
    "reasoning": "The row notes and the lineup order agree, and the lineup is already what ork walks; the u8 sentence reads as the local-first order, whose next cloud step after haiku is ambiguous."
  },
  "decision": "next-up",
  "rationale": "Jon, interactive question in session 2026-12-08, chose the recommendation: next-up, never local.",
  "refs": [
    "S1530"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
