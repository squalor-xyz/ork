---
{
  "id": 1528,
  "title": "Spec draft of S1632 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1632-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: What is left of S1632 now that cited paths are granted and ork runs the drift line?\nContext: The S39 command is now run by ork as a Check row (S1206, adj 1309), and cited env-prefixed Check lines are admitted (S1487, adj 1029). The role's own `go run ... --py-src` is still denied, with a hint to run the line word for word, which does not help. Other open items also ask about `SLICER_PY_SRC` (S1850, S1891, S1906, S1918, S1946); I read only some of them and this draft does not cover them.\nOptions:\n1. Fix the hint: change only the denial text so it names \"Check commands ork runs\" and \"Test run:\"; no grant changes.\n2. Retire as covered: close S1632 with no code change, since S1206 and S1487 cover the original report.\n3. Admit in-round: let a Claude role run the exact cited `go run` Check line itself; this reverses the \"no role allowlist change\" part of adj 1309.\nRecommend: 1 - it is a small fix to wrong guidance and keeps adj 1029 and adj 1309 as decided.\nDecision key: autopilot.s1632-draft",
  "refs": [
    "S1632"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
