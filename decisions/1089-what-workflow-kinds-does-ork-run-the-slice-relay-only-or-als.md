---
{
  "id": 1089,
  "title": "What workflow kinds does ork run: the slice relay only, or also an owner session ork launches?",
  "status": "decided",
  "key": "workflow.model",
  "tags": [
    "workflow",
    "owner-session"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply, 2026-12-08",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Jon asked 2026-12-08 to read and answer agent replies inside ork instead of an outer Claude Code session, with ork spawning, messaging, closing, restarting and resuming agents, if it cuts cloud usage. adj 10 allows one workflow kind (the slice relay) and PROJECT.md non-goals say 'Not an LLM. All model work happens in the launched role sessions.' S802 evidence (2026-11-25 to 12-01): the outer session ran 1663 turns, 407.9M cache-read tokens, 245k per turn.",
  "options": [
    {
      "label": "slice-relay",
      "summary": "One kind, the slice relay (adj 10 as it stands)"
    },
    {
      "label": "relay-plus-owner-session",
      "summary": "The slice relay plus one owner session kind that ork launches for the owner; ork stays not an LLM itself"
    }
  ],
  "recommendation": {
    "label": "relay-plus-owner-session",
    "reasoning": "Limits the change to one session kind; model work still happens only in sessions ork launches."
  },
  "decision": "relay-plus-owner-session",
  "rationale": "Jon, Claude Code session in the main checkout, 2026-12-08, chat reply '1a, 2 yes, 3a, 4a' (2 = yes: amend workflow.model and the 'Not an LLM' non-goal for one owner session kind).",
  "supersedes": [
    10
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    },
    {
      "date": "2026-12-08",
      "event": "supersede",
      "note": "supersedes 10"
    }
  ]
}
---
