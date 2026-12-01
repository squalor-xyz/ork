---
{
  "id": 838,
  "title": "How does ork api changed find the base to diff against?",
  "status": "decided",
  "key": "roles.changed-base",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S812 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "main-checkout-branch",
      "summary": "Main checkout branch: the base is the branch the main checkout is on (first entry of `git worktree list --porcelain`), then `git merge-base BASE HEAD`; no flag. This is the same base ork's reviewer sections use (`internal/engine/brief.go:704-733`), and `Bash(ork api *)` needs no change."
    },
    {
      "label": "main-checkout-branch-plus---ba",
      "summary": "Main checkout branch plus --base: as option 1, with an optional `--base REF` that overrides it; this adds a flag to `Bash(ork api *)` and the grant comments in `internal/engine/perm.go:41` and `:176`."
    },
    {
      "label": "brief-names-the-base",
      "summary": "Brief names the base: the command requires `--base SHA` and ork puts the merge base in the reviewer, gate and architect briefs; the brief needs a new section, and the command fails without a base."
    }
  ],
  "recommendation": {
    "label": "main-checkout-branch",
    "reasoning": "one source of truth for the base that matches ork's other reviewer sections, with no new flag to guard."
  },
  "decision": "main-checkout-branch",
  "rationale": "Taken under Jon's standing delegation (take recommendations on routine owner questions), session 8d711f67, 2026-12-01; chose the recommendation.",
  "refs": [
    "S812"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---
