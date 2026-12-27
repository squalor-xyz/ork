---
{
  "id": 1409,
  "title": "Is S2141 (local eval replay and A/B table) still wanted after adj 1404?",
  "status": "decided",
  "key": "roles.local-model.eval-replay",
  "asked_by": "spec-ahead worker (Claude)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "S2141 was filed for the adj 1344 A/B (qwen3.6-35b-a3b vs Muse Glimmer 1.5) with the adj 1345 eval set (an S364-style micro-task plus about 6 recent local-fit slices incl. S1791). adj 1344 is superseded by adj 1404 (2026-12-27): glimmer15 through claude-local on oMLX implements small slices, chosen on 12 of 12 passing runs. Qwen3.6 has not been served since 2026-12-26 (agents repo, llmnode/local-model-setup.md:73). The slice also says it needs the owner's design of the output table if unclear, and it builds on S2136 metrics.",
  "options": [
    {
      "label": "rescope",
      "summary": "Keep it as a general replay: 'ork eval local ROW' replays the adj 1345 set against one chosen local row from each slice's recorded base commit and prints one table row per slice (gate pass, stalls, no-output exits, turns, tokens, time to first event, tok/s, wall time); comparing rows is running it twice",
      "tradeoffs": "Keeps a reusable model check for future swaps; costs local time per run and a new command surface"
    },
    {
      "label": "retire",
      "summary": "Retire S2141: adj 1404 already chose the model from the llmnode verification runs, and S2136 metrics cover ongoing measurement",
      "tradeoffs": "No new command; a future model swap is measured by hand again (agents repo llmnode bench)"
    },
    {
      "label": "defer",
      "summary": "Keep S2141 as filed but hold it (needs-owner) until a next model swap is planned",
      "tradeoffs": "No work now; the row stays in the queue"
    }
  ],
  "recommendation": {
    "label": "defer",
    "reasoning": "The A/B it served is decided; the replay is useful only at the next swap, and the output design is still open."
  },
  "decision": "defer",
  "rationale": "Recommendation taken under Jon's standing delegation (answer-or-fable; take-recommendations) in ork orchestrator session 2026-12-27; routine: no new dependency, grant or reversal",
  "refs": [
    "S2141"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---
