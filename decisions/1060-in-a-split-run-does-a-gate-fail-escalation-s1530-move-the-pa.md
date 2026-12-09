---
{
  "id": 1060,
  "title": "In a split run, does a gate-FAIL escalation (S1530) move the part rows too, or only the lead?",
  "status": "decided",
  "key": "engine.gate-fail-escalation-parts",
  "tags": [
    "engine"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "adj 1040 (rule u8) says a sliver, split part or whole slice that fails its gate twice moves up. adj 1058 (per-row) and adj 1059 (next-up, skipping local rows) decide the count and the order. In ork a split part has no gate of its own: a split run (internal/engine/split.go) runs the lead, then the parts, then one review and one gate on the combined diff, and a fix round goes to the lead (RoleImplementer); a part runs again only when the lead hands it back (adj 385, parseHandBack). Parts walk Lineup[part] (matrix rows r29, r43, r4, r44). S1530 as specced on 2026-12-08 escalates the implementer chain (whole slice, sliver run, split lead) and leaves the part chain alone; this question decides whether a follow-up moves the part chain too.",
  "options": [
    {
      "label": "lead-only",
      "summary": "A gate FAIL counts against the lead's implementer row only; part rows move only on vendor-out or infra exits, as today",
      "tradeoffs": "No follow-up; matches how ork attributes a split run's fix round; a weak part row that keeps getting its work handed back is never escalated"
    },
    {
      "label": "parts-too",
      "summary": "After two gate FAILs on one lead row, the part chain also moves up one cloud row, for every part handed back afterwards; needs a follow-up slice",
      "tradeoffs": "Closer to u8's wording for split parts; a part row may be escalated for a FAIL caused by the lead or another part"
    }
  ],
  "recommendation": {
    "label": "lead-only",
    "reasoning": "The gate judges the combined diff and its fix round goes to the lead, so the lead's row is the one that failed; parts rerun only when the lead hands them back, so there is no per-part FAIL to count."
  },
  "decision": "lead-only",
  "rationale": "Jon chose the recommendation, lead only, in session 2026-12-08.",
  "refs": [
    "S1530"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
