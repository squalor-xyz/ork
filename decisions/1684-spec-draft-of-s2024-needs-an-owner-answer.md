---
{
  "id": 1684,
  "title": "Spec draft of S2024 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2024-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: Which directories should ork create in the worktree for Check lines?\nRoutine: yes\nOptions:\n1. named-cache-paths: create the parent directory of each path with a `.cache` part that a Check line names, before each role round and before the slice checks.\n2. output-flag-paths: create the parent directory of each output-flag value, such as `-coverprofile`, whatever its directory is called.\n3. always-cache: create `.cache/` in the project folder of every run, whatever the Check lines say.\n4. spec-warning: create nothing, and have the spec check warn when a Check line writes into a directory that the tree does not have.\nRecommend: 1 - it fixes the reported failure and makes only directories that the slice names.\nDecision key: checks.cache-dirs",
  "decision": "checks.cache-dirs: 1 - named-cache-paths",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2024 needs an owner answer",
  "refs": [
    "S2024"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---
