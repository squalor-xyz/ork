---
{
  "id": 1057,
  "title": "How should the UI pass see an HTML page at a phone width (S1539)?",
  "status": "decided",
  "key": "ui.pass-html-width-render",
  "tags": [
    "ui"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-07",
  "decided_at": "2026-12-08",
  "context": "adj 1039 filed S1539: the UI pass of S1500 (run ork-20261207-191702-a540c5c9) could judge the 400 px layout only by arithmetic, because the dashboard-html and report-html fixtures write HTML source. adj 977 (ui.pass-dashboard-render) chose a text render over a headless-browser screenshot on 2026-12-06; S1284 built it as pageText in internal/cli/pagetext_test.go, which has no width. Go's standard library has no HTML layout engine, and no headless browser (chromium, google-chrome, firefox) is on PATH on this host (checked 2026-12-07). S1536 is an example of the faults to catch: cells that break inside a word at 400 px.",
  "options": [
    {
      "label": "text-width",
      "summary": "Add a width mode to ork's text render: at N px apply the page's max-width media rules (hide .opt), and for each table print the visible columns with an estimated width per column and flag a cell whose longest unbroken word is wider than its share, at a fixed px per character. Standard library; an estimate, not a layout.",
      "tradeoffs": "Catches column fit and wrapping, not charts or real font metrics; deterministic and testable."
    },
    {
      "label": "browser",
      "summary": "Shell out to a FLOSS headless browser (Chromium or Firefox) the host provides and write a PNG (or its text layout) at N px. No Go dependency, but a host tool ork needs and does not check for today; reverses the screenshot part of adj 977.",
      "tradeoffs": "True rendering, charts included; a new external tool per host, slower, and not available here today."
    },
    {
      "label": "drop",
      "summary": "Keep the arithmetic in the UI pass; close S1539.",
      "tradeoffs": "No work; the UI pass keeps judging phone layout by hand."
    }
  ],
  "recommendation": {
    "label": "text-width",
    "reasoning": "No new tool or dependency, builds on S1284's pageText, and turns the hand arithmetic the S1500 UI pass did into code; adj 977 already chose text over a screenshot."
  },
  "decision": "text-width",
  "rationale": "Jon, interactive question in session 2026-12-08, chose the recommendation: width mode in the text render.",
  "refs": [
    "S1539",
    "S1500"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
