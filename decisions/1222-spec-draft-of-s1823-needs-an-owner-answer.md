---
{
  "id": 1222,
  "title": "Spec draft of S1823 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1823-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: Which rule groups two open tool-feedback slices of the same tool as likely duplicates?\nOptions:\n1. existing-rules: titles only, using the two rules ork has now (word-set overlap of at least 0.5, or 80% of the shorter title with at least 3 shared words)\n2. looser-title: titles only, at least half of the shorter title's content words shared and at least 3 words\n3. title-and-why: also compare the words of each slice's Why text, which includes the proposal and evidence\n4. model-call: a model proposes the groups and the owner confirms them\nRecommend: 2 - it should catch more than the filing-time match, stays deterministic, and every group is confirmed before anything is written.\nDecision key: feedback.consolidate-match\n\nQuestion: How does the owner confirm the proposed groups?\nOptions:\n1. prompt: the command asks y/N for each group in the terminal and applies each yes\n2. apply-flag: the command only prints, and a second call with a flag naming a keeper applies that group\n3. adj-question: ork files one adj question per group and applies the ones decided yes\nRecommend: 1 - it matches the y/N prompts other ork commands use and needs no stored state.\nDecision key: feedback.consolidate-confirm\n\nNotes on this draft (not questions):\n- Option 3 or 4 of the first question, and option 3 of the second, would need more files and steps than are listed here.\n- The brief limits reading to this checkout, but `AGENTS.md` says to check slicer's roadmap. I ran `slicer find duplicate --json --lean --root /home/jon/code/squalor-xyz/slicer`, and its results showed no command that groups duplicates.\n- One command was blocked: `slicer help`. The denial began \"Permission for this tool use was denied. It requires approval, and this session has no approval surface\" and ended \"What required approval: This command requires approval\". I did not run it again.\n- I ran no tests; this was a read-only draft.",
  "rationale": "Superseded: the draft's question was settled by adj 1226 and 1227, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1823"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "withdraw"
    }
  ]
}
---
