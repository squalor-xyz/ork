---
{
  "id": 1011,
  "title": "Should the Cited decisions key scan treat js and css as file extensions, beyond adj 861's list (S1297)?",
  "status": "decided",
  "key": "spec.cited-key-js-css",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~23:25 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S1297 and S1298 (tool feedback from the S1280 spec check): the brief listed 'dashboard.js: not found' under Cited decisions; the slice used internal/relayreport/dashboard.js only as a file path. adjKeyCandidate (internal/engine/citekeys.go) skips a dotted name whose last part is in keyFileExtensions, the list adj 861 (spec.cited-key-shape) decided: go, md, txt, sh, py, html, yml, yaml, toml, mod, sum, jsonl. js and css are not in it. adj 898 (spec.cited-key-bare-names) decided keep: do not drop other not-found bare names. Adding extensions widens adj 861's list, so it is the owner's call. Spec-ahead writer 2026-12-05 did not choose.",
  "options": [
    {
      "label": "add-js-css",
      "summary": "Add js and css to keyFileExtensions, as adj 861 does for go, md and html",
      "tradeoffs": "Two map entries and a test row, size S; a future adj key ending in .js or .css would be skipped (none exists)"
    },
    {
      "label": "keep",
      "summary": "Keep the adj 861 list; dashboard.js stays listed as not found",
      "tradeoffs": "No change; the spec check keeps reporting the false not-found line for dashboard slices"
    }
  ],
  "recommendation": {
    "label": "add-js-css",
    "reasoning": "Same rule adj 861 already applies to html; the repo now holds a .js file (internal/relayreport/dashboard.js) that dashboard slices cite; deterministic and tiny."
  },
  "decision": "add-js-css",
  "rationale": "Routine small spec-check question; Jon's wave-tick instruction: 'take the recommendation on routine owner questions'.",
  "refs": [
    "S1297",
    "S1298",
    "adj 861",
    "adj 898"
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
