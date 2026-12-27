---
{
  "id": 1410,
  "title": "How should autopilot decide that an owner question is routine and take its recommendation (S2142)?",
  "status": "decided",
  "key": "autopilot.routine-delegation",
  "asked_by": "spec-ahead worker (Claude)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "AskUserQuestion, ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "S2142 (Jon, 2026-12-20, 'Yes'): spec-draft and run questions sat 9 h unanswered because only the outer session answers them. Standing delegation: take the recommendation for routine questions (wording, test shape, check semantics, filing or merging feedback); major calls wait (new dependency, reversing a decided adj record, release/tag/vendor timing, destructive or external actions, project direction, widening an allowlist). The slice names three open design points: how a question is classed, a per-project setting, and the adj record shape. Related: S1759 (ork ai tick guide, done), adj 1322 (feedback.inbox-delegate).",
  "options": [
    {
      "label": "role-tags",
      "summary": "The asking role tags each Owner needed question routine or major against a fixed list in its brief; ork takes the recommendation only for routine, with a per-project setting auto_answer_routine (default off), and files the adj decide with --by 'ork autopilot (standing delegation)', Via 'standing delegation', citing S2142",
      "tradeoffs": "Simple; trusts the asking model's class, so a mis-tagged major question gets answered"
    },
    {
      "label": "key-rules",
      "summary": "ork classes by code: a question is major when its decision key's area or its text matches a fixed list (deps, adj reversal, release, vendor, allowlist, destructive or external words); everything else is routine; same setting and record shape",
      "tradeoffs": "Deterministic and testable; keyword rules miss or over-catch, so some routine questions still wait"
    },
    {
      "label": "both",
      "summary": "A question is routine only when the role tags it routine and the key-rules find no major marker",
      "tradeoffs": "Safest; two places to maintain, and more questions wait than with either alone"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "Answering a major call by mistake is costly and hard to undo; a routine one that waits only costs time, and the code check keeps the rule deterministic."
  },
  "decision": "both",
  "rationale": "Jon 2026-12-27: 'Both checks (Recommended)'",
  "refs": [
    "S2142"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---
