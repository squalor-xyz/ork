---
{
  "id": 1572,
  "title": "Spec draft of S1832 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1832-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: S1830 already added the settings render fixture; close S1832 or widen it to settings set?\nRoutine: yes\nS1830 (commit f25d0e93d) added the `settings` fixture for `settings show`, `show KEY` and a refused decrease. No fixture renders `settings set`, but `internal/cli/settings_test.go` tests its output.\nOptions:\n1. Close as covered: close S1832 as covered by S1830, with no source change.\n2. Add set steps: extend the `settings` fixture with `settings set` steps (a successful update, the needs-a-flag refusal and a bad VENDOR=N value).\nRecommend: 1 - the title asks for a settings-show fixture, which exists, and the set output already has tests.\nDecision key: scope.s1832-settings-fixture\n\nI read the fixture code but did not see a rendered `settings.txt`. My render run skipped because the socket path under the role's temp directory was too long.",
  "refs": [
    "S1832"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
