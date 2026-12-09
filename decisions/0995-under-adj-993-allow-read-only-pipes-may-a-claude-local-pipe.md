---
{
  "id": 995,
  "title": "Under adj 993 (allow-read-only-pipes), may a claude-local pipe stage that is one bare word not found on PATH (the Help and Spec of ork api outline F --match NoAdj|Help|Spec) count as read-only, so the call is allowed without an owner question?",
  "status": "decided",
  "key": "roles.local-pipe-bare-word",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~13:20 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S1354 respec for adj 993 (decided allow-read-only-pipes, Jon, 2026-12-05). In ork api outline F --match a|b|c the unquoted | is a shell pipe: the shell runs b and c as programs fed by ork's output. If b names a real program (sh, python3, make) the pipe runs it; if it names nothing, the shell prints 'command not found' and nothing else runs. S1348 teaches repeated --match, so the shape should fade. The rest of S1354 (fixed read-only stage set, last stage bounded to the adj 382 Read cap, worktree paths only, no redirects or substitutions) does not depend on this answer.",
  "options": [
    {
      "label": "uppercase-not-on-path",
      "summary": "a stage of one word matching [A-Z][A-Za-z0-9_]* that exec.LookPath does not find counts as read-only; bash builtins and keywords are all lowercase, so none qualifies",
      "tradeoffs": "no wait for the S1106 shape with exported names; the model gets ork's output swallowed and a 'command not found', so it still has to retry; relies on PATH at hook time matching the shell's PATH"
    },
    {
      "label": "any-word-not-on-path",
      "summary": "as above for any [A-Za-z_][A-Za-z0-9_]* word not on PATH and not a bash builtin or keyword from a fixed list in pretool.go",
      "tradeoffs": "also covers unexported names (pipeStages); the builtin list is a new surface to keep right"
    },
    {
      "label": "still-ask",
      "summary": "a bare-word stage is not read-only; the call keeps asking the owner (adj 330) and S1348's brief text is the fix",
      "tradeoffs": "no new surface; the S1106 --match a|b|c shape keeps costing an owner wait until the model follows S1348"
    }
  ],
  "recommendation": {
    "label": "uppercase-not-on-path",
    "reasoning": "It removes the wait for the S1106 calls while no real program can run as a stage; a lowercase word could be a builtin or a script on PATH."
  },
  "decision": "uppercase-not-on-path",
  "rationale": "Routine owner question; Jon's wave-tick instruction: 'take the recommendation on routine owner questions'.",
  "refs": [
    "S1354",
    "S1348",
    "adj-993"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---
