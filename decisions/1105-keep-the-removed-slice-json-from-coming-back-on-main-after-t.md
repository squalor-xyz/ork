---
{
  "id": 1105,
  "title": "Keep the removed slice JSON from coming back on main after the owner stages its deletion",
  "status": "decided",
  "key": "landing.modify-delete-resolution",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "Question: Keep the removed slice JSON from coming back on main after the owner stages its deletion\nOptions:\n1. Change the note: say `git rm -q FILE` for the item's own slice JSON, which also removes the working file\n2. Skip re-adding: the landing's post-merge `git add -A` leaves paths the owner removed from the index\n3. Leave as specced: keep the pinned `--cached` wording and accept that the file returns\nRecommend: 1 - smallest change, no new landing logic; do it in a follow-up slice and keep this slice as the spec and reviewer pinned it\nDecision key: landing.modify-delete-resolution",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-09: Keep the removed slice JSON from coming back on main after the owner stages its deletion",
  "refs": [
    "S1640"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---
