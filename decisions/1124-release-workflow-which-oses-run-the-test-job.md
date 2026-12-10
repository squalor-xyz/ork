---
{
  "id": 1124,
  "title": "Release workflow: which OSes run the test job?",
  "status": "decided",
  "key": "ci.release-test-os",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "options": [
    {
      "label": "both",
      "summary": "ubuntu and macOS"
    },
    {
      "label": "ubuntu",
      "summary": "ubuntu only; macOS covered by the nightly"
    }
  ],
  "recommendation": {
    "label": "ubuntu"
  },
  "decision": "ubuntu",
  "rationale": "Session 2026-12-10: the v1.4.0 release run cancelled twice for lack of macOS runners; Jon: 'release without the macOS runners', then chose to move the v1.4.0 tag.",
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---
