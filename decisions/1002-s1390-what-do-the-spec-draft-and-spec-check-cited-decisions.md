---
{
  "id": 1002,
  "title": "S1390: what do the spec draft and spec check Cited decisions lines show of a decided record's chosen option?",
  "status": "decided",
  "key": "roles.spec-cited-option",
  "asked_by": "Claude (spec-ahead subagent)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~17:45 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "adj 1000 and adj 1001 (tool feedback, decided file) ask that each decided key's chosen option show in the brief's Cited decisions lines. S805 (adj 822 roles.spec-view-brief, keys only) chose status-only lines and its tests assert the decision text does not appear (internal/engine/specdraft_test.go TestSpecDraftBriefCarriesCitedKeyLines; internal/engine/speccheck_test.go TestSpecCheckBriefCarriesCitedKeyLines; docs/design.md: 'That section does not include the decision or the rationale'). The lines come from specResolved.lines in internal/engine/citeddecisions.go, shared by the briefs and ork api spec. Evidence: the S1354 and S1371 spec checks had to run adj check by hand to learn the option.",
  "options": [
    {
      "label": "brief-line",
      "summary": "in the spec draft and spec check briefs only, a decided record's line gains its decision's first line, cut at 200 runes with ..., as '- adj N (key K, decided: DECISION): TITLE'; ork api spec text and JSON unchanged; no rationale",
      "tradeoffs": "fixes the seen gap with the fewest tokens; ork api spec shows less than the brief"
    },
    {
      "label": "brief-and-api",
      "summary": "as brief-line, and ork api spec text prints the same line and its JSON keys gain a decision field",
      "tradeoffs": "one view everywhere; changes a CLI view and the S805 JSON shape, so it needs a UI pass"
    },
    {
      "label": "full-decision",
      "summary": "the spec briefs print the whole Decision (and Rationale) lines as the worktree Cited decisions section does",
      "tradeoffs": "most context; long decisions such as adj 822 add many tokens to every spec role"
    },
    {
      "label": "keep",
      "summary": "status only, as S805 and adj 822 have it; retire S1390",
      "tradeoffs": "no change; spec roles keep running adj check by hand"
    }
  ],
  "recommendation": {
    "label": "brief-line",
    "reasoning": "The option label is what the spec roles needed; one line per record keeps the brief small, and leaving ork api spec alone avoids a CLI view change."
  },
  "decision": "brief-line",
  "rationale": "Routine follow-up to adj 1001 (file); Jon's wave-tick instruction: 'take the recommendation on routine owner questions'.",
  "refs": [
    "S1390",
    "adj-822",
    "adj-1000",
    "adj-1001"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---
