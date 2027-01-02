---
{
  "id": 1678,
  "title": "Spec draft of S2009 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2009-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-02",
  "context": "Question: May a Claude role run the slice's own Check line in-round when its env values point inside the worktree?\nThis widens the allowlist, but only by the exact line. The command after the env words must already be allowed for that role, and names such as PATH, HOME, GOFLAGS and GIT_* stay refused. Other variables could point at files the implementer wrote, though an implementer allowed to run go test already runs its own code.\nOptions:\n1. admit-in-round: replace NAME=DIR, and also admit the exact env-prefixed Check line in-round, so the implementer can measure a baseline before editing.\n2. ork-row-only: replace NAME=DIR only; ork runs the line after the round and no allowlist changes, so there is no baseline from before the edit.\nRecommend: 1 - it fixes the reported denial, and it extends the exact-line rule of adj 1029 to paths the role can already read and write.\nDecision key: launch.check-line-worktree-env",
  "refs": [
    "S2009"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    }
  ]
}
---
