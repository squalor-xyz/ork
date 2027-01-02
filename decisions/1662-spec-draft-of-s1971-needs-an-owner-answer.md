---
{
  "id": 1662,
  "title": "Spec draft of S1971 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1971-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: What should a moved anchor say when its Files bullet names no symbol, heading or item?\nOptions:\n1. No shifted number: keep the line, say lines above the range were added or removed, and list the symbols now at the written range.\n2. Keep the shifted number: only bullets that name a target stop using git diff.\n3. No line: list a moved anchor only when its bullet names a target.\nRecommend: 1 - both S1819 bullets that went wrong named no target, so option 2 would not fix the report, and option 3 hides real moves.\nDecision key: briefs.anchor-drift-unnamed-range\n\nQuestion: Should a moved anchor be listed when it already holds a named symbol or lies inside it?\nRoutine: yes\nOptions:\n1. Not listed: treat the anchor as current.\n2. Listed: keep a line that gives the symbol's current range.\nRecommend: 1 - it removes false alarms; the cost is that a sub-range that moved within a long symbol goes unreported.\nDecision key: briefs.anchor-drift-nested",
  "refs": [
    "S1971"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
