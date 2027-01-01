---
{
  "id": 1619,
  "title": "Spec draft of S1907 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1907-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork stop a test in an overlay run from hanging in an interactive editor?\nRoutine: yes\nOptions:\n1. All roles: set EDITOR=false and VISUAL=false in every vendor's role process and in ork's overlay pass run, replacing inherited and vendor_env values\n2. Reviewer and gate only: set the same two variables for the roles that get Base overlays, and in ork's overlay pass run\n3. Flag only: add a sentence to the Base overlays section warning that a command may open an editor, and change no environment\nRecommend: 1 - no role runs with anyone at an editor, and a flag cannot tell which test will reach one\nDecision key: engine.role-editor",
  "decision": "engine.role-editor: 1 - All roles",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1907 needs an owner answer",
  "refs": [
    "S1907"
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
