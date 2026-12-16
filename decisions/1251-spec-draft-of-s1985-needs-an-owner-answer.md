---
{
  "id": 1251,
  "title": "Spec draft of S1985 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1985-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: Which free slot makes held questions blockers?\nContext: adj 1248 says \"a slot is free and no other ready slice can fill it\". The local pool is separate from the cloud pool, so it can sit idle when no slice runs locally, and the global cap is shared by all projects.\nOptions:\n1. cloud-all-projects: A free cloud slot that no auto-on project's ready slice can fill; idle local slots do not count\n2. cloud-per-project: A free cloud slot under the project's cap that this project's own ready slices cannot fill\n3. any-slot: Any free cloud or local slot that the project's ready slices cannot fill\nRecommend: 1 - it interrupts only when cloud work really stops, which is the reason recorded in adj 1248\nDecision key: questions.blocker-slot\n\nQuestion: When work stalls, which open questions are blockers?\nOptions:\n1. holding-work: Every question that holds a slice or a run; unrelated adj asks and tool feedback stay held\n2. oldest-one: Only the oldest question that holds a slice or a run; the next follows if work is still stalled\n3. all-open: Every open question of the stalled projects except tool feedback\nRecommend: 1 - each of these can restart work, and unrelated asks cannot\nDecision key: questions.blocker-scope\n\nQuestion: When is the morning summary of held questions sent?\nContext: ork has no setting for a time of day. \"Local\" means the daemon process's time zone.\nOptions:\n1. fixed-eight: First pass at or after 08:00 daemon local time, with no setting\n2. setting: A machine-wide setting for the time, default 08:00 daemon local time\n3. fixed-six: First pass at or after 06:00 daemon local time, with no setting\nRecommend: 1 - no new setting or interface, and it can be added later\nDecision key: questions.morning-time\n\nQuestion: Are questions also held for projects with autopilot off?\nContext: Only auto-on projects have a refill that shows whether other work can start.\nOptions:\n1. auto-only: Hold only for auto-on projects; auto-off projects notify each run question at once, as today\n2. all-projects: Hold for every project; the daemon runs the blocker test for auto-off projects without starting anything\nRecommend: 1 - with autopilot off ork does not queue other work, so holding a question gains nothing\nDecision key: questions.held-auto-off",
  "decision": "questions.blocker-slot = 1, cloud-all-projects. questions.blocker-scope = 1, holding-work. questions.morning-time = 1, fixed-eight (first pass at or after 08:00 daemon local time, no setting). questions.held-auto-off = 1, auto-only.",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29: \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation(s) (2026-12-16).",
  "refs": [
    "S1985"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
