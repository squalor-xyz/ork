---
{
  "id": 1423,
  "title": "Spec draft of S1430 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1430-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "chat reply, ork orchestrator session 2026-12-28",
  "created": "2026-12-27",
  "decided_at": "2026-12-28",
  "context": "Files, Failing tests, Implement and Check are still empty. What they hold, and whether ork changes at all, depends on this answer.\n\nI did not read `../slicer` or slicer-go, because the brief limits reads to this worktree. So I have not checked whether the Python `_emit` calls still exist, or whether slicer-go or slicer already has or plans such a check. I skipped the `slicer --root ../slicer find` step from `AGENTS.md` for the same reason.\n\nOption 1 changes no ork code. Option 2 would change `internal/roles/prompts/reviewer.md`, its golden and a test in `internal/roles/roles_test.go`.\n\nQuestion: Where should the Python-to-Go payload key diff for S1430 live?\nOptions:\n1. slicer-go-script: retire S1430 in ork and file the diff in slicer-go as a project script, which its Check or `reviewer_scripts` can run\n2. reviewer-prompt: ork's reviewer prompt tells the reviewer to compare a ported command's JSON keys with a readable reference and report unstated differences, as a model judgment rather than a deterministic check\n3. ork-check: ork gets its own deterministic check that extracts and compares the keys, which puts Python and slicer-go conventions into ork\nRecommend: 1 - the key extraction is specific to one project, stays deterministic there, and ork already lets a project run its own reviewer scripts\nDecision key: boundary.port-key-diff",
  "decision": "Retire S1430 in ork; the check does not belong in ork",
  "rationale": "Jon, 2026-12-28, on retiring S1430 in ork and filing it as a slicer-go script: 'sounds reasonable'. The slicer-go filing was not made: checked afterwards, the Python port is finished (slicer-go S123 removed the parity harness, no open slices), so the script would have nothing to compare.",
  "refs": [
    "S1430"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
