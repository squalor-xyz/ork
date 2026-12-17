---
{
  "id": 1275,
  "title": "Spec draft of S1139 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1139-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The slice and the decisions I looked up do not say how ork knows which Python regexp a Go regexp was ported from. I did not open the slicer-go or slicer sources, so the two names and line numbers come from the reviewer's evidence alone.\n\nQuestion: How does ork pair a ported Go regexp with its Python source regexp?\nOptions:\n1. name: match variable names after lowercasing and dropping underscores and a trailing \"re\", so blobAtRE pairs with _BLOB_AT; renamed regexps are not compared, and a name found in two Python files is skipped.\n2. cite-comment: compare only Go regexps whose comment names the Python file and line, such as vcs.py:23; precise, but uncommented or stale citations are missed.\n3. comment-then-name: use the cited file and line when the comment has one, and match by name otherwise; widest coverage, with more code and two rules to explain.\nRecommend: 1 - it needs no porting convention and matches the reported case.\nDecision key: brief.regex-port-pairing",
  "decision": "brief.regex-port-pairing = 1, name: match variable names after lowercasing and dropping underscores and a trailing re; renamed regexps are not compared, and a name found in two Python files is skipped.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1139"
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
