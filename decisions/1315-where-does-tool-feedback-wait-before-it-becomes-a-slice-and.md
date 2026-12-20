---
{
  "id": 1315,
  "title": "Where does tool feedback wait before it becomes a slice, and who lets it through?",
  "status": "decided",
  "key": "feedback.staging",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "Claude Code chat session, 2026-12-17",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "On 2026-12-16 and 2026-12-17 six slices filed in this checkout from prism and slipstream runs (S2011, S2014-S2018) had the same IDs as different upstream slices. Nothing here published them (push, wake-commit and auto are off for ork), and later pulls fetched without moving main. ork filed anyway (adj 1110). Of 1173 tool-feedback slices, 401 were open and 403 retired. Staging is per PC, so a repeat across PCs is only caught at publish.",
  "options": [
    {
      "label": "stage-owner-accepts",
      "summary": "runs save feedback in ork's state directory with its dedupe key and no slice ID; one inbox groups repeats and the owner accepts, merges or drops each group (dropped keys stay dropped); accepting pulls, adds the slice, commits only that and pushes, and a rejected push is retried with a fresh ID"
    },
    {
      "label": "stage-auto-safe",
      "summary": "the same staging and publish step, but ork publishes the safe kinds itself"
    },
    {
      "label": "file-on-report",
      "summary": "keep filing straight into the target checkout on each report"
    }
  ],
  "recommendation": {
    "label": "stage-owner-accepts",
    "reasoning": "An ID taken only in a step that also pushes cannot sit unpublished and clash, and 401 tool-feedback slices are already open."
  },
  "decision": "stage-owner-accepts",
  "rationale": "Claude proposed the design with the owner accepting each item, and named the changes to adj 410, 413, 1110 and 414. Jon answered on 2026-12-17: 'yes, commit and push, then record the staging design and file it'.",
  "supersedes": [
    410,
    413,
    412,
    414,
    778
  ],
  "narrows": [
    1110,
    414
  ],
  "refs": [
    "S2098",
    "S1644"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    },
    {
      "date": "2026-12-17",
      "event": "supersede",
      "note": "supersedes 410"
    },
    {
      "date": "2026-12-17",
      "event": "supersede",
      "note": "supersedes 413"
    },
    {
      "date": "2026-12-17",
      "event": "narrow",
      "note": "narrows 1110"
    },
    {
      "date": "2026-12-17",
      "event": "narrow",
      "note": "narrows 414"
    },
    {
      "date": "2026-12-20",
      "event": "supersede",
      "note": "supersedes 412"
    },
    {
      "date": "2026-12-20",
      "event": "supersede",
      "note": "supersedes 414"
    },
    {
      "date": "2026-12-20",
      "event": "supersede",
      "note": "supersedes 778"
    }
  ]
}
---
