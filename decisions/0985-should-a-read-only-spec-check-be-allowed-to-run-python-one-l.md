---
{
  "id": 985,
  "title": "Should a read-only spec check be allowed to run Python one-liners such as recomputing a sha256 a spec cites?",
  "status": "decided",
  "key": "launch.spec-check-python",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S1009: a spec check of slicer s493 ran python3 -c 'import hashlib;...' to recompute a cited key and was denied (internal/engine/perm.go, LocalReadOnlyAllowlist has no python3 -c entry). python3 -c runs arbitrary code, so no allowlist pattern can keep it read-only. The cited key was already pinned by the slice's own test (test_EntryKey_DocExample_MatchesOrk), which the implementer and reviewer run.",
  "options": [
    {
      "label": "decline",
      "summary": "Retire S1009; computed values a spec cites are checked by the slice's tests or Check lines, not by the spec check",
      "tradeoffs": "No permission change; the spec check reports such a value as unverified"
    },
    {
      "label": "ork-api-hash",
      "summary": "Add a read-only 'ork api sha256 TEXT' (or similar fixed helpers) under the existing Bash(ork api *) entry",
      "tradeoffs": "Read-only by construction, but each computed value needs its own helper; little reuse beyond this case"
    },
    {
      "label": "allow-python-c",
      "summary": "Add Bash(python3 -c *) to the spec-check allowlist",
      "tradeoffs": "Covers any one-liner; the spec check can then write files or run anything, so it is no longer read-only"
    }
  ],
  "recommendation": {
    "label": "decline",
    "reasoning": "The value was already pinned by a test the run executes, and python3 -c cannot be limited to reads."
  },
  "decision": "decline",
  "rationale": "Owner chose 'Take all five (Recommended)' for adj 982-986 on 2026-12-05 11:02 ET.",
  "refs": [
    "S1009"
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
