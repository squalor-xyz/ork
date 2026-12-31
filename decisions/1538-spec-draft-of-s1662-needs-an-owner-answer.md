---
{
  "id": 1538,
  "title": "Spec draft of S1662 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1662-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: How should a shape retry get at its refused report?\nOptions:\n1. copy-to-temp: ork copies the refused report into the role's temp directory and names it in the brief; no permission changes\n2. read-grant: let the role read the refused report at its own path in the run directory; needs a new read-only rule in the approval hook and a Read rule for cloud Claude\n3. inline: put the refused report's text in the retry brief for every role, with a size cap as the local handoff has\nRecommend: 1 - it uses access the role already has, where the slice title's literal reading (option 2) widens what a role may read\nDecision key: roles.previous-report",
  "refs": [
    "S1662"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
