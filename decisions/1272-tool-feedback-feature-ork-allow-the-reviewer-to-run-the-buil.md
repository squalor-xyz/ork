---
{
  "id": 1272,
  "title": "Tool feedback (feature, ork): Allow the reviewer to run the built checker binary read-only on files in its temp director",
  "status": "decided",
  "key": "tool-feedback.ork-1a080d85",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Proposal: Allow the reviewer to run the built checker binary read-only on files in its temp directory, for slices that are not Go\nRole: reviewer\nRun: ork-20261217-031152-27b4a73a\nProject: ainal\nItem: S28\nEvidence: `proto/target/debug/ainal check TMPDIR/p1.ainal` was denied, so a diagnostic finding could only be traced by hand",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "decision": "file",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16). This only files the idea; letting reviewers run a built binary widens the allowlist and still needs Jon's answer in that slice.",
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
