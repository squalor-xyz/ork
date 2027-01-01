---
{
  "id": 1615,
  "title": "Spec draft of S1902 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1902-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How are the child slices linked to the split slice? The title says `slicer add --parent`, but slicer treats every item with a parent as a sliver, and ork then runs it in the parent's worktree.\nOptions:\n1. Discovered-from: ordinary slices linked with `--discovered-from`, each with its own worktree, gate and landing\n2. Parent slivers: keep `--parent`, so the children get the sliver rows, share one worktree and land once\n3. Parent, not sliver: keep `--parent` and change ork and the matrix flags so these children are not slivers, against slicer's definition\nRecommend: 1 - it is the only option that puts the children in the normal queue without redefining slicer's term\nDecision key: slice.autosplit-link\n\nQuestion: What starts an auto-split? This text becomes a new command, and size L slices otherwise still run whole (adj 1475).\nOptions:\n1. Command: `ork autosplit PROJECT ID`, only when asked\n2. Spec check: every Ready size L slice is split automatically, which changes adj 1475\n3. Project setting: the spec check splits size L slices only where a setting is on, off by default\nRecommend: 1 - smallest change, reverses nothing, and an automatic trigger can be added once the proposals prove good\nDecision key: slice.autosplit-trigger\n\nQuestion: Does the owner confirm the proposed child slices before ork files them?\nRoutine: yes\nOptions:\n1. Confirm: show the proposal and file on a yes or `--yes`\n2. File at once: file with no question, as the carve does (adj 396)\nRecommend: 1 - the children are full specs that enter the queue and the parent is retired\nDecision key: slice.autosplit-approval\n\nQuestion: What happens to the size L slice after its children are filed?\nOptions:\n1. Retire: retire it with a reason that names the children, and refuse the split when other items depend on it\n2. Keep as umbrella: leave it open and make it depend on every child, for the owner to close\n3. Untouched: leave it as it is, for the owner to handle\nRecommend: 1 - an open parent would stay in the queue and could be run again on the same work\nDecision key: slice.autosplit-parent",
  "refs": [
    "S1902"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
