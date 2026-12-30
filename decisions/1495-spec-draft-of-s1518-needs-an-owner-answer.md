---
{
  "id": 1495,
  "title": "Spec draft of S1518 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1518-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: How should ork tell a config key from an adj key in slice text?\nRoutine: yes\nThis covers only names adj does not find. The no-decision-log message stays as it is under every option.\nOptions:\n1. ask-slicer: drop the name when `slicer config NAME` succeeds; this covers slicer's own config keys only\n2. scan-config-files: drop the name when it is a key path in any JSON config file in the project; broader, but more code and more chance of hiding a real missing key\n3. text-context: drop the name when the words around it call it a config key; no extra call, but it depends on wording\nRecommend: 1 - it covers the reported `id.prefix`, and slicer stays the owner of its own key list\nDecision key: spec.cited-config-key",
  "decision": "spec.cited-config-key: 1 - ask-slicer",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1518 needs an owner answer",
  "refs": [
    "S1518"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---
