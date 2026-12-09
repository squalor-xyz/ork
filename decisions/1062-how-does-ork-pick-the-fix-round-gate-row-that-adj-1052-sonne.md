---
{
  "id": 1062,
  "title": "How does ork pick the fix-round Gate row that adj 1052 (sonnet-low) calls for?",
  "status": "decided",
  "key": "relay.gate-fix-round-source",
  "tags": [
    "relay"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "adj 1052 (decided 2026-12-08, sonnet-low): gates after a fix round run Claude sonnet low, with r38 (opus low) and r50 (gpt-6.1-sol medium) as fallback; a follow-up slice adds a fix-round Gate row and makes ork pick it. The matrix When fields (size, effort, importance, urgency, well-specified, split, sliver) have no round condition (slicer relay-roles add --help). ork already picks special rows by rule text: 'UI pass row (rNN)' and 'Spec check row (rNN)' (namedRowIDs, internal/slicercli/write.go), with project settings ui_pass_rows and spec_check_rows overriding them, and keeps those rows out of the reviewer and gate chains (plan building in internal/daemon/runs.go). A plain new Gate row without such a marker would join every gate chain today.",
  "options": [
    {
      "label": "rule-row",
      "summary": "A matrix Gate row (sonnet low) named by a rule 'Fix-round gate row (rNN)'; ork keeps it out of the normal gate chain, stores it as its own lineup chain, and runs it first for a gate in round 2 or later, then the Gate rows (r38, r50)",
      "tradeoffs": "Follows the UI pass and spec check precedent; no slicer change; the row sits in the matrix where the owner edits rows; no project setting until one is asked for"
    },
    {
      "label": "slicer-round",
      "summary": "Ask slicer for a round condition on matrix rows (first, fix, any), then have ork pass it to relay-roles recommend",
      "tradeoffs": "A real matrix field other tools could read; needs a slicer item first (cross-repo), so the saving waits"
    },
    {
      "label": "ork-setting",
      "summary": "A project setting gate_fix_rows (row ids), like spec_check_rows, with no rule default",
      "tradeoffs": "Per project and explicit; each project must set it, and a row that is not named would join the normal gate chain"
    }
  ],
  "recommendation": {
    "label": "rule-row",
    "reasoning": "It reuses ork's existing rule-named row mechanism, keeps the row out of first-round chains by construction, and needs no cross-repo work."
  },
  "decision": "rule-row",
  "rationale": "Jon chose the recommendation, rule row, in session 2026-12-08.",
  "refs": [
    "1052"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
