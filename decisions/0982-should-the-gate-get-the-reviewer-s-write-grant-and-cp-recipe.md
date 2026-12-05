---
{
  "id": 982,
  "title": "Should the gate get the reviewer's write grant and cp recipe for its own role temp dir, or should its brief stop promising scratch files there?",
  "status": "decided",
  "key": "roles.gate-temp-write",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S966: on run ork-20261203-151149-f04bd889 (S955) the gate's cp of report.go into its temp dir was denied as outside the working directories. internal/roles/prompts/gate.md:18 says the gate may write scratch files in {{temp_dir}}, and gate.md:177 mentions a probe overlay in the temp directory, but internal/daemon/runner.go (claudeRunner.Run, writeTMP) grants the temp-dir write only to RoleReviewer and RoleArchitect (adj 541 reviewer-only, adj 895 extend to the architect; its extend-all option, which named the gate, was not chosen).",
  "options": [
    {
      "label": "extend-gate",
      "summary": "Give the gate the reviewer's grant: --add-dir TMPDIR, Edit/Write under its own process temp dir and the pinned cp WORKTREE/* TMPDIR copy (adj 726), with the reviewer's brief sentences, on cloud Claude and claude-local",
      "tradeoffs": "Small change in internal/daemon/runner.go and internal/engine/brief.go (writesTMP, the cp sentence); gate revert probes work as the prompt promises; one more read-only role can write, only under its own temp dir"
    },
    {
      "label": "brief-only",
      "summary": "Keep the grant reviewer and architect only; gate.md stops promising scratch files and overlays in its temp dir and says it cannot write files",
      "tradeoffs": "No permission change; the gate loses revert probes and must rely on the reviewer's evidence"
    }
  ],
  "recommendation": {
    "label": "extend-gate",
    "reasoning": "The gate prompt already promises scratch files and overlay probes (gate.md:18, gate.md:177), the S955 gate needed one, and the grant stays limited to the role's own temp dir as adj 541, 726 and 895 set for the reviewer and architect."
  },
  "decision": "extend-gate",
  "rationale": "Owner chose 'Take all five (Recommended)' for adj 982-986 on 2026-12-05 11:02 ET.",
  "refs": [
    "S966",
    "adj 895",
    "adj 541"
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
