---
{
  "id": 1021,
  "title": "Where does ork keep the drafted-not-reviewed list of spec-ahead drafts (S863, adj 857)?",
  "status": "decided",
  "key": "wave.spec-ahead-review-list",
  "tags": [
    "wave"
  ],
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:20 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "adj 857 (wave.spec-ahead-approval = batch-review) says ork applies drafts that pass the spec check and lists them in a drafted-not-reviewed queue the owner reviews in one sitting; adj 972 (wave.spec-ahead-trigger = command) records them there from ork wave spec-ahead. Neither says where the list lives. S863's spec is written for the recommendation; its review-list step is rewritten if this is decided another way.",
  "options": [
    {
      "label": "slicer-note",
      "summary": "one slicer note per applied slice ('spec-ahead (S863, adj 857): ... not reviewed'); listed with slicer find spec-ahead; no ork state file",
      "tradeoffs": "no new ork state or command; survives daemon restarts; visible in slicer show; no clear-when-reviewed step (notes stay)"
    },
    {
      "label": "state-file",
      "summary": "an ork state file per project (spec-ahead.json) plus ork wave spec-ahead P --list and --reviewed ID",
      "tradeoffs": "a real queue the owner can clear; adds a docs/state.md entry and two flags; S863 grows to L"
    },
    {
      "label": "output-only",
      "summary": "print the list only; the caller keeps it",
      "tradeoffs": "no cost; the list is lost unless the caller saves it, which adj 857 does not intend"
    }
  ],
  "recommendation": {
    "label": "slicer-note",
    "reasoning": "Uses slicer's own record instead of new ork state, keeps S863 at size M, and the owner already reads slicer notes."
  },
  "decision": "slicer-note",
  "rationale": "Jon chose 'slicer-note (Recommended)' for adj 1021 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S863",
    "adj 857",
    "adj 972"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
