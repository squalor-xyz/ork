---
{
  "id": 851,
  "title": "How does the implementer run the codex probe commands (S671, folded into S670)?",
  "status": "decided",
  "key": "roles.vendor-probe-sandbox",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-02",
  "context": "S670 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "allow-codex-forms",
      "summary": "Allow codex forms: add narrow `Bash(codex exec*)` and `Bash(codex --version*)` entries to this project's implementer permissions for the slice's run, so the implementer runs the probe itself."
    },
    {
      "label": "probe-outside-the-implementer",
      "summary": "Probe outside the implementer: the owner or outer session runs the probe from its shell and saves `testdata/vendors/codex/13-*`. The implementer starts from the saved files and wires the code only."
    },
    {
      "label": "spec-check-flags-it",
      "summary": "Spec check flags it: the spec check rejects any probe step the implementer's allowlist cannot run, and the slice is split into a probe slice and a wiring slice."
    }
  ],
  "recommendation": {
    "label": "probe-outside-the-implementer",
    "reasoning": "the implementer's sandbox already denied `codex --version` once, so a probe run from a shell that can run codex avoids widening the implementer's permissions for one slice."
  },
  "decision": "probe-outside-the-implementer",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): 'just go with your best suggestions ... Don't prompt me except for anything major'; opus/medium review 2026-12-02, medium confidence; adjusted from the ask's recommendation for 852. Probe run outside the implementer; the implementer's allowlist would otherwise need codex exec.",
  "refs": [
    "S670"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
