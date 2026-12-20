---
{
  "id": 1309,
  "title": "Spec draft of S1206 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1206-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-17",
  "decided_at": "2026-12-19",
  "context": "S1890, S1630, S1888 and S1889 report the same drift line problem. They could be retired or narrowed once this is answered. I did not read slicer-go, so the exact form of REF in S11 is unverified; the draft covers an absolute path the slice cites.\n\nQuestion: Who runs a Check line that passes a cited outside path to go run?\nThe 2026-12-11 note on S1206 says it waits on S1781 (exact-arg allowlist entries), which is now done. That points to option 2. The title says \"in the round checks\", which fits option 1.\nOptions:\n1. ork-row: ork runs it as a slice check row, for every vendor; no role allowlist changes, but roles do not see the result in-round unless they request the run.\n2. role-exact: a Claude implementer, reviewer or gate gets the exact allowlist entry; ork's own row still says orchestrator, and other vendors get nothing.\n3. both: ork runs the row and Claude roles also get the exact entry.\nRecommend: 1 - it is deterministic, works for every vendor and widens no role's grant.\nDecision key: checks.cited-path-rows\n\nQuestion: Which commands may take a cited outside path in a Check line?\nork rows run outside any sandbox, so a command such as rm on a cited path could change the reference tree.\nOptions:\n1. go-run-only: only go run of a package inside the worktree, with cited paths as program arguments.\n2. any-plain: any plain command ork already runs may name cited paths.\nRecommend: 1 - it covers the reported drift check and does not let ork run a file-changing command on a reference tree directly.\nDecision key: checks.cited-path-commands",
  "decision": "ork-row: ork runs it as a slice check row for every vendor, no role allowlist change; go-run-only: only go run of a worktree package may take cited paths.",
  "rationale": "Jon chose 'ork row, go run only (Recommended)'.",
  "refs": [
    "S1206"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---
