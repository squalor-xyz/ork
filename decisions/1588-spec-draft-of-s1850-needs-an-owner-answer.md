---
{
  "id": 1588,
  "title": "Spec draft of S1850 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1850-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "I could not verify the slicer-go deletion directly, because that checkout is outside this run's reference paths. It rests on adj 1365 and adj 1359. I ran no tests.\n\nThese open items appear to ask for the same parity access and may be worth closing together: S1632, S1851, S1882, S1891, S1915, S1916, S1918 and S1946. I read only S1632, S1851, S1882, S1915 and S1916; the rest I judged by title or search snippet. S1851 also has a general part (a Check whose target test skips should not count as passing), which closing S1850 does not cover.\n\nQuestion: Close S1850 as moot, or still build env support for role sandboxes?\nRoutine: yes\nOptions:\n1. Close as moot: no code change, since Claude roles already run cited env-prefixed Check lines and slicer-go parity is deleted.\n2. Extend to Codex and Grok: spec how those roles get cited read paths and env-prefixed Check lines, after first confirming what blocks them today.\n3. Project role env: add a setting that puts named variables such as SLICER_PY_SRC into every role's environment; this needs a design first.\nRecommend: 1 - the one known use is gone and the general Claude path is already tested.\nDecision key: roles.parity-env-check",
  "decision": "roles.parity-env-check: 1 - Close as moot",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1850 needs an owner answer",
  "refs": [
    "S1850"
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
