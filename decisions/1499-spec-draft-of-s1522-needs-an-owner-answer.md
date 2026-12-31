---
{
  "id": 1499,
  "title": "Spec draft of S1522 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1522-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply, orchestrator session, 2026-12-31",
  "created": "2026-12-30",
  "decided_at": "2026-12-31",
  "context": "`slicer check` is slicer's command, so this ork slice has no clean ork-side fix. Filing it in slicer is a write to another repository. I did not read slicer-go, so I have not checked whether it already has this flag or has it planned. I also did not find why s568, s569 and s571 were retired.\n\nQuestion: Where should the slicer check warning summary be built?\nOptions:\n1. Move to slicer: file the request in slicer (slicer-go for new work) and retire S1522 in ork.\n2. ork wrapper: add an ork command that runs slicer check and collapses the warnings, and tell roles to use it.\n3. Drop it: retire S1522 and file nothing, relying on ork's brief filtering.\nRecommend: 1 - slicer owns the output, and a fix there helps every caller without ork duplicating the command.\nDecision key: boundary.slicer-check-summary",
  "decision": "boundary.slicer-check-summary: 1 - Move to slicer. slicer-go already has it as `slicer-go check --summary` (slicer-go S124, done), so nothing new is filed there; S1522 is retired and ork gets the option when its projects use slicer-go.",
  "rationale": "Jon answered 'yes' to moving this to slicer-go (orchestrator session, 2026-12-31). Checked before filing: the option already exists there; the Python slicer ork calls today does not have it.",
  "refs": [
    "S1522"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---
