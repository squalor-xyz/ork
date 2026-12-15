---
{
  "id": 1189,
  "title": "Where does ork get the removed concept's phrases?",
  "status": "decided",
  "key": "roles.removed-phrase-source",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Where does ork get the removed concept's phrases?\nOptions:\n1. spec-list: the slice names them on a marked line in its spec, and the spec draft prompt says to write that line (this adds the prompt and its goldens to Files).\n2. diff-derived: ork takes the backticked spans from lines the branch removed from .md files; no spec change, but it misses plain words such as \"open question\".\n3. check-derived: ork takes the patterns of the slice's grep Check lines; no spec change, but it misses whatever the Check missed, as in the S78 case.\nRecommend: 1 - only a named list reliably holds plain-word phrases, and it is known before the implementer starts.\nDecision key: roles.removed-phrase-source",
  "decision": "spec-list: the slice names them on a marked line in its spec, and the spec draft prompt says to write that line (this adds the prompt and its goldens to Files).",
  "rationale": "Answered in ork on 2026-12-15: Where does ork get the removed concept's phrases? (S1799)",
  "refs": [
    "S1799"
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
