---
{
  "id": 1649,
  "title": "Spec draft of S1952 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1952-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should an implementer get pinned release files and their hashes (S1952)?\nBoth grant commands already exist. The report came from ainal. S2116, S2118 and S2132 report related friction with fetch commands.\nOptions:\n1. document-grant: add a guide paragraph on the existing owner grant and on supplying hashes in the spec; no code and no new default permission.\n2. retire: close S1952 as covered by `ork retry --allow` and `ork projects set --allow`, with no change.\n3. check-line-grant: ork allows the exact `bash SCRIPT` Check line for that run when the script is in the base commit; this widens the allowlist and does not help a slice that writes the script.\n4. fetch-command: add an `ork api` command that downloads a URL and prints its sha256; this gives implementer roles network access.\nRecommend: 1 - the grant already works for Claude implementers, and a short note makes it findable without widening any default.\nDecision key: launch.implementer-fetch",
  "refs": [
    "S1952"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
