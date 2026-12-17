---
{
  "id": 1273,
  "title": "Spec draft of S1135 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1135-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "The draft above covers only what every option includes: outline on the cited entries themselves. Options 2 and 3 widen it.\n\nQuestion: Which ork api commands may read a slice's cited paths, and how far from a cited file?\nOptions:\n1. outline-only: only outline reads the cited files and directories, as the title asks\n2. outline-sym-refs: outline, sym and refs read the cited files and directories, the same three commands as the refs dir (adj 988)\n3. three-and-file-dir: the same three also read a cited file's directory, as Read, Grep and Glob already do (adj 1243)\nRecommend: 2 - roles get the same three helpers as for reference copies, without widening past what the slice cites\nDecision key: roles.api-outline-cited",
  "decision": "roles.api-outline-cited = 2, outline-sym-refs: outline, sym and refs read the cited files and directories, the same three commands as the refs dir (adj 988).",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16): read-only helpers over paths the roles can already read.",
  "refs": [
    "S1135"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
