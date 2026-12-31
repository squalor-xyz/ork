---
{
  "id": 1517,
  "title": "Spec draft of S1579 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1579-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: What should S1579 still do for .html files, given that .js is read and the error already names the supported types?\nRoutine: yes\nThe only `<script>` tags in `internal/relayreport/dashboard.html` hold template data and an injected script, so listing inline JavaScript functions would not have answered the `--match Runs` call.\nOptions:\n1. error-hint: add no HTML outline; the unsupported-file error also says to use Grep and Read in line ranges.\n2. html-headings: outline `.html` files by listing their h1 to h6 headings, which needs a new line scanner, tests and doc updates.\n3. close: retire the slice, because the title's second route (name the supported types) is already met.\nRecommend: 1 - it is a one-line change that tells the caller the next step, without a new scanner.\nDecision key: roles.api-outline-html",
  "decision": "roles.api-outline-html: 1 - error-hint",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1579 needs an owner answer",
  "refs": [
    "S1579"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---
