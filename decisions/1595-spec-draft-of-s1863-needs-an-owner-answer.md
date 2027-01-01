---
{
  "id": 1595,
  "title": "Spec draft of S1863 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1863-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Context: naming the venv is covered by adj 1215, but running it is not. Claude and claude-local reviewers and gates have no allow entry for a venv python (`internal/engine/perm.go:643`, `internal/engine/perm.go:151`). The slice does not say which vendor the blocked prism reviewer ran on.\n\nQuestion: Retire S1863 as covered, or also let reviewers run a project's venv python?\nOptions:\n1. Retire as covered: no code change; each project names its venv in its own AGENTS.md (adj 1215).\n2. Venv interpreter: add a project setting for the interpreter that runs reviewer_scripts, for Claude and claude-local reviewers and gates; this widens their allowlist and needs a new spec.\nRecommend: 1 - the reported block cleared once the path was named, and option 1 widens no permission.\nDecision key: launch.reviewer-venv-python",
  "refs": [
    "S1863"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
