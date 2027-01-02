---
{
  "id": 1671,
  "title": "Spec draft of S1981 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1981-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "S1981 asks for a change to ainal's check script or ignore rules, and ork has neither file. Adj 1668 records that ainal is parked. Adj 1651 closed S1955 for a similar request about ainal's check script.\n\nQuestion: Should S1981 change ork, when the build output comes from ainal's check script?\nRoutine: yes\nOptions:\n1. Close it: no ork change; close the slice as not ork work, and leave ainal's script and ignore rules to ainal.\n2. ork target directory: ork sets CARGO_TARGET_DIR outside the worktree for role shells and checks. This changes where Rust build output lands, so a command that reads `proto/target/` would stop finding it, and the slice needs a fresh spec.\nRecommend: 1 - the files at fault are not ork's, and nothing read here shows that another project needs ork to move build output.\nDecision key: checks.cargo-target-dir",
  "decision": "checks.cargo-target-dir: 1 - Close it",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1981 needs an owner answer",
  "refs": [
    "S1981"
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
