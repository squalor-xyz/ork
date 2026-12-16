---
{
  "id": 1197,
  "title": "Spec draft of S1805 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1805-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: Where does the list of helper binaries per vendor come from?\nOptions:\n1. Hardcoded: a table in `internal/engine/helpers.go`, with codex listing `codex-code-mode-host`. This is the only helper named in the evidence; I could not find any other in the repo or confirm what else codex needs.\n2. Project config: a per-vendor helper list in the project registry or lineup settings, so the owner adds helpers without a rebuild.\n3. Discover: probe the vendor CLI (for example a `--version` call) and treat a spawn failure as the signal. This needs no list, but it adds a process start per round.\nRecommend: 1 - smallest change, matches the one observed failure, and can move to config later.\nDecision key: engine.vendor-helper-preflight\n\nQuestion: Which pending kind does a missing helper use?\nOptions:\n1. PendingError: reuse `runrec.PendingError` through `pauseError`. A retry re-runs the preflight, and no record or UI change is needed.\n2. New kind: add a `PendingHelper` kind that the TUI and status show separately. This is more visible but touches `internal/runrec/record.go` and the UI, which brings a UI pass.\nRecommend: 1 - the existing pause already carries a clear reason and a retry path.\nDecision key: engine.vendor-helper-pending-kind",
  "rationale": "Superseded: the draft's question was settled by adj 1202 and 1203, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1805"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "withdraw"
    }
  ]
}
---
