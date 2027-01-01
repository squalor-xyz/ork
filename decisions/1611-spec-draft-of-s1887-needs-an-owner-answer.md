---
{
  "id": 1611,
  "title": "Spec draft of S1887 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1887-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should ork handle Check commands listed under \"Run:\" that end up unclassified?\nOptions:\n1. Say why in the brief: when no command is classified, the brief names each command-looking span and the reason. What ork runs does not change.\n2. Make Run: a marker: \"Run:\" ends an Acceptance criteria block as \"Commands:\" does, so ork classifies and runs those commands. This extends adj 448 and does not help an entry that starts with words.\n3. Both: \"Run:\" ends the block, and the brief also says why when nothing is classified.\nRecommend: 1 - it covers every way a command gets dropped, including whichever S116 hit (not verified), and leaves adj 448 and what ork runs alone.\nDecision key: checks.unclassified-reason",
  "refs": [
    "S1887"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
