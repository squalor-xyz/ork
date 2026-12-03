---
{
  "id": 903,
  "title": "S943: how should a reviewer run a test against the base version of a changed test file in a test-only change?",
  "status": "decided",
  "key": "baseoverlay.whole-test-file-revert",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S929 reviewer (run ork-20261203-113020-b2674811): the Base overlays test-only note says to read base versions with git show, but a read-only role cannot write that output to its temp dir without a redirect, so an overlay revert probe of internal/cli/render_test.go was not possible. adj 889 (S900) covers fixture declarations but keeps every Test function.",
  "options": [
    {
      "label": "ork-writes-base",
      "summary": "ork writes the whole base test file and an overlay into the role temp dir and lists a Test file revert command, as it does for product files",
      "tradeoffs": "no new command or permission; reuses baseOverlaySection and writeOverlayJSON; only covers the files ork picks (a changed test file whose package gains a test in another file)"
    },
    {
      "label": "api-base",
      "summary": "add ork api base PATH DIR, which writes the merge-base version of PATH into a directory under the role temp dir",
      "tradeoffs": "covers any file the role chooses; but it is the first ork api subcommand that writes files, run by read-only roles under Bash(ork api *), so it widens what a read-only role can change"
    },
    {
      "label": "none",
      "summary": "keep git show reading; retire S943",
      "tradeoffs": "no work; the S929 guard-test probe stays impossible for read-only roles"
    }
  ],
  "recommendation": {
    "label": "ork-writes-base",
    "reasoning": "Deterministic and built by code (the overlay section already writes base copies to the temp dir), and it keeps read-only roles from gaining a file-writing command; it covers the S929 case, a guard test in one file against a renamed test in another."
  },
  "decision": "ork-writes-base",
  "rationale": "Standing delegation (Jon, session 1783f04d, 2026-12-03: 'ask me any questions that warrant it, given my delegation guideline'; routine calls take the recommendation): took the recommendation",
  "refs": [
    "S943",
    "S929",
    "S900"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
