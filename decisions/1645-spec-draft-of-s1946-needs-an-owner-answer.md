---
{
  "id": 1645,
  "title": "Spec draft of S1946 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1946-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: Should a Claude reviewer and gate be allowed to run a slice's env-prefixed Check lines?\nThis widens their allowlist by exact entries only. The gap was found by reading the code; I did not run a live reviewer to reproduce it. The records that closed S1850 and S1891 as moot say the form already works for Claude roles. From the code, that holds for the implementer only. Codex reviewers get nothing from this slice.\nOptions:\n1. Reviewer and gate: both get the exact entries for claude and claude-local, as adj 1029 intended.\n2. Reviewer only: the gate keeps judging such lines from the reports.\n3. Close as moot: no code change, since the reported slicer-go parity harness is recorded as deleted.\nRecommend: 1 - the entries are exact lines over read-only cited paths, and ork's own check runner does not run them, so no role can verify them independently today.\nDecision key: launch.reviewer-check-env-lines",
  "refs": [
    "S1946"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
