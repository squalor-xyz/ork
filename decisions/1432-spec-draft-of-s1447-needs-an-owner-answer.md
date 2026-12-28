---
{
  "id": 1432,
  "title": "Spec draft of S1447 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1447-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-28",
  "context": "The last four sections are left as they are. Whether ork builds anything here, and in what form, depends on this answer.\n\nQuestion: Where should the empty-fixture flag (S1447, a duplicate of S1437) live?\nOptions:\n1. Move to slicer-go: file the proposal in slicer-go with the S22 evidence, then retire S1447 and S1437 in ork.\n2. ork prompt text: keep S1447, add one general empty-fixture rule to ork's reviewer and spec check prompts, and retire S1437.\n3. ork code check: keep S1447, have ork detect empty parity fixtures itself, which ties ork to slicer-go's scenario format, and retire S1437.\n4. Drop: retire S1447 and S1437 and file nothing elsewhere.\nRecommend: 1 - the fixtures and the Git-only code paths are in slicer-go, and the note on S1437 already says to move it there.\nDecision key: boundary.parity-fixture-check",
  "refs": [
    "S1447"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    }
  ]
}
---
