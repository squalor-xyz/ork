---
{
  "id": 1496,
  "title": "Spec draft of S2230 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2230-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: In a section whose only tags are [later] or [owner], what is untagged text?\nRoutine: yes\nThis narrows \"a finding without a tag is a fix\". With option 1 or 2, a real defect written as a plain paragraph in such a section starts no fix round.\nOptions:\n1. list-items-fix: untagged list items stay fix findings; untagged paragraphs are evidence\n2. all-evidence: all untagged text there is evidence, as in section (C)\n3. keep-fix: untagged text stays a fix finding; only the prompts tell reviewers where to put evidence\nRecommend: 1 - it clears the S2223 sentence shape and still catches a defect written as a list item\nDecision key: review.prose-beside-deferred",
  "decision": "review.prose-beside-deferred: 1 - list-items-fix",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2230 needs an owner answer",
  "refs": [
    "S2230"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---
