---
{
  "id": 904,
  "title": "How should the test-only Base overlays section tell the reviewer which focused tests the implementer's mutation table already proved (S949)?",
  "status": "decided",
  "key": "report.mutation-lines",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S949 (reviewer of S385, adj 894 filed it): when every changed Go file is a test file, Base overlays says an overlay cannot isolate the product change, and the reviewer re-derives revert evidence. S869 already lists a ready go test -run command per added test, but the implementer's Mutation table (report part 5) is free prose that ork does not read.",
  "options": [
    {
      "label": "structured",
      "summary": "Add a machine-read report line per mutation (for example Mutation: TestName | PATH:N-M deleted | red) to the implementer, lead and part prompts; ork parses it and, in the test-only Base overlays, marks each Focused test the table names and offers a Mutation command for that deletion (reusing the S697 mutation entries), so the reviewer reruns the proof in one command",
      "tradeoffs": "Deterministic and rerunnable; changes the report contract of three prompts plus a parser and tests (size M); prose mutations that are not deletions of a line range (a changed condition) cannot become a command and are only listed"
    },
    {
      "label": "prose-scan",
      "summary": "Keep the report as is; ork scans the Mutation table part of the implementer report for backticked test names and marks matching Focused test lines as named in the implementer's mutation table",
      "tradeoffs": "Small (size S), no prompt change; a heuristic over prose, gives only a claim with no rerun command, and misses names written without backticks"
    },
    {
      "label": "drop",
      "summary": "Retire S949; S869's Focused test lines already let the reviewer rerun any test the table names, and re-deriving revert evidence stays the reviewer's job",
      "tradeoffs": "No cost; the friction S385's reviewer reported stays"
    }
  ],
  "recommendation": {
    "label": "structured",
    "reasoning": "Only a fixed line format lets ork turn the claim into a rerunnable proof (deterministic by code); the existing Tests: N passed line shows the report already carries machine-read lines, and the S697 mutation entries already build the command from a PATH:N-M deletion."
  },
  "decision": "structured",
  "rationale": "Standing delegation (Jon, session 1783f04d, 2026-12-03: routine calls take the recommendation): took the recommendation",
  "refs": [
    "S949",
    "S869",
    "adj 894"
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
