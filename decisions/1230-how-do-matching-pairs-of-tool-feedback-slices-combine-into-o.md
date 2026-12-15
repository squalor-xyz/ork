---
{
  "id": 1230,
  "title": "How do matching pairs of tool-feedback slices combine into one group?",
  "status": "decided",
  "key": "feedback.consolidate-group",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How do matching pairs of tool-feedback slices combine into one group?\nThe answer decides what `--apply` retires. With chaining, A and C can share a group although their titles do not match, because each matches B.\nOptions:\n1. keeper-match: take slices in keeper order (most notes, then lowest ID); each still ungrouped one becomes a keeper and takes the ungrouped slices that match it directly\n2. chained: any chain of matching pairs forms one group, even when its ends do not match\n3. all-match: every slice in a group must match every other one\nRecommend: 1 - every retired slice matches the slice that absorbs it, without splitting groups as strictly as all-match\nDecision key: feedback.consolidate-group",
  "decision": "keeper-match: take slices in keeper order (most notes, then lowest ID); each still ungrouped one becomes a keeper and takes the ungrouped slices that match it directly",
  "rationale": "Answered in ork on 2026-12-15: How do matching pairs of tool-feedback slices combine into one group? (S1823)",
  "refs": [
    "S1823"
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
