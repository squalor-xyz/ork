---
{
  "id": 916,
  "title": "Does the slicer project's implementer allowlist get Bash(ork api *)?",
  "status": "decided",
  "key": "roles.slicer-implementer-ork-api",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "The slicer project's registry list (ork projects show slicer) has no ork api entry, so the S994 Helpers note says the helpers are denied there. The default list has it (adj 816).",
  "options": [
    {
      "label": "add",
      "summary": "ork projects set slicer --allow 'implementer=Bash(ork api *)' (adds to the list; adj 190)"
    },
    {
      "label": "leave",
      "summary": "keep the slicer list as it is"
    }
  ],
  "recommendation": {
    "label": "add",
    "reasoning": "The helpers only read (adj 816)."
  },
  "decision": "add",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04, approving all four permission widenings: \"slicer implementer: ork api, Reviewer: python unittest, Spec check: CLI --help, Reviewer/gate: git check-ignore\".",
  "refs": [
    "S994"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
