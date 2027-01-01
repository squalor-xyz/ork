---
{
  "id": 1584,
  "title": "Spec draft of S1845 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1845-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should files already on the base branch appear in ork api changed and Base overlays?\nRoutine: yes\nOptions:\n1. Mark by name: list each path marked as the same as main (`on_base` in JSON), with no functions and no revert command\n2. Leave out: drop these files from both outputs without saying so\n3. Mark only: keep their functions and revert commands and add a mark\nRecommend: 1 - it removes the noise, and the reader can still see what was set aside and why\nDecision key: roles.changed-landed-display\n\nQuestion: How should ork decide that a changed file is already on the base branch?\nRoutine: yes\nOptions:\n1. Same content: the base branch changed the file since the merge base and the worktree does not differ from its tip\n2. Same patch: match the branch's commits to base branch commits by patch id, as git cherry does, and set aside their files\nRecommend: 1 - it also covers amended and squashed landings; its limit is that a file main changed again later stays listed\nDecision key: roles.changed-landed-match",
  "decision": "roles.changed-landed-display: 1 - Mark by name\nroles.changed-landed-match: 1 - Same content",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1845 needs an owner answer",
  "refs": [
    "S1845"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
