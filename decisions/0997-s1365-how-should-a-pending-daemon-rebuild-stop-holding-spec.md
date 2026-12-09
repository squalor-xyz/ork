---
{
  "id": 997,
  "title": "S1365: how should a pending daemon rebuild stop holding spec checks, review starts and the spec lock behind one long-running role?",
  "status": "decided",
  "key": "selfhost.rebuild-drain-limit",
  "asked_by": "Claude (spec-ahead subagent)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~14:40 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "2026-12-05: S1106 and then S983 (claude-local implementers, 1h07m+ each) held 'rebuild pending: waiting for 1 role' for over an hour. Meanwhile S1029 review, S1225 shape retry, S26 review and S62 waited 'waiting for daemon rebuild', and S1106's new run sat in its spec check: runSpecRole waits at the hold (internal/engine/speccheck.go, Deps.runSpecRole, Hold.WaitSpec) while the caller holds the daemon spec lock, so ork tracking commit was refused for over an hour (internal/daemon/tracking.go, waitSpecLock). adj 464 (selfhost.auto-rebuild = drain) holds new role starts until every running role ends; adj 797/798 build first and hold only after the build; adj 761 rejected brief-hold for S721 in favour of skip-inert. Each option below narrows or keeps adj 464.",
  "options": [
    {
      "label": "time-limit",
      "summary": "the drain holds new starts for at most N minutes (for example 20); after that it releases the hold, held spec checks and role starts go on with the current binary, and the rebuild waits for the next moment when no role runs (adj 464 idle form) before it holds again",
      "tradeoffs": "bounds every wait to N minutes; a busy daemon may run behind main longer, since an idle moment may not come while local runs overlap"
    },
    {
      "label": "spec-free",
      "summary": "spec checks never wait at the hold, so they never hold the spec lock behind a drain; role starts (implementer, review, fix rounds) still drain as adj 464 says",
      "tradeoffs": "frees the spec lock and tracking commits; reviews still wait an hour behind a long local role; spec checks run on the old binary"
    },
    {
      "label": "both",
      "summary": "spec-free plus time-limit",
      "tradeoffs": "fixes both seen waits; two rules to keep right"
    },
    {
      "label": "adopt",
      "summary": "rebuild between steps without waiting: the new daemon starts new steps and the old process keeps its running roles to the end (adj 464 option adopt, rejected then)",
      "tradeoffs": "no wait at all; two daemons and process-group handover is a large change with new failure modes"
    },
    {
      "label": "keep",
      "summary": "adj 464 as is",
      "tradeoffs": "no change; a long local role keeps holding every new start and the spec lock"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "A spec check is short and holds a shared lock, so it should not queue behind a drain; a time limit bounds the remaining wait for reviews without the cost of adopt."
  },
  "decision": "both",
  "rationale": "Jon chose 'Both (Recommended)': spec checks skip the rebuild hold, plus a time limit on the hold.",
  "refs": [
    "S1365",
    "adj-464",
    "adj-797"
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
