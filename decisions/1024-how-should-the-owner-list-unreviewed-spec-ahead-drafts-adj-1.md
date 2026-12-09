---
{
  "id": 1024,
  "title": "How should the owner list unreviewed spec-ahead drafts? adj 1021 chose slicer-note on the premise that `slicer find spec-ahead` lists them, and it does not.",
  "status": "decided",
  "key": "wave.spec-ahead-review-lookup",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "Question: How should the owner list unreviewed spec-ahead drafts? adj 1021 chose slicer-note on the premise that `slicer find spec-ahead` lists them, and it does not.\nOptions:\n1. list-json: keep the note and document reading it from slicer list --json; ask slicer for a notes field in find\n2. slicer-flag: also set a slicer flag on each applied slice, listed with slicer list --flag and cleared with slicer set --remove-flag\n3. state-file: the adj 1021 option with an ork state file and --list and --reviewed flags\nRecommend: 1 - it keeps the decided note and the size of S863, and a follow-up can add a flag if reading JSON is too awkward",
  "decision": "list-json: keep the slicer note and document reading it from slicer list --json; ask slicer for a notes field in find (recommendation 1, taken per Jon's standing instruction)",
  "rationale": "Answered in ork on 2026-12-06: How should the owner list unreviewed spec-ahead drafts? adj 1021 chose slicer-note on the premise that `slicer find spec-ahead` lists them, and it does not.",
  "refs": [
    "S863"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
