---
{
  "id": 871,
  "title": "How does ork catch a slice step that needs a vendor CLI command the implementer cannot run (S850, S840, S671)?",
  "status": "decided",
  "key": "spec.vendor-command-step",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S850 with S840 folded in, speccing 2026-12-02; also the S671 leftover named in S670's 2026-12-02 note.",
  "options": [
    {
      "label": "spec-check-section",
      "summary": "The spec check and spec draft briefs get a deterministic 'Vendor CLI steps' section listing each Implement line that names a backticked claude, claude-local, codex, codex-local, grok or grok-local command; the role marks the slice not ready when a listed step must run that command, and says the orchestrator runs it outside the role and saves the output under testdata/ or in the slice (adj 851)"
    },
    {
      "label": "blocking-finding",
      "summary": "The same scan returns a spec check finding that makes the item not ready with no role run, like the Check-command warnings (adj 564)"
    },
    {
      "label": "allow-vendor-forms",
      "summary": "Allow read-only vendor forms such as claude-local --help in the implementer allowlist (adj 851 chose against widening the implementer)"
    }
  ],
  "recommendation": {
    "label": "spec-check-section",
    "reasoning": "Implement text often names a vendor command without running it (for example 'claude --help does not list tool names' in S382), so a blocking scan would stop good specs; a listed section lets the spec check judge each line, keeps the implementer allowlist as adj 851 left it, and catches S841 step 1 and S382 step 7 before the run."
  },
  "decision": "spec-check-section",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S850, 2026-12-02",
  "refs": [
    "S850",
    "S670"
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
