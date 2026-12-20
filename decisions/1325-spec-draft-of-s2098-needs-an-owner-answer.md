---
{
  "id": 1325,
  "title": "Spec draft of S2098 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2098-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "The slice text says it will likely be split. This draft covers the whole design.\n\nQuestion: Keep S2098 as one slice, or split it into stage, triage and publish\nOptions:\n1. one-slice: build it all in S2098, so staged entries can be accepted as soon as staging lands\n2. split: stage, then triage and publish as separate slices, each smaller, with entries waiting in the inbox until publish lands\nRecommend: 1 - staging alone would stop filing and leave no way to publish\nDecision key: feedback.staging-split\n\nQuestion: What are the inbox commands called?\nOptions:\n1. feedback-verbs: ork feedback inbox, and ork feedback accept, merge KEY INTO and drop KEY\n2. inbox-group: ork feedback inbox, with accept, merge and drop as subcommands of inbox\n3. top-level: a new ork inbox command with its own accept, merge and drop\nRecommend: 1 - it matches the shape of ork feedback consolidate\nDecision key: feedback.inbox-commands\n\nQuestion: What happens to tool feedback already asked in adj (open or decided \"file\")?\nOptions:\n1. drain: those records stay in adj, a \"file\" answer publishes through the new step, and log entries adj already holds are not staged\n2. import: open tool-feedback asks are copied into the inbox and rejected in adj\nRecommend: 1 - no migration code, and no record is decided or rejected by ork\nDecision key: feedback.asked-entries\n\nQuestion: Do the friction drafts that ork asks in adj also move to the inbox?\nOptions:\n1. keep-adj: friction drafts stay adj questions; a \"file\" answer publishes through the new step\n2. move: friction drafts are staged in the inbox like role entries\nRecommend: 2 - one place for triage and one rule that only the owner accepts\nDecision key: feedback.friction-inbox\n\nQuestion: Where does publish make its commit?\nOptions:\n1. main-checkout: add and commit in the clean main checkout under the filing lock; a rejected push resets ork's own unpushed commit\n2. temp-worktree: add and commit in a throwaway worktree of origin/main, push from there, then fast-forward the main checkout\nRecommend: 2 - a failure or rejected push never needs a reset in the owner's checkout, and other writes cannot enter the commit\nDecision key: feedback.publish-method\n\nQuestion: What does publish do when local main has unpushed commits?\nOptions:\n1. block: keep the item staged and show the reason\n2. push-along: publish and push those commits with the new slice\nRecommend: 1 - accepting one item should not publish other work, and local IDs may clash\nDecision key: feedback.publish-ahead\n\nQuestion: How does ork enforce that only the owner accepts an item?\nOptions:\n1. instruction: the agent guides forbid accept, and ork records who ran it\n2. terminal: accept also refuses unless it runs on an interactive terminal and is confirmed there\nRecommend: 2 - an instruction alone does not stop an agent with an ork allowlist entry\nDecision key: feedback.accept-guard",
  "decision": "one-slice; feedback-verbs (ork feedback inbox, accept, merge KEY INTO, drop KEY); drain existing adj records through the new publish step, no re-staging.",
  "rationale": "Jon chose 'All recommended (Recommended)'.",
  "refs": [
    "S2098"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---
