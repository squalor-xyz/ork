---
{
  "id": 1229,
  "title": "Spec draft of S1954 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1954-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Should a decided draft question make autopilot redraft the slice, replacing that part of adj 1108?\nOptions:\n1. redraft-decided: A decided question is redrafted automatically; open and closed still skip; adj 1108 is superseded.\n2. keep-1108: A decided question still skips until you run ork spec draft ID --answer; this slice is not built.\nRecommend: 1 - it is what the slice title asks for, and the decision is already in adj.\nDecision key: launch.autopilot-decided-redraft\n\nQuestion: What if the redraft asks a new owner question while autopilot.ID-draft is already decided?\nOptions:\n1. next-round: File it under the next free key, such as autopilot.ID-draft-2; once decided, redraft with the decisions of every round.\n2. skip-report: File nothing and skip the slice with a reason; you run ork spec draft ID by hand.\nRecommend: 1 - it keeps follow-up questions from stalling the slice the same way again.\nDecision key: autopilot.redraft-new-question\n\nQuestion: How often may a pass redraft when the slice stays unspecified after a decided redraft?\nOptions:\n1. once-stored: Once per decided record, remembered on disk across daemon restarts.\n2. once-per-daemon: Once per decided record until the daemon restarts.\n3. every-pass: Every pass until the slice is specced.\nRecommend: 1 - a draft with problems would otherwise spend the role every 10 minutes.\nDecision key: autopilot.redraft-limit\n\nQuestion: Should the pass also file each question's own decision key from the autopilot record's decision text?\nOptions:\n1. brief-only: Give the record's questions and decision to the redraft and file nothing more.\n2. file-keys: Also parse the decision text and file each question's key, as --answer does; text that does not parse is only passed to the redraft.\nRecommend: 1 - the decision is free text, so parsing it can record the wrong option.\nDecision key: autopilot.redraft-question-keys",
  "decision": "launch.autopilot-decided-redraft: redraft-decided; this supersedes the part of adj 1108 that skips a decided draft question. autopilot.redraft-new-question: next-round. autopilot.redraft-limit: once-stored. autopilot.redraft-question-keys: brief-only.",
  "rationale": "Jon answered in an interactive question in the wave session, 2026-12-15. He chose Redraft, described as once per decision, remembered on disk, new question under the next key, decision text not parsed.",
  "refs": [
    "S1954"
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
