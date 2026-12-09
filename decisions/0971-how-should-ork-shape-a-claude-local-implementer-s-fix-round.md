---
{
  "id": 971,
  "title": "How should ork shape a claude-local implementer's fix round after a long review (S1251, S1226)?",
  "status": "decided",
  "key": "local.fix-round-findings",
  "tags": [
    "local"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "context": "S1251 (roadmap twin S1226, adj 956 filed it) proposes, for claude-local implementers, either one review finding per fix round or fix rounds at medium effort. Evidence: slicer-go S09 (ork-20261204-232823-50699615) rounds 3 and 4 made no change after a 12-finding review. Since then S1244 (landed 2026-12-05, adj 960) found the mechanism for those S09 rounds: they resumed a session already at 80K-101K tokens, over localFreshTokens, so the session ended before any edit; every claude-local round now starts fresh with a short handoff and only the open findings. Whether long finding lists still stall local fix rounds after S1244 is not yet observed. Splitting findings changes the round loop (findings come from triage in internal/engine/kinds.go; fix rounds are capped by roundLimit); the effort option only changes the effort ork passes for claude-local fix rounds. Spec-ahead writer 2026-12-05 did not choose: the options change the fix-round loop and the trial's budget.",
  "options": [
    {
      "label": "wait",
      "summary": "Hold S1251 until a claude-local fix round after S1244 shows the stall again; close it if none does within the local trial",
      "tradeoffs": "No cost now; S1244 may already fix the S09 case; the stall, if real, stays until new evidence"
    },
    {
      "label": "one-per-round",
      "summary": "For a claude-local implementer, send the fix findings one at a time, each in its own fresh session inside one fix round, then review once",
      "tradeoffs": "Smallest context per session; size M (split triaged findings, loop sessions, handoff per finding); more local wall time per round"
    },
    {
      "label": "medium-effort",
      "summary": "Run claude-local fix rounds at medium effort instead of the row's effort, sending the whole list as now",
      "tradeoffs": "Size S; unclear effect on a local qwen model; does not shrink the context"
    }
  ],
  "recommendation": {
    "label": "wait",
    "reasoning": "The only evidence predates S1244, which names a different cause and changes exactly that path; acting now risks building a loop change for a problem that may be gone (deterministic evidence first)."
  },
  "decision": "wait",
  "rationale": "Jon chose 'wait' for adj 971 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1251",
    "S1226",
    "S1244"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
