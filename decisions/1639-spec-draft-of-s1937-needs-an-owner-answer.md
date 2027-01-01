---
{
  "id": 1639,
  "title": "Spec draft of S1937 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1937-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork treat a cited adj number that the project's decision log does not hold?\nRoutine: yes\nS2011 and S2022 report the same Check incomplete line (for `ork adj 1116`). Option 1 would likely cover both, so you may want to retire them; I changed no tracking.\nork cannot tell by code whether a number is \"only an example\", so option 1 treats every absent number the same. A mistyped number still shows, as not found.\nOptions:\n1. not-found: list any number adj reports as not_found as not found, with no Check incomplete line\n2. project-qualified: skip only numbers written with another project's name, such as \"ork adj 1116\"; other phrasings stay incomplete\n3. both: do 1, and also skip qualified numbers so one that collides with a local id is not listed as the local record\nRecommend: 1 - it covers every phrasing using adj's own error code, and needs no list of project names\nDecision key: spec.cited-absent-record",
  "decision": "spec.cited-absent-record: 1 - not-found",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1937 needs an owner answer",
  "refs": [
    "S1937"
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
