---
{
  "id": 1553,
  "title": "Spec draft of S1757 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1757-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should ork tell that a slice's Check requires child items?\nRoutine: yes\nS81's evidence row was a plain `slicer list --json --lean` (S1758), so a rule that only reads `--parent` commands would miss a requirement stated in prose. The recommended rule can misfire on a Check that expects no children, such as \"no item has parent ID\". It also misses wording that does not put the ID right after \"parent\".\nOptions:\n1. Parent and ID: the Check section holds \"parent ID\" for the run's own item, in prose or as the --parent flag.\n2. Command only: only a Check command that runs slicer list --parent ID counts.\n3. Child wording: prose such as \"child slices\" or \"child items\" also counts, with no ID needed.\nRecommend: 1 - it catches both prose and commands with one narrow match and does not guess from loose wording.\nDecision key: checks.child-items-trigger",
  "decision": "checks.child-items-trigger: 1 - Parent and ID",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1757 needs an owner answer",
  "refs": [
    "S1757"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---
