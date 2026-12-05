---
{
  "id": 1005,
  "title": "S1403: where do the reviewer's deny-rule probe rows come from, and which slices get them?",
  "status": "decided",
  "key": "brief.deny-probe-rows",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~18:50 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "adj 1004 (decided file) asks ork to list a spec's 'Not covered' write forms as probe rows in the brief for deny-rule slices. Evidence: in S1364 (run ork-20261205-230604-68fc9658) the sed -ni, >& and >| gaps showed up only through a reviewer's hand-written probe test. No spec has a 'Not covered' section today: S1364 has a 'Not in this slice:' line in Implement. The role checklist in internal/engine/brief.go (doneWhen) already turns the slice's 'Failing tests' and 'Check' bullets into implementer rows (sliceChecklistSections, checklistEntries); the reviewer and gate cases of the same function could read another section. Open: the source of the rows and how ork knows a slice is a deny-rule slice.",
  "options": [
    {
      "label": "spec-list",
      "summary": "A new optional spec section 'Not covered' (one bullet per write form, with the expected decision). When a slice has it, the reviewer and gate checklists add one row per bullet: 'Probe: FORM is judged as the spec says (a test or a stated reason)'. Detection is the section's presence.",
      "tradeoffs": "Generic and small (same code path as Failing tests); follows adj 1004's wording. Only catches forms the spec writer thought of; S1364's gaps were not foreseen."
    },
    {
      "label": "fixed-list",
      "summary": "ork keeps a fixed list of shell write forms (for example sed -ni, sed -i'', >|, >&FILE, &>>, 1>FILE, cp, mv, dd of=, git apply, truncate) and adds them as reviewer probe rows when the slice's Files names internal/agent/claude/pretool.go.",
      "tradeoffs": "Catches unforeseen gaps without spec work. A hard-coded list in ork to keep current, and a path-based trigger that only fits the claude-local approval hook."
    },
    {
      "label": "both",
      "summary": "The spec-list section, plus the fixed list as rows when Files names pretool.go.",
      "tradeoffs": "Most coverage; the most code and the longest reviewer briefs."
    },
    {
      "label": "drop",
      "summary": "No brief change; reviewers keep hand-writing probes.",
      "tradeoffs": "No cost; the S1364 gap pattern can repeat."
    }
  ],
  "recommendation": {
    "label": "spec-list",
    "reasoning": "It is what adj 1004 filed, needs no hard-coded vendor list, and reuses the checklist path; spec writers for deny-rule slices can seed the section from earlier gaps (S1364's sed -ni, >&, >|)."
  },
  "decision": "spec-list",
  "rationale": "Routine follow-up to adj 1004 (file); Jon's wave-tick instruction: 'take the recommendation on routine owner questions'.",
  "refs": [
    "S1403",
    "adj-1004",
    "S1364"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "amend",
      "note": "context",
      "was": {
        "context": "adj 1004 (decided file) asks ork to list a spec's 'Not covered' write forms as probe rows in the brief for deny-rule slices. Evidence: in S1364 (run ork-20261205-230604-68fc9658) the sed -ni, >& and >| gaps showed up only through a reviewer's hand-written probe test. No spec has a 'Not covered' section today: S1364 has a 'Not in this slice:' line in Implement. The reviewer checklist in internal/engine/brief.go (writeChecklist) already turns the slice's 'Failing tests' and 'Check' bullets into rows (sliceChecklistSections, checklistEntries); the same path could read another section. Open: the source of the rows and how ork knows a slice is a deny-rule slice."
      }
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---
