---
{
  "id": 856,
  "title": "Retire S828 (Grok plan-mode foreground commands) now that Grok ends 2026-12-09, or spec it?",
  "status": "decided",
  "key": "vendors.grok-plan-mode-foreground",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Speccing the v1.2 queue 2026-12-02. S828 survived a duplicate merge on 2026-12-02 (S824) and S796 was folded into it. Fixing it means adding allow rules to read-only Grok roles in plan mode, which adj 486 rejected.",
  "options": [
    {
      "label": "retire",
      "summary": "Retire S828 (and its folded S796, S824): Grok accounts end 2026-12-09 (S374), adj 486 already said read-only Grok roles get no --allow rules in plan mode, and Jon retired the other Grok plan-mode items on 2026-12-01"
    },
    {
      "label": "brief-only",
      "summary": "Spec S828 as brief text only: name adj check, slicer show, relay-roles recommend and go test -overlay as unverified under Grok plan mode and tell the role to report them as not run"
    },
    {
      "label": "probe-and-allow",
      "summary": "Probe Grok plan mode for these commands and allow the ones that run without a prompt (bends adj 486)"
    }
  ],
  "recommendation": {
    "label": "retire",
    "reasoning": "S828 asks to allow commands that adj 486 decided not to allow, and the vendor is gone in a week; a probe would spend the last Grok days on a retiring path. S797 (one brief sentence) is specced separately."
  },
  "decision": "retire",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions ... Don't prompt me except for anything major'); routine retire with high confidence, relay session 2026-12-02; adj 486 already refused plan-mode allow rules and cloud Grok ends 2026-12-09.",
  "refs": [
    "S828",
    "S796"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
