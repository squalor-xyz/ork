---
{
  "id": 1220,
  "title": "Spec draft of S1821 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1821-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: When the daemon wake finds an ID clash, does it refile by itself?\nThe refile moves `main` to origin (after a backup branch), and autopilot runs the wake every 10 minutes.\nOptions:\n1. opt-in: a new project switch, off by default; on means the wake refiles, off means it only reports the clash and names `ork refile`\n2. push-switch: the wake refiles whenever the project has `push` on, and otherwise only reports\n3. report-only: the wake never refiles; the owner runs `ork refile`\nRecommend: 1 - it gives the daemon step adj 1158 asks for without moving `main` in a project that did not ask for it.\nDecision key: filing.refile-trigger\n\nQuestion: How is a decided or rejected local-only adj record carried over?\n`docs/boundaries.md` currently says no automatic ork step runs `adj decide`.\nOptions:\n1. replay: ask again, then record the same decision or rejection with the original decider, citing the old ID, date and rationale\n2. ask-only: ask again and leave it open, with the old decision in the context for the owner to confirm\n3. refuse: do not refile while a local-only decided or rejected record exists\nRecommend: 1 - it copies an answer the owner already gave, and leaving it open would reopen a settled question.\nDecision key: filing.refile-decided\n\nQuestion: What does refile do when the local-only commits also change code or other non-tracking files?\nOptions:\n1. refuse: change nothing and name the commits, so the owner pushes or moves them first\n2. replay: cherry-pick the non-tracking commits onto origin, and refuse if one conflicts or mixes code with tracking files\nRecommend: 1 - it cannot lose or reorder code, and the clashes described in this slice came from tracking filings.\nDecision key: filing.refile-local-commits",
  "decision": "filing.refile-trigger: opt-in, a new per-project setting, off by default. filing.refile-decided-records: refuse to refile and list the decided records; ork never runs adj decide by itself.",
  "rationale": "Jon answered in an interactive question in the wave session, 2026-12-15. He chose Opt-in and Refuse.",
  "refs": [
    "S1821"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
