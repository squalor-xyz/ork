---
{
  "id": 1232,
  "title": "Spec draft of S1110 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1110-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-15",
  "context": "The draft covers only paths the slice cites. A standing grant written elsewhere, or a file named only by its base name (vcs.py in the S10 report), would still not appear in the brief. Option 1 is the draft as written; options 2 and 3 add to it.\n\nQuestion: Should a spec check brief also name read-only paths the slice does not cite?\nOptions:\n1. cited-only: name only the paths the slice cites; a port slice must cite its reference files by path\n2. ref-bundle: also copy the project's existing ref_bundle files into the spec check's temp directory and name them\n3. standing-list: add a per-project setting for standing read-only paths, including directories, and name them in the brief\nRecommend: 1 - it follows adj 1029 and adj 1079 with no new setting and no wider access\nDecision key: roles.spec-check-standing-paths",
  "refs": [
    "S1110"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    }
  ]
}
---
