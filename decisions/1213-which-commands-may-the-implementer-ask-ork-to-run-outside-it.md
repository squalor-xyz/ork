---
{
  "id": 1213,
  "title": "Which commands may the implementer ask ork to run outside its sandbox?",
  "status": "decided",
  "key": "roles.implementer-test-run-admission",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Which commands may the implementer ask ork to run outside its sandbox?\nOptions:\n1. Check rows only: a requested line must equal a Check row command of the slice. It covers Go and .NET slices and adds no new way to run arbitrary commands.\n2. Check rows or go test -run: also admit any `go -C DIR test -run NAME PKG` line, so the implementer can probe a test the spec does not list. This is Go only.\n3. Any line: ork runs whatever the implementer writes. This is the widest option and runs unreviewed commands outside the sandbox.\nRecommend: 1 - it fixes the cited .NET case and keeps the sandbox boundary, because ork runs only commands the owner already approved in the spec.\nDecision key: roles.implementer-test-run-admission\n\nThe owner's answer allowed \"a command or a file\" for the request. The draft uses a file in the implementer's temp directory. A command would need a live channel to a running role, which ork has no way to serve. Say if you want a command instead.",
  "decision": "Check rows only: a requested line must equal a Check row command of the slice. It covers Go and .NET slices and adds no new way to run arbitrary commands.",
  "rationale": "Answered in ork on 2026-12-15: Which commands may the implementer ask ork to run outside its sandbox? (S1808)",
  "refs": [
    "S1808"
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
