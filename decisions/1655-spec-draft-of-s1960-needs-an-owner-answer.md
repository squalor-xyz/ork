---
{
  "id": 1655,
  "title": "Spec draft of S1960 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1960-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should ork handle a Claude Edit that would drop a trailing space?\nRoutine: yes\nThe title says \"keep\". Option 1 stops the silent loss but does not keep the space by itself. A denial can also hit a deliberate edit, such as old \"a := \" with new \"a := x\", which costs one retry.\nOptions:\n1. deny-with-fix: the hook denies the Edit and says how to retry, like the S1371 extra-tab denial\n2. rewrite-input: the hook appends the space to new_string through updatedInput; this needs a live probe that Claude Code does not drop it again\n3. prompt-only: add a sentence to the Claude role prompts and change no hook\nRecommend: 1 - it is deterministic and follows an existing pattern, without relying on unmeasured Claude Code behavior\nDecision key: launch.edit-trailing-space\n\nQuestion: Which hooked roles get the trailing-space denial?\nRoutine: yes\nThe S1371 extra-tab denial is claude-local only. The cloud hook mostly checks paths (adj 497), but it also denies an unscoped Grep (adj 1470) and an ungranted rg call.\nOptions:\n1. every-hooked-role: claude-local and cloud Claude write roles\n2. local-only: claude-local only, like S1371\nRecommend: 1 - the drop was reproduced on a cloud Claude model, so cloud write roles need the guard too\nDecision key: launch.edit-trailing-space-roles",
  "refs": [
    "S1960"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
