---
{
  "id": 1007,
  "title": "S1410: when a claude-local round is not ok and its only denials are ork's own approval-hook denials, how is it classified and does it fall back?",
  "status": "decided",
  "key": "roles.local-corrective-denials",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~22:15 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "claude.Classify (internal/agent/claude/classify.go) returns denied for any non-ok round with permission_denials, and the daemon maps denied to an error exit, which falls back to the next lineup row (internal/engine/round.go fallingBack). A PreToolUse hook deny does not end a Claude Code round: the model gets the reason and goes on, so the denials are not why the round failed. S1362 (ork-20261205-230632-e3267621) and S1390 (ork-20261205-230603-b55b0b3f) round 3 claude-local attempts ended 'permission denied for N tool call(s), first Read' (Read-cap denials) and fell back to codex and claude sonnet; the real cause is hidden. Owner preference: fix local runs rather than move them to cloud.",
  "options": [
    {
      "label": "reclassify",
      "summary": "When every reported denial is one of ork's approval-hook denials, classify the round by its result alone (connection, out of credits, else unclassified with the result's first line); an unclassified round stops the run as today (adj 23) instead of falling back",
      "tradeoffs": "Smallest change; shows the real cause; the run stops for the owner instead of moving to cloud"
    },
    {
      "label": "retry-local",
      "summary": "As reclassify, but an error or unclassified claude-local round with only hook denials first retries once on the same claude-local row (fresh session, adj 960), then falls back",
      "tradeoffs": "Keeps work local without the owner; can spend another up to 90 minutes (adj 315) on the same failure"
    },
    {
      "label": "reason-only",
      "summary": "Keep the error class and the fallback; only make the reason name the result's own cause and count the hook denials apart",
      "tradeoffs": "No behaviour change; still moves local work to cloud, against the owner's preference"
    }
  ],
  "recommendation": {
    "label": "reclassify",
    "reasoning": "The denials did not cause the failure; the class should say what did. A stop with the true cause lets the owner fix local runs, and a retry policy can follow once causes are known."
  },
  "decision": "reclassify",
  "rationale": "Takes the recommendation per Jon's wave-tick instruction ('take the recommendation on routine owner questions'); matches Jon's earlier words on local runs: 'Better to verify what it's doing and fix what is going wrong, than move it to cloud'.",
  "refs": [
    "S1410"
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
