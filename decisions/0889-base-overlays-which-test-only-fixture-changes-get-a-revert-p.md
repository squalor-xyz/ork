---
{
  "id": 889,
  "title": "Base overlays: which test-only fixture changes get a revert probe (adj 876)?",
  "status": "decided",
  "key": "baseoverlay.fixture-revert-scope",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 876: a fixture added in a test-only file (S832, render_test.go renderViews entry) had no overlay command. S900's draft follows option no-product-package; its reviewer suggested splitting this part into an S follow-up, which the owner may also choose (option split).",
  "options": [
    {
      "label": "no-product-package",
      "summary": "Revert the changed non-test top-level declarations of a changed test file whose package has no product entry in the diff."
    },
    {
      "label": "all-packages",
      "summary": "Same, also in packages with a product entry (more lines, overlaps per-test commands)."
    },
    {
      "label": "split",
      "summary": "Same as no-product-package, but as a follow-up S slice after S900 rather than in it."
    }
  ],
  "recommendation": {
    "label": "no-product-package",
    "reasoning": "Covers the S832 evidence and keeps the owner's one-slice choice."
  },
  "decision": "no-product-package",
  "rationale": "Jon in the wave session 2026-12-02, on the dashboard's Needs you list: 'Answer all those questions for me'; the recommended option is taken.",
  "refs": [
    "S900"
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
