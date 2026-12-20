---
{
  "id": 1329,
  "title": "Spec draft of S1263 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1263-draft",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "Question: Which go run form may a read-only role use on its temp-dir probe?\nContext: The slice note of 2026-12-11 points to exact-argument entries (S1781). The later Python grant (adj 1268) used a glob. Either form runs arbitrary code.\nOptions:\n1. exact-file: admit only `go run TMPDIR/probe.go` as an exact argv; one fixed file name, no program arguments and no second source file\n2. glob: admit `go run TMPDIR/*`, so any file name or sub-directory and any arguments; refuse `..` in cloud and local roles as for Python; further .go files outside the temp dir can still be compiled in on cloud roles\nRecommend: 1 - it follows the slice note, is enough for a stdlib probe and needs no extra deny rule\nDecision key: launch.reviewer-temp-go\n\nQuestion: Which roles get the temp-dir go run grant?\nContext: The architect reported the friction. Only the reviewer, gate and architect can write their temp dir. The Python grant went to the reviewer and gate only.\nOptions:\n1. all-three: the claude and claude-local architect, reviewer and gate\n2. reviewer-gate: the reviewer and gate only, as for the Python script; the reporting architect stays without it\n3. architect-only: only the architect, the role that reported it\nRecommend: 1 - it covers the reporter, and the other two already run their own code through go test overlays or Python scripts\nDecision key: launch.reviewer-temp-go-roles",
  "decision": "exact-file: only go run TMPDIR/probe.go as an exact argv; all-three: claude and claude-local architect, reviewer and gate.",
  "rationale": "Jon chose 'Exact file, all three (Recommended)'.",
  "refs": [
    "S1263"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-18",
      "event": "amend",
      "note": "context",
      "was": {
        "context": "Recommend: 1 - it follows the slice note, is enough for a stdlib probe and needs no extra deny rule\nDecision key: launch.reviewer-temp-go\n\nQuestion: Which roles get the temp-dir go run grant?\nContext: The architect reported the friction. Only the reviewer, gate and architect can write their temp dir. The Python grant went to the reviewer and gate only.\nOptions:\n1. all-three: the claude and claude-local architect, reviewer and gate\n2. reviewer-gate: the reviewer and gate only, as for the Python script; the reporting architect stays without it\n3. architect-only: only the architect, the role that reported it\nRecommend: 1 - it covers the reporter, and the other two already run their own code through go test overlays or Python scripts\nDecision key: launch.reviewer-temp-go-roles\n\nSpec draft of S1276:\nApplied Why (uncommitted)\nApplied Files (uncommitted)\nApplied Failing tests (uncommitted)\nApplied Implement (uncommitted)"
      }
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---
