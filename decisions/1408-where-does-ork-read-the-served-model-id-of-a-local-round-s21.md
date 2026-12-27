---
{
  "id": 1408,
  "title": "Where does ork read the served model id of a local round (S2140)?",
  "status": "decided",
  "key": "roles.local-model.served-model-source",
  "asked_by": "spec-ahead worker (Claude)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "S2140 records the row model plus the id the server reports on each local round. ork's adapters parse no model field today (internal/agent/claude, internal/agent/codex: no 'model' key is read). Since adj 1404 (2026-12-27) the Studio serves several models at once on oMLX (agents repo, llmnode/local-model-setup.md), so the row model and the served model can differ. Unverified here: whether claude-local's stream-json assistant messages carry the server's message.model, and whether codex-local's --json events carry a model at all. S2140 also depends on S2136 (per-round metrics, now specced).",
  "options": [
    {
      "label": "stream",
      "summary": "Read it from the vendor stream (claude-local assistant message.model; codex-local only if an event carries it), record 'unknown' when absent; first capture one real stream of each to confirm",
      "tradeoffs": "No new calls or grants; codex-local may always say unknown"
    },
    {
      "label": "server-query",
      "summary": "Query the local server's OpenAI-compatible /v1/models (or the launcher's base URL) at round start and record the id it lists for the row model",
      "tradeoffs": "Works for both vendors; ork learns the server URL and makes a network call it does not make today; a multi-model server lists several ids, so the match rule needs a design"
    },
    {
      "label": "row-only",
      "summary": "Record only the row model and drop the served id from S2140",
      "tradeoffs": "Smallest; cannot tell a server-side model swap apart, which was the slice's reason"
    }
  ],
  "recommendation": {
    "label": "stream",
    "reasoning": "It needs no new network surface, and one captured stream settles whether codex-local can report it."
  },
  "decision": "stream",
  "rationale": "Recommendation taken under Jon's standing delegation (answer-or-fable; take-recommendations) in ork orchestrator session 2026-12-27; routine: no new dependency, grant or reversal",
  "refs": [
    "S2140",
    "S2136"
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
