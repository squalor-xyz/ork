---
{
  "id": 1490,
  "title": "Spec draft of S2227 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2227-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: How does a draft mark text that depends on a question?\nRoutine: yes\nOptions:\n1. inline-token: the role writes a token such as {adj #1} at each dependent place; ork replaces it with \"adj N\", or \"owner answer\" when there is no record, and refuses to apply a section whose token is unanswered\n2. section-list: each question block names its sections; ork appends an owner decision line to those sections and refuses to apply them until answered\nRecommend: 1 - it puts the id where the text uses it and adds no prose lines to Files or Check\nDecision key: draft.answer-mark\n\nQuestion: Which autopilot decision text counts as taking the recommended option?\nRoutine: yes\nOptions:\n1. exact-lines: keep one record with no options; accept one \"KEY: N - LABEL\" line per question (#N with no key), or for a single question also N, the label or \"Label: summary\"; anything else redrafts\n2. record-options: when a draft has one question, file the record with its options and recommendation and match the picked label; drafts with more questions always redraft\nRecommend: 1 - it covers several questions and matches what ork's routine decision already writes\nDecision key: draft.answer-match\n\nQuestion: Where does ork keep a draft that waits for an answer?\nRoutine: yes\nOptions:\n1. state-file: save it in the item's spec-checks directory, so a daemon restart keeps it\n2. memory: keep it in daemon memory only; after a restart the answer redrafts as today\nRecommend: 1 - autopilot answers can arrive hours later, across daemon rebuilds\nDecision key: draft.answer-store\n\nQuestion: What does the TUI need so that this covers it?\nRoutine: yes\nOptions:\n1. shared-path: add no TUI keys; a decision made through the existing TUI adj answer reaches the autopilot's code path\n2. draft-view-answers: add answer keys to the D draft view, which today only shows the Owner needed text\nRecommend: 1 - the draft view has no answer input today, and adding one is new UI\nDecision key: ui.draft-answer\n\nQuestion: Does a recommended answer on the command line also apply and spec-check by itself?\nRoutine: yes\nOptions:\n1. keep-flags: only the new draft is skipped; plain --answer still asks y or N for each section, and --apply --check applies and spec-checks\n2. auto-apply: a recommended answer applies the sections and runs the spec check with no prompt and no flag\nRecommend: 1 - it keeps the owner approval of adj 397 and the existing flags\nDecision key: draft.answer-check",
  "decision": "draft.answer-mark: 1 - inline-token\ndraft.answer-match: 1 - exact-lines\ndraft.answer-store: 1 - state-file\nui.draft-answer: 1 - shared-path\ndraft.answer-check: 1 - keep-flags",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2227 needs an owner answer",
  "refs": [
    "S2227"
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
