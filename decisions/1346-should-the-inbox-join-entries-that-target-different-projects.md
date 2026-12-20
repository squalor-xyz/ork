---
{
  "id": 1346,
  "title": "Should the inbox join entries that target different projects?",
  "status": "decided",
  "key": "feedback.inbox-target-match",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "The inbox matches entries across target projects. CONFIRMED by reading `internal/feedbackinbox/inbox.go:186-199`:\n- Exact key or alias lookup ignores `Entry.Project`.\n- The title match checks only the tool (`cur.Tool != e.Tool`), not the project.\n- An entry about an unregistered tool such as `go` targets the run's own project (`internal/engine/toolfeedback.go:94-97`).\n\nSo a similar report from a run in another project joins the first project's entry. It gets published only there, and a drop in one project hides it in the other. PLAUSIBLE: I did not run it. Spec step 2 is silent on the project, so this is a design choice.\n\nQuestion: Should the inbox join entries that target different projects?\nOptions:\n1. [change] Same project for title match: a reworded repeat joins only an entry with the same target project; an exact key stays one entry everywhere\n2. [change] Same project for both: key and title match only within the target project, and the verbs take PROJECT when a key is in two projects\n3. [keep] Keep: one entry per key or similar title across projects; the first target wins and other projects' reports are sources\nRecommend: 1 - a one-line check at inbox.go:195 keeps a reworded report in its own project; identical proposal text from two projects is rare\nDecision key: feedback.inbox-target-match",
  "decision": "1 - Same project for title match (delegate took the recommendation under Jon's standing rule, 2026-12-20)",
  "rationale": "Answered in ork on 2026-12-20: Should the inbox join entries that target different projects?",
  "refs": [
    "S2098"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
