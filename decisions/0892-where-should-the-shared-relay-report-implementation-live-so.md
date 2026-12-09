---
{
  "id": 892,
  "title": "Where should the shared relay report implementation live so the daemon can reuse it?",
  "status": "decided",
  "key": "stats.report-code-location",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "AGENTS.md requires an owner decision for structure, interfaces and new components. CLI’s daemon import prevents direct daemon reuse of its renderer. `adj check \"stats.report-code-location\"` returned `not found`; no decision was filed.\n\nQuestion: Where should the shared relay report implementation live so the daemon can reuse it?\nOptions:\n1. Shared package: Move builder, writer and embedded template into internal/relayreport; CLI and daemon call it directly, expanding the slice Files list.\n2. Injected callback: Keep implementation in CLI and inject a writer through daemon configuration, with entry-point wiring and tests.\nRecommend: 1 - permits direct reuse without an import cycle or a second ork process.\nDecision key: stats.report-code-location",
  "decision": "1. Shared package: move the builder, writer and embedded template into internal/relayreport; the CLI and the daemon call it directly, and the Files list grows to match. (Owner's standing delegation of 2026-11-29: the recommendation is taken.)",
  "rationale": "Answered in ork on 2026-12-03: Where should the shared relay report implementation live so the daemon can reuse it?",
  "refs": [
    "S839"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
