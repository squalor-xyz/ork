---
{
  "id": 900,
  "title": "Where does the Claude usage-limit sample come from? (copy grant)",
  "status": "decided",
  "key": "vendor.claude-usage-limit",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S780: adj 899 capture-in-slice found no readable source.",
  "options": [
    {
      "label": "copy-grant",
      "summary": "before start the orchestrator copies the S753/S754 claude candidate into the workspace .scratch without printing it (one-time grant); the implementer redacts it per adj 78, as S378 did for grok"
    },
    {
      "label": "split",
      "summary": "land name-cause now; a follow-up captures the sample from the next limit hit's run record"
    },
    {
      "label": "ork-command",
      "summary": "add an ork command that prints a redacted candidate"
    }
  ],
  "recommendation": {
    "label": "copy-grant",
    "reasoning": "capture-in-slice (adj 899) has no source the implementer can reach; the candidate exists and S378 used the same shape"
  },
  "decision": "copy-grant",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'One-time copy grant (Recommended)'. Copied 2026-12-03 to .scratch/s780-candidates/ (candidates 20261130T172433Z-2131541161, 20261130T172433Z-2494105859, 20261130T172509Z-2835400477; not printed)",
  "supersedes": [
    899
  ],
  "refs": [
    "S780"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    },
    {
      "date": "2026-12-03",
      "event": "supersede",
      "note": "supersedes 899"
    }
  ]
}
---
