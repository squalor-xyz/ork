---
{
  "id": 1439,
  "title": "Spec draft of S1460 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1460-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "The S1431 evidence is already fixed by S1254. The text above holds only the narrow rule that is certain: no product Go file means no call is added. S1471 (open) asks for a closely related narrowing: list a line only when Implement adds or changes a call.\n\nQuestion: How far should S1460 narrow the Command reply sequences list?\nOptions:\n1. Test-only gate: list nothing when Files has no non-test Go file, as drafted; no true warning is lost, but slices with product files can still get irrelevant lines.\n2. Tool-name match: also require a listed product file to name the command's tool in a string literal; less noise, but it misses calls made through wrappers such as a git or slicer client.\n3. Retire: close S1460 as covered by S1254 and leave any further narrowing to S1471.\nRecommend: 1 - it is small and deterministic and cannot hide a real reply shift in product code.\nDecision key: spec.reply-sequence-scope",
  "decision": "1 Test-only gate: list nothing when Files has no non-test Go file.",
  "rationale": "Routine; delegate took the recommendation. Small and deterministic, and it hides no real reply shift in product code; S1471 keeps the further narrowing.",
  "refs": [
    "S1460"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
