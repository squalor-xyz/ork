---
{
  "id": 1158,
  "title": "How does ork recover when its slice or adj filings clash in ID with origin?",
  "status": "decided",
  "key": "filing.id-clash-recovery",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "S1644 pulls fast-forward only before filing and files anyway when main has diverged (adj 1110); renumbering was left to a slicer renumber that does not exist. On 2026-12-11/12, 48 local tool-feedback slices and 11 adj asks clashed with origin twice and were refiled by hand (commit 1419ac7d9, then again).",
  "options": [
    {
      "label": "ork-refile",
      "summary": "an ork refile command and daemon step: back up local tracking commits, fast-forward to origin, re-file local-only slices and adj asks under fresh IDs with a note of the old ID"
    },
    {
      "label": "slicer-renumber",
      "summary": "file a renumber in slicer; ork only calls it"
    },
    {
      "label": "refuse",
      "summary": "change adj 1110 to refuse filing on a diverged main"
    }
  ],
  "recommendation": {
    "label": "ork-refile",
    "reasoning": "It is what was done by hand twice; the steps are deterministic."
  },
  "decision": "Both ork-refile and slicer-renumber: build an ork refile command and daemon step now, and also ask slicer for a renumber that ork calls once it exists.",
  "rationale": "Owner decision in a Claude Code chat session, 2026-12-12; owner answered '(1), but also (2)'.",
  "refs": [
    "S1644"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---
