---
{
  "id": 861,
  "title": "How does ork tell a code or file name from an adj key when it lists Cited decisions (S838)?",
  "status": "decided",
  "key": "spec.cited-key-shape",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S838 with S845, S848 and S849 folded in, speccing 2026-12-02.",
  "options": [
    {
      "label": "shape-and-wire-list",
      "summary": "Skip a date after adj or decision (a number followed by a hyphen and a digit), a dotted name whose first part is one letter (a Go receiver such as e.stop), a name whose last part is a file extension (go, md, txt, sh, py, html, yml, yaml, toml, mod, sum, jsonl), and, for a key adj does not find, a daemon wire method name (spec.check); a daemon test keeps the wire list in step with the Method constants"
    },
    {
      "label": "citation-phrase",
      "summary": "List a not-found key only when a citation phrase (adj, adj N, owner DATE) precedes it, as the diff check does (adj 640)"
    }
  ],
  "recommendation": {
    "label": "shape-and-wire-list",
    "reasoning": "It removes every logged false positive (S382, S808, S813, S841) and keeps the existing not-found tests, where a bare backticked key is still checked; cli.json is a real key, so json is not in the extension list; a found key is never dropped."
  },
  "decision": "shape-and-wire-list",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S838, 2026-12-02",
  "refs": [
    "S838"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
