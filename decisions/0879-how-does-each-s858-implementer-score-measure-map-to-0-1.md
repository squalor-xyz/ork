---
{
  "id": 879,
  "title": "How does each S858 implementer score measure map to 0..1?",
  "status": "decided",
  "key": "stats.implementer-score-normalisation",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 858 fixed the weights (landed 30, first pass 25, fix rounds 15, fix findings 10, landing fixes 5, exits 5, shape retries 5, time and cost 5) but not how each measure becomes 0..1. The S858 draft (.scratch/spec/S858-*.md, 2026-12-02) needs these rules: which runs count as attempts, caps for fix rounds and findings, the time and cost baseline, and what a run that did not land earns.",
  "options": [
    {
      "label": "draft-rules",
      "summary": "An attempt is a committed or stopped run, credited to the model of its first implementer record; fix rounds exclude landing and owner fix rounds; fix rounds capped at 3 and findings at 5 (score 1 - n/cap); time and cost score median-of-same-size divided by the attempt's value, capped at 1; a stopped run still earns the waste measures, so a clean stopped run scores 50",
      "tradeoffs": "Simple and fully written in the spec; a run that never landed can still score up to 50, which may flatter a model that stops cleanly"
    },
    {
      "label": "unlanded-zero",
      "summary": "Same rules, but a run that did not land scores 0 on every measure except no error or lost exits and no shape retries (at most 10)",
      "tradeoffs": "Ranks landing far above everything else; a stopped run caused by a spec or owner pause, not the model, is punished as hard as a model failure"
    },
    {
      "label": "owner-caps",
      "summary": "Draft rules, but the owner sets the fix-round and findings caps and the time and cost baseline",
      "tradeoffs": "Owner control; slice waits on more answers"
    }
  ],
  "recommendation": {
    "label": "draft-rules",
    "reasoning": "The rules are deterministic and documented in the spec; the scorecard shows the raw measures beside the score, so a flattering stopped run stays visible."
  },
  "decision": "draft-rules",
  "rationale": "Standing delegation 2026-11-29: take the recommendation on routine owner questions ('just go with your best suggestions ... Don't prompt me except for anything major'); recorded by Claude in the wave session 2026-12-02.",
  "refs": [
    "S858"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
