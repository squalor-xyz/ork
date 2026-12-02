---
{
  "id": 867,
  "title": "How does a role count the tests of a large go test run (S851)?",
  "status": "decided",
  "key": "roles.test-count-helper",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S851, from S813's implementer: go test -count=1 -json ./... wrote about 10 MB and the sandbox forbids pipes, so the Tests line was totalled from letter-bucket searches. Speccing the v1.2 queue, 2026-12-02.",
  "options": [
    {
      "label": "api-tests",
      "summary": "Add ork api tests [-run RE] [PKG...]: it runs go test -json in the current directory and prints one Tests: N passed, M failed line plus the failed and skipped names, at most 150 lines; Bash(ork api *) already allows it"
    },
    {
      "label": "brief-only",
      "summary": "Brief text only: count focused runs, and for a whole-suite run write Tests: relied on ork round results"
    },
    {
      "label": "ork-fills",
      "summary": "ork computes the counts from its own round check and puts them in the next brief"
    }
  ],
  "recommendation": {
    "label": "api-tests",
    "reasoning": "Counting pass events is deterministic, so ork does it in code (owner rule) instead of a role totalling a 10 MB log by eye; Bash(ork api *) is already on every role's allowlist (internal/engine/perm.go:62, :198), so no permission changes. The round check runs go test without -json, so ork-fills would change the project check command."
  },
  "decision": "api-tests",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S851, 2026-12-02",
  "refs": [
    "S851"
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
