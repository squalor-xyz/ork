---
{
  "id": 853,
  "title": "How should ork avoid merge conflicts when parallel slices append to the same file?",
  "status": "decided",
  "key": "land.keep-both-insertions",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-02",
  "context": "S716 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "insert-only-resolver",
      "summary": "Insert-only resolver: in the landing merge, keep both sides (branch first) of any file whose conflict hunks all have an empty merge-base section; the post-merge checks catch a result that does not build."
    },
    {
      "label": "resolver-on-listed-paths",
      "summary": "Resolver on listed paths: the same, but only for paths ork lists (for example `docs/*.md` and `*_test.go`); every other file still pauses."
    },
    {
      "label": "sequence-the-slices",
      "summary": "Sequence the slices: wave and plan-parallel treat a shared fixture or list file as an overlap and run the slices one after the other; this needs a slicer change, since slicer owns plan-parallel."
    }
  ],
  "recommendation": {
    "label": "insert-only-resolver",
    "reasoning": "it fixes all the logged cases that are pure appends (about ten), by rule and not by path, with no slicer change and no wait between slices. The Why, Files, Failing tests, Implement and Check above are drafted for this option."
  },
  "decision": "insert-only-resolver",
  "rationale": "Owner chose 'Insert-only resolver (Recommended)' in an interactive question, relay session 2026-12-02.",
  "refs": [
    "S716"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
