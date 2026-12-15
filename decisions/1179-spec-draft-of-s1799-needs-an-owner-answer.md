---
{
  "id": 1179,
  "title": "Spec draft of S1799 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1799-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Question: Where does ork get the removed concept's phrases?\nOptions:\n1. spec-list: the slice names them on a marked line in its spec, and the spec draft prompt says to write that line (this adds the prompt and its goldens to Files).\n2. diff-derived: ork takes the backticked spans from lines the branch removed from .md files; no spec change, but it misses plain words such as \"open question\".\n3. check-derived: ork takes the patterns of the slice's grep Check lines; no spec change, but it misses whatever the Check missed, as in the S78 case.\nRecommend: 1 - only a named list reliably holds plain-word phrases, and it is known before the implementer starts.\nDecision key: roles.removed-phrase-source\n\nQuestion: Which guidance files does ork search for the removed phrases?\nOptions:\n1. guides-and-docs: every AGENTS.md and CLAUDE.md, plus docs/**/*.md.\n2. agent-files: every AGENTS.md and CLAUDE.md only.\n3. all-markdown: every tracked .md file in the worktree.\nRecommend: 1 - it covers the S78 miss and the source-of-truth docs without the noise of changelog fragments and generated renders.\nDecision key: roles.removed-phrase-files\n\nQuestion: Which role briefs list the removed-phrase hits?\nOptions:\n1. implementer-reviewer: the same roles as Superseded citations (adj 1112).\n2. reviewer-gate: the same roles as Stale doc references; the implementer does not see the hits first.\n3. all-three: implementer, reviewer and gate.\nRecommend: 1 - the implementer fixes the stale lines and the reviewer checks them.\nDecision key: roles.removed-phrase-roles\n\nQuestion: Which slices get the removed-phrase search?\nOptions:\n1. doc-only: only a slice whose Files paths all end in .md, not counting changelog fragments, as the title says.\n2. any-slice: every slice for which ork has removed phrases, including code slices.\nRecommend: 1 - it matches the title and the reported case; widening it later is a small change.\nDecision key: roles.removed-phrase-slices",
  "decision": "roles.removed-phrase-source: 1 (spec-list). roles.removed-phrase-files: 1 (guides-and-docs). roles.removed-phrase-roles: 1. roles.removed-phrase-slices: 1 (doc-only).",
  "rationale": "Routine spec-draft question; recommendation taken under Jon's standing take-recommendations rule (session 2026-12-14, Jon: 'keep it going through release')",
  "refs": [
    "S1799"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---
