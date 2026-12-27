---
{
  "id": 1407,
  "title": "How should autopilot spec-ahead share the global cap across projects in one pass?",
  "status": "decided",
  "key": "autopilot.spec-ahead-project-share",
  "asked_by": "spec-ahead worker (Claude)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "AskUserQuestion, ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "autoPassFor (internal/daemon/auto.go) runs projects in registry order; each specAhead drafts up to autoSpecBatch (5) slices, each holding one global_cap slot (takeSpecAheadSlot). When the cap is full the step stops for that project, and every later project meets the same full cap; when it is free, the first project's batch runs before any other project drafts. The owner's earlier rule is that spec-ahead counts against the global cap (2026-12-13). On 2026-12-27 the owner asked that spec-ahead for the queue be built into ork. S2171 implements the chosen option.",
  "options": [
    {
      "label": "round-robin",
      "summary": "Keep the global cap; run spec-ahead after every project's refill as rounds of at most one draft per auto-on project, starting each pass after the project served last",
      "tradeoffs": "Fair across projects and keeps the cap rule; with global_cap 1 and a relay running, still nothing drafts that pass"
    },
    {
      "label": "own-slot",
      "summary": "Give spec-ahead its own slot outside global_cap (a setting spec_ahead_slots, default 1), plus round-robin order",
      "tradeoffs": "Drafts keep coming while relays fill the cap; one more concurrent cloud role than global_cap allows, which reverses the counts-against-cap rule"
    },
    {
      "label": "order-only",
      "summary": "Keep today's step and cap; only rotate which project goes first each pass",
      "tradeoffs": "Smallest change; the first project in a pass can still take the whole batch"
    }
  ],
  "recommendation": {
    "label": "round-robin",
    "reasoning": "It fixes the per-pass starvation without changing the owner's cap rule; own-slot is a usage decision for the owner."
  },
  "decision": "round-robin",
  "rationale": "Jon 2026-12-27: 'Round-robin (Recommended)'",
  "refs": [
    "S2171"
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
