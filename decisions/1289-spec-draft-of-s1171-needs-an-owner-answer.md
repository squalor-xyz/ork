---
{
  "id": 1289,
  "title": "Spec draft of S1171 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1171-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: How does ork learn which strings a slice's Implement rewrites?\nOptions:\n1. reuse-removed-phrases: read the existing `Removed phrases:` line and have the spec-draft prompt ask for it on renames too (adds `internal/roles/prompts/spec-draft.md` and its goldens)\n2. new-marker: add a separate `Rewritten strings:` line with quoted strings, asked for by the spec-draft prompt (adds the same prompt files)\n3. parse-prose: take the backticked string after \"Replace\" or \"Rename\" in Implement, with no new line to write; it also covers specs already written but misses other wordings\nRecommend: 1 - one marker and one parser already exist, and the removed-phrases brief section stays limited to doc-only slices\nDecision key: speccheck.rewrite-source\n\nQuestion: Which files of a commit are scanned for new occurrences?\nOptions:\n1. skip-tracking: every file except the folders the removed-phrases search skips (`.slicer/`, `decisions/`, `landed-changed/` and others); rule u10 text is not searched\n2. plus-role-matrix: the same, and also `.slicer/relay-roles.json`, so a rule such as u10 in the S1099 evidence is flagged\n3. files-only: only the slice's Files paths; less noise, but an occurrence in an unlisted file is missed\nRecommend: 2 - it covers all the S1099 evidence without the noise of rendered tracking files\nDecision key: speccheck.rewrite-scan-scope",
  "decision": "speccheck.rewrite-source = 1, reuse-removed-phrases; speccheck.rewrite-scan-scope = 2, plus-role-matrix: every file except the folders the removed-phrases search skips, and also .slicer/relay-roles.json.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1171"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
