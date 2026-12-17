---
{
  "id": 1110,
  "title": "S1644: when the fast-forward pull before a slice filing cannot run or fails, what does ork do?",
  "status": "superseded",
  "key": "filing.pull-before-file",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "via": "interactive question in the ork wave session, 2026-12-09",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "Owner decision 2026-12-09 (S1644 notes): ork pulls (fast-forward only) in the project's main checkout before it files a slice; renumbering is left to a later slicer renumber. ork files slices in five places, all in the main checkout (proj.Path): tool feedback (internal/engine/toolfeedback.go, FileToolFeedback and FileDecidedToolFeedback), later findings (internal/engine/later.go, FileLater, also run by the daemon wake step), new slices (internal/engine/newslice.go, FileNewSlice) and carve slivers (internal/engine/carve.go, FileSliver). The pull can fail or not apply: the checkout has no upstream or is not on its base branch, main has diverged from origin (local commits not pushed), a dirty file would be overwritten, or the network is down. The S1644 Why lists this as an owner call.",
  "options": [
    {
      "label": "file-anyway",
      "summary": "run git pull --ff-only when the checkout is on its base branch with an upstream; skip it silently otherwise; on a failed pull, file anyway and record the pull error as a warning in the run record (and the wake or auto result)"
    },
    {
      "label": "refuse",
      "summary": "on a failed or skipped pull, do not file; the filing step reports the error and the finding stays in the run record for a retry"
    },
    {
      "label": "push-only",
      "summary": "like file-anyway, but pull only for projects with push on (the registry push switch); other projects are never pulled"
    }
  ],
  "recommendation": {
    "label": "file-anyway",
    "reasoning": "A lost filing costs more than a rare ID clash, which the next push still catches; the skip and warning keep offline and diverged checkouts working."
  },
  "decision": "file-anyway",
  "rationale": "Jon chose 'File anyway (Recommended)' for S1644 on 2026-12-09.",
  "superseded_by": 1324,
  "narrowed_by": [
    {
      "id": 1315,
      "scope": "tool feedback only: it is staged, and a failed pull or push at publish leaves it staged instead of filing it anyway"
    }
  ],
  "refs": [
    "S1644"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    },
    {
      "date": "2026-12-17",
      "event": "narrow",
      "note": "by 1315: tool feedback only: it is staged, and a failed pull or push at publish leaves it staged instead of filing it anyway"
    },
    {
      "date": "2026-12-17",
      "event": "supersede",
      "note": "by 1324"
    }
  ]
}
---
