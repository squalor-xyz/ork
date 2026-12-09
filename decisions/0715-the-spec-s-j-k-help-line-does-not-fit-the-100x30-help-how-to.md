---
{
  "id": 715,
  "title": "The spec's j/k help line does not fit the 100x30 help; how to make room?",
  "status": "decided",
  "key": "ui.help-row-keys-line",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "The line \"j/k down/up row or pane line; g/G home/end first/last row, pane top/bottom\" is 74 columns, and the help's main area at 100x30 is 72. It wraps, so the help is one row over and four existing fit tests fail (TestOverviewHelpFitsAt100x30, TestHintBarOnTheOtherViews, TestHintBarHelpScreenSaysHowToClose, TestRoadmapEditHelpFits). Today's text is in `internal/tui/keys.go:156`; no other help text was changed.\nQuestion: The spec's j/k help line does not fit the 100x30 help; how to make room?\nOptions:\n1. Shorten the line to 72 columns or less: for example \"j/k down/up row or pane line; g/G first/last row or pane top/bottom\" (67). Only the line and its two tests change; no help line is lost.\n2. Merge two help lines: join \"1-4 (question) pick an option; y sends\" and \"t (question) type a free answer\" into one line. This frees a row, keeps the spec's exact text, and needs edits to `pane_test.go:1291` and the golden help views.\n3. Let the 100x30 help scroll by one more line: keep the spec's text and change the four tests to allow \"+3 more lines\". The closing \"available\" line is then not visible without scrolling.\nRecommend: 1 - it keeps the help height and every other line, and the meaning the slice asks for (rows and panes) stays.",
  "decision": "1",
  "rationale": "Answered in ork on 2026-11-29: The spec's j/k help line does not fit the 100x30 help; how to make room?",
  "refs": [
    "S252"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
