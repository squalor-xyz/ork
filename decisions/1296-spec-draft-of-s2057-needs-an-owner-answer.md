---
{
  "id": 1296,
  "title": "Spec draft of S2057 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2057-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: How should a landing get past the autopilot's uncommitted spec drafts on main?\nOptions:\n1. commit-per-draft: the spec-ahead step commits each slice's tracking files right after it applies the draft; the existing landing wait covers the short gap; adj 483 and adj 792 stand\n2. landing-waits: the landing waits while a draft or check is running and the pass commits afterwards; adj 483 stands, but landings can wait for many minutes\n3. landing-commits: the landing commits the autopilot's draft files itself; narrows adj 483, and ork must record which files a draft wrote\nRecommend: 1 - it fixes the cause, keeps landings fast and leaves the earlier landing decisions unchanged.\nDecision key: landing.autopilot-draft-files\n\nQuestion: If ork commits autopilot drafts, does that happen when the project's wake_commit setting is off?\nOptions:\n1. follow-setting: commit drafts only when wake_commit is on; with it off, the landing pauses as today\n2. always: commit drafts for every project the autopilot drafts in, whatever wake_commit says\nRecommend: 1 - a project with wake_commit off has not asked ork to commit tracking files on its own.\nDecision key: landing.autopilot-draft-commit-setting",
  "decision": "landing.autopilot-draft-files = 1, commit-per-draft: the spec-ahead step commits each slice's tracking files right after it applies the draft; adj 483 and 792 stand. landing.autopilot-draft-commit-setting = 1, follow-setting: only when wake_commit is on; with it off, the landing pauses as today.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S2057"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
