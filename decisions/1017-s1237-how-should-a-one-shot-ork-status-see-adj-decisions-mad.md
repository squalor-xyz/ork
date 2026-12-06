---
{
  "id": 1017,
  "title": "S1237: how should a one-shot ork status see adj decisions made with the adj CLI while no TUI is attached?",
  "status": "decided",
  "key": "poll.one-shot-freshness",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~00:10 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "S1237: ork status listed asks decided with adj at 19:56 ET as open at 20:20 ET, while asks decided later through ork cleared. Mechanism: with no TUI attached the cache is idle (adj 301, poll.idle-backoff: no timed reads), and Cache.Get (internal/cache/cache.go) returns the cached value once read; only Cache.Refresh calls (adjwrite.go after ork's own adj writes) or a git HEAD change re-read, and a HEAD change re-reads Decided but not Open. Any fix adds adj reads that adj 301 chose not to make. Spec-ahead writer 2026-12-06 did not choose.",
  "options": [
    {
      "label": "stale-on-read",
      "summary": "While idle, Get re-reads a part whose last read is older than its interval before answering; still no timed reads",
      "tradeoffs": "Every one-shot read (status, snapshot, dashboard) is at most an interval old; size S; one adj or slicer call per stale part per request"
    },
    {
      "label": "status-refresh",
      "summary": "ork status refreshes Open and Decided for each adj project before reading",
      "tradeoffs": "Narrow; size S; other one-shot reads stay stale"
    },
    {
      "label": "head-open",
      "summary": "A git HEAD change also re-reads Open",
      "tradeoffs": "Smallest; size S; misses decisions not yet committed"
    }
  ],
  "recommendation": {
    "label": "stale-on-read",
    "reasoning": "Keeps adj 301's no-timer rule while bounding staleness for every one-shot client, at the cost of reads only when someone asks."
  },
  "decision": "stale-on-read",
  "rationale": "Jon chose 'Stale-on-read (Recommended)' for adj 1017.",
  "refs": [
    "S1237",
    "301"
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
