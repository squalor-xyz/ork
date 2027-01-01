---
{
  "id": 1629,
  "title": "Spec draft of S1920 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1920-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: Which failed local implementer rounds ask you instead of falling back?\nOptions:\n1. every-failure: every error or unclassified exit (stall, junk report, time or token limit) and every refused report asks; nothing falls back or retries until you answer.\n2. last-row-only: fallback to a later row stays; the question replaces only the stop on the last row and the local shape retry.\n3. report-only: only the local shape retry becomes a question; failed exits behave as today.\nRecommend: 1 - it matches the slice title and your request, but each local failure then waits for you, including under autopilot, and it narrows adj 156, adj 964 and the S1797 decision.\nDecision key: engine.local-failure-question\n\nQuestion: What can your answer to a failed local round do?\nRoutine: yes\nOptions:\n1. retry-or-next: free text or option 1 reruns the same local row with your guidance; option 2 moves the round to the next row.\n2. guidance-only: every answer reruns the same local row; to leave it you stop the run.\nRecommend: 1 - without a next-row choice, a local model that keeps failing has no way forward inside the run.\nDecision key: engine.local-failure-choices",
  "refs": [
    "S1920"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
