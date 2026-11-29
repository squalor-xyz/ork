---
{
  "id": 701,
  "title": "How is vendor_env protected in --json output and in projects.json?",
  "status": "decided",
  "key": "registry.vendor-env-secrets",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "projects.json is mode 0644; projects list/set/show --json print vendor_env values.",
  "options": [
    {
      "label": "mask-and-0600",
      "summary": "mask values in projects.list/set/show results (keys stay) and write projects.json at 0600"
    },
    {
      "label": "mask-only",
      "summary": "mask the three results; file stays 0644"
    },
    {
      "label": "file-only",
      "summary": "projects.json at 0600; --json still prints values"
    },
    {
      "label": "no-change",
      "summary": "keep values and 0644; doc note"
    }
  ],
  "recommendation": {
    "label": "mask-and-0600",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "mask-and-0600",
  "rationale": "Owner chose 'Mask + 0600' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S192"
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
