---
{
  "id": 1632,
  "title": "Spec draft of S1925 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1925-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: Which size S slices are carved for a local run?\nRoutine: yes\nS2211, the one slow case cited, was effort 2. Of the 74 open size S slices that have an effort, 32 are effort 2. A file-count limit has no measured threshold behind it.\nOptions:\n1. Effort two: carve a size S slice when its effort is 2\n2. Effort and files: carve only at effort 2 with more than 5 Files paths\n3. Effort or files: carve at effort 2, or with more than 5 Files paths\n4. Never automatic: size S runs whole unless slivers were filed by hand\nRecommend: 1 - it uses the complexity figure slicer already records and needs no invented threshold\nDecision key: roles.carve-size-s\n\nQuestion: What happens when the carve of a size S slice gives no usable slivers?\nRoutine: yes\nadj 1478 runs a size M slice whole on an effort 2 sliver, and adj 1477 holds it on other carve failures. For size S the carve is optional (adj 1475).\nOptions:\n1. Run whole: an effort 2 sliver, a failed role or an unreadable report runs the slice whole; filing errors still hold it\n2. Effort only: an effort 2 sliver runs it whole; every other failure holds it, as for size M\n3. Hold: any failure holds the slice until its spec changes or a cloud implementer is picked\nRecommend: 1 - an optional step should not stop a slice that the local model may take whole\nDecision key: launch.carve-size-s-failure",
  "refs": [
    "S1925"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
