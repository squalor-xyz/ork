---
{
  "id": 901,
  "title": "Should a spec check ignore adj store writes and tracking-only commits on main while it runs?",
  "status": "decided",
  "key": "specs.readonly-adj-and-head-change",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "adj 476 leaves only the project's .slicer/ out of the spec check's read-only fingerprint (internal/engine/speccheck.go specStatusAt), and S341 kept the whole-repository HEAD check (docs/design.md:396-397). On 2026-12-02 checks of S846, S852, S867, S869, S887 and S839 failed on decisions/0873 and on main moving during the check. Narrows adj 28 further.",
  "options": [
    {
      "label": "both",
      "summary": "Leave the adj store folder out of the fingerprint and accept a HEAD move whose commits touch only .slicer/ and the adj store, unless a checked item's spec changed",
      "tradeoffs": "Ends both failure kinds; one git diff per round; a tracking commit that changed a checked spec still retries"
    },
    {
      "label": "adj-only",
      "summary": "Leave the adj store folder out of the fingerprint; any HEAD move still retries once, then fails",
      "tradeoffs": "Smallest change; tracking commits on main still fail long checks"
    },
    {
      "label": "keep",
      "summary": "Keep today's rules (adj 476 only)",
      "tradeoffs": "No change; checks keep failing whenever the owner records a decision or commits tracking during a check"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "Both failures come from the owner's own tracking writes, not the role; the spec fingerprint re-read keeps the HEAD guard's purpose (no check against stale specs)."
  },
  "decision": "both",
  "rationale": "Standing delegation (Jon, session 1783f04d, 2026-12-03: 'ask me any questions that warrant it, given my delegation guideline'; routine calls take the recommendation): took the recommendation",
  "refs": [
    "S933"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
