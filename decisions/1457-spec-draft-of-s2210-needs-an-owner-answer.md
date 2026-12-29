---
{
  "id": 1457,
  "title": "Spec draft of S2210 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2210-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, ork orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: What are the pin, unpin and re-sync commands?\nOptions:\n1. roles-matrix: `ork roles matrix pin|unpin|resync PROJECT`; re-sync previews the steps and asks [y/N] as copy does (adj 538), with --yes to skip\n2. projects-set: `ork projects set P --matrix-pin on|off` plus `ork roles matrix resync P` with the same preview and question\n3. roles-matrix-no-ask: the commands of option 1, but re-sync writes at once because naming it is the confirmation\nRecommend: 1 - it keeps the three actions together and shows what a re-sync will overwrite\nDecision key: matrix.pin-commands\n\nQuestion: Where does ork store the pin, the last-synced mark and the drift state?\nOptions:\n1. registry: three optional keys on the project in projects.json; an older ork binary refuses a file that holds them, because unknown keys are rejected\n2. state-file: the pin in projects.json, the mark and drift state in a separate file in ork's state directory\nRecommend: 1 - the registry already holds the per-project settings, and status and projects can read the state with no slicer call\nDecision key: matrix.pin-store\n\nQuestion: What does the first sync do when there is no stored mark and the project's matrix differs from ork's?\nOptions:\n1. drifted: write nothing and report drift; the owner re-syncs once to start following\n2. adopt: overwrite it with ork's matrix, treating it as an older copy\n3. adopt-committed: overwrite only when the matrix files are committed, so git keeps the old matrix\nRecommend: 1 - ork cannot tell an old copy from an edit, and you decided it never overwrites an edit\nDecision key: matrix.pin-first-sync\n\nQuestion: Is an edit to a project's own spec check or UI pass rows and rules drift?\nOptions:\n1. not-drift: the mark covers only what comes from ork, so editing the project's own rows keeps it pinned\n2. drift: any matrix edit stops the sync\nRecommend: 1 - those rows belong to the project (adj 537)\nDecision key: matrix.pin-own-rows-drift\n\nQuestion: What does a launch do when the sync is skipped or fails (spec draft or landing running, slicer error)?\nOptions:\n1. proceed: launch with the project's current matrix and say so in the reply\n2. refuse: refuse the launch until the sync succeeds\n3. wait: wait a few seconds for the lock, then refuse\nRecommend: 1 - a busy spec lock should not stop launches, and the next pass or launch syncs\nDecision key: matrix.pin-launch-blocked\n\nQuestion: What does re-sync do when the edit it would overwrite is not committed?\nOptions:\n1. refuse: name the files and ask the owner to commit or discard them first\n2. commit-first: commit the edited matrix, then sync, so git keeps the edit\n3. overwrite: replace it after the confirmation; the edit is lost\nRecommend: 2 - matrix edits are normally left uncommitted, and this loses nothing without adding a manual step\nDecision key: matrix.pin-resync-dirty",
  "decision": "matrix.pin-commands: 1 roles-matrix. matrix.pin-store: 1 registry. matrix.pin-first-sync: 1 drifted. matrix.pin-own-rows-drift: 1 not-drift. matrix.pin-launch-blocked: 1 proceed. matrix.pin-resync-dirty: 2 commit-first.",
  "rationale": "Routine; delegate took the recommendations. They follow Jon's four answers in adj 1455: a local edit is never overwritten without the owner.",
  "refs": [
    "S2210"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---
