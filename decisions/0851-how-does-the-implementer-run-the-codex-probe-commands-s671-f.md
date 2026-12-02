---
{
  "id": 851,
  "title": "How does the implementer run the codex probe commands (S671, folded into S670)?",
  "status": "open",
  "key": "roles.vendor-probe-sandbox",
  "asked_by": "Jon",
  "created": "2026-12-01",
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
  "refs": [
    "S670"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    }
  ]
}
---
