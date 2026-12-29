---
{
  "id": 1450,
  "title": "Spec draft of S2141 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2141-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "adj 1409 deferred this slice. I have not reopened that. The five questions below matter only when you take the slice up. The answers to questions 1, 3 and 5 will add files and tests to the spec.\n\nQuestion: How does a replay round run?\nOptions:\n1. Daemon command: a new ork eval command, with the row as VENDOR:MODEL:EFFORT, runs rounds in the daemon under the local slot cap and approval point, with no run or tracking records.\n2. Test harness: an opt-in go test with flags runs the rounds itself; it is smaller, but bypasses the daemon's slot cap and approval point.\nRecommend: 1 - concurrent results mean little if the replay ignores the slot cap that real runs use.\nDecision key: roles.local-model.replay-runner\n\nQuestion: What does \"gate pass\" mean for a replayed item?\nOptions:\n1. Checks only: the item passes when its recorded check commands pass; no cloud tokens are used.\n2. Cloud gate: the checks run, then a cloud gate judges the diff; closer to a real run, but costs cloud usage and varies between runs.\nRecommend: 1 - it is repeatable and measures the local model alone.\nDecision key: roles.local-model.replay-pass\n\nQuestion: Where does the eval set live?\nOptions:\n1. In the repo: a committed JSON file with base commits, frozen briefs and check commands; the implementer picks the slices under adj 1345.\n2. In ork state: a file built from run records on this host; nothing is added to the repo, but it is not shared and depends on records being kept.\nRecommend: 1 - a frozen set in git stays the same between replays.\nDecision key: roles.local-model.replay-set-source\n\nQuestion: What does the comparison table compare?\nOptions:\n1. Saved baseline: each replay saves its results, and the table can show an earlier saved replay beside the new one.\n2. Single replay: the table shows only this row's results and saves nothing.\n3. Several rows: one command takes two or more rows and shows them side by side.\nRecommend: 1 - it compares a model or setting change without rerunning the old one.\nDecision key: roles.local-model.replay-compare\n\nQuestion: How is the turns column filled, given ork records no turn count today?\nOptions:\n1. Record for claude-local: parse the turn count claude reports and show a dash for other vendors.\n2. Drop the column: the table has no turns until ork records them.\nRecommend: 1 - the current local row is claude-local (adj 1404), and S364 compared turns.\nDecision key: roles.local-model.replay-turns",
  "refs": [
    "S2141"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---
