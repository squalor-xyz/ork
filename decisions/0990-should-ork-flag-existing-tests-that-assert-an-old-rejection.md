---
{
  "id": 990,
  "title": "Should ork flag existing tests that assert an old rejection when a slice widens what a function accepts?",
  "status": "decided",
  "key": "spec.stale-rejection-tests",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "context": "S1030: S892 step 5 made the report server rebuild on items notices, while TestReportServerIgnoresOtherNotices sends Parts [items] and expects no rebuild; the spec check found it by reading. ork cannot tell from spec text which inputs a function newly accepts, so any deterministic list is a heuristic.",
  "options": [
    {
      "label": "name-words",
      "summary": "List tests in the package of each changed Files Go path whose name holds Ignores, Rejects, Refuses, Skips or Denies and that call a function the Implement names, when the slice text does not name the test (advisory)",
      "tradeoffs": "Catches the S892 case; heuristic on names, may list tests the change does not touch"
    },
    {
      "label": "refs-list",
      "summary": "List every test that calls a function the Implement names in backticks (ork api refs), when the slice text does not name it (advisory)",
      "tradeoffs": "Not tied to test names; long, noisy lists on common functions"
    },
    {
      "label": "drop",
      "summary": "Retire S1030; leave this to the spec check's reading and the implementer's full test run",
      "tradeoffs": "No code; the full go test run in the slice's Check already turns such a test red before the gate"
    }
  ],
  "recommendation": {
    "label": "drop",
    "reasoning": "go test ./... in every Check already fails on such a test, so the implementer finds and fixes it in round 1; a name heuristic adds noise to every spec check."
  },
  "decision": "drop",
  "rationale": "Jon chose 'drop' for adj 990 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1030"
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
