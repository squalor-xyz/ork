---
{
  "id": 1618,
  "title": "Spec draft of S1906 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1906-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should a role run an env-prefixed go test Check line with -v?\nS1529 (open, not landed) adds a `-count=1` entry in the same function under adj 1503. This choice is about `-v`, and option 1 also admits the two flags together once both are in.\nOptions:\n1. admit-verbose: ork also admits each admitted env-prefixed `go test` Check line with `-v` right after `test`, as a further exact allowlist entry\n2. hook-and-list: the hook ignores a standalone `-v` anywhere when it matches an env-prefixed entry, and ork also adds the `-v` entry for the cloud CLI allowlist, which the hook cannot widen\n3. drop: close the slice with no code; a role that needs the output relies on a Check line that already has `-v`\nRecommend: 1 - it widens only lines already admitted, by one output-only flag in one position, and follows the shape of adj 1503\nDecision key: launch.check-line-verbose",
  "refs": [
    "S1906"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
