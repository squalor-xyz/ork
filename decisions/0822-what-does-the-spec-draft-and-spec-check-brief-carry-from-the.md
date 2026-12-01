---
{
  "id": 822,
  "title": "What does the spec draft and spec check brief carry from the spec view?",
  "status": "decided",
  "key": "roles.spec-view-brief",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Question: What does the spec draft and spec check brief carry from the spec view?\nOptions:\n1. Keys only: the brief adds a `## Cited decisions` section with the key lines. The `## Slice` JSON stays, since it already holds every section body and the brief's checks read it. `ork api spec` prints sections and keys for a role that wants them again.\n2. Full view beside the JSON: the brief adds the whole `ork api spec` text (sections and keys). The sections then appear twice in the brief.\n3. Full view instead of the JSON: the brief drops the `## Slice` JSON for these two roles. That needs a flag in `BuildBrief`, because `doneWhen` and `checkCommandSections` read `in.SliceJSON`.\nRecommend: 1 - the JSON already holds the section text, so the key states are the only new content; options 2 and 3 add tokens or code for no new information.\nDecision key: roles.spec-view-brief",
  "decision": "Keys only: the brief adds a `## Cited decisions` section with the key lines. The `## Slice` JSON stays, since it already holds every section body and the brief's checks read it. `ork api spec` prints sections and keys for a role that wants them again.",
  "rationale": "Answered in ork on 2026-12-01: What does the spec draft and spec check brief carry from the spec view? (S805)",
  "refs": [
    "S805"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---
