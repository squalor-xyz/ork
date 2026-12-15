---
{
  "id": 1163,
  "title": "Should a project muted with --mute show a sidebar cue in the TUI?",
  "status": "superseded",
  "key": "ui.muted-project-sidebar-cue",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "The new `--mute` leaves no cue on the TUI sidebar: in `needs-you-muted-80x24.txt` the muted project's row reads just `2 slicer`. The owner cannot tell a muted project from one with nothing open. Also, the existing `m` cue already means bell off (adj 702).\n\nQuestion: Should a project muted with --mute show a sidebar cue in the TUI?\nOptions:\n1. none: keep the row bare, as adj 1162 says (no needs-you number)\n2. cue: show a short cue such as `x` in the cue column, distinct from the bell `m`\n3. later: file it as a follow-up and decide there\nRecommend: 3 - adj 1162 is met as is; a cue needs its own glyph and cue-column check\nDecision key: ui.muted-project-sidebar-cue",
  "decision": "3",
  "rationale": "Answered in ork on 2026-12-12: Should a project muted with --mute show a sidebar cue in the TUI?",
  "superseded_by": 1164,
  "refs": [
    "S1204"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    },
    {
      "date": "2026-12-12",
      "event": "supersede",
      "note": "by 1164"
    }
  ]
}
---
