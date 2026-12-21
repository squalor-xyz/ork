---
{
  "id": 1372,
  "title": "Spec draft of S1358 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1358-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "The slice comes from a slicer-go item (S55) whose Check grepped for private `repr` or `reprList` helpers only in the `pytext` package. The gate found four more definitions elsewhere: `config.go:1349`, `config.go:1381`, `ids.go:37` and `prose.go:286`. Nothing in ork's code is about `repr`.\n\nI searched ork for it. The only hits are the unrelated word \"reproduction\" in `internal/engine/brief.go` and some test and doc mentions. So I cannot name a Files list or a failing test without knowing which ork component should change. The change is an ork design choice, so I did not guess.\n\nQuestion: Which ork component should make a removal-style Check grep every package?\nOptions:\n1. Spec-draft prompt rule: add a line to `internal/roles/prompts/spec-draft.md` and its golden, telling the draft that a Check which greps for a removed or renamed symbol must search the whole tree, not one package. Prompt text only. A golden test pins it.\n2. Deterministic Check lint: the Check lint in `internal/engine/brief.go` flags a grep Check whose search path sits inside one package directory while the Why speaks of removing a symbol. This is code and tested, but the heuristic is hard to define.\n3. Close as not ork's: the miss was a spec-writing error in slicer-go's S55. Mark S1358 as won't-do.\nRecommend: 1 - it is a small prompt change that matches the finding, and a lint heuristic would be fragile.\nDecision key: speccheck.grep-scope",
  "decision": "1 spec-draft prompt rule",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1358"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
