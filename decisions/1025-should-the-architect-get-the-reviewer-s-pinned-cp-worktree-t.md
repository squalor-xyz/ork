---
{
  "id": 1025,
  "title": "Should the architect get the reviewer's pinned cp WORKTREE/* TMPDIR copy grant, or should its brief tell it to make temp copies with Read and Write?",
  "status": "decided",
  "key": "roles.architect-temp-copy",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~16:10 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "S1456: on run ork-20261206-155109-584a2285 (slicer-go S33) the architect's cp of internal/relayrun/ledger.go into its temp dir was denied as needing approval, while Write to the same dir worked. adj 895 gave the architect the temp-dir Edit/Write grant; adj 726 pinned the copy glob Bash(cp WORKTREE/* TMPDIR) for the reviewer and adj 982 extended it to the gate only. internal/daemon/runner.go (claudeRunner.Run) adds engine.ReviewerTempCopies only for RoleReviewer and RoleGate, and internal/engine/brief_test.go TestArchitectBriefHasNoCopySentence pins that the architect brief has no cp sentence. The glob's accepted residual risk (perm.go ReviewerTempCopies comment): it cannot refuse -t DIR, a second source, .. in the source, or -l/-s after the first source, which put a link to the worktree file in the temp dir so an Edit of the copy changes the worktree.",
  "options": [
    {
      "label": "extend-architect",
      "summary": "Give the architect the same pinned cp grant and brief sentence as the reviewer and gate (adj 726, 982), on cloud Claude and claude-local",
      "tradeoffs": "Small change in internal/daemon/runner.go and internal/engine/brief.go; architect go test -overlay mutation probes work as for the reviewer; one more read-only role carries the accepted -l/-s/-t residual risk of the glob"
    },
    {
      "label": "brief-only",
      "summary": "Keep the cp grant reviewer and gate only; the architect brief says to make a temp copy by Read of the worktree file and Write of the copy into its temp dir",
      "tradeoffs": "No permission change; copies go through the model (slower, token cost, and a Write can drift from the original on large files)"
    }
  ],
  "recommendation": {
    "label": "extend-architect",
    "reasoning": "The architect already holds the temp-dir write grant (adj 895) and the same probe need as the reviewer and gate; the owner accepted this glob's residual risk for those roles (adj 726, adj 982), and an exact cp is more reliable than a model-written copy."
  },
  "decision": "extend-architect",
  "rationale": "Jon chose 'extend-architect (Recommended)' for adj 1025 in the AskUserQuestion of 2026-12-06.",
  "refs": [
    "S1456",
    "adj 895",
    "adj 982",
    "adj 726"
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
