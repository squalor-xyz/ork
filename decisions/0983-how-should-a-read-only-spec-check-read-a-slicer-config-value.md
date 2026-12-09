---
{
  "id": 983,
  "title": "How should a read-only spec check read a slicer config value such as changelog_categories?",
  "status": "decided",
  "key": "launch.spec-check-slicer-config",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S983: a spec check of slicer s464 ran 'python3 -m slicer --root /home/jon/code/squalor-xyz/slicer config changelog_categories' to confirm a cited config value and was denied (internal/engine/perm.go, LocalReadOnlyAllowlist, has no slicer config entry). 'slicer config KEY VALUE' and 'slicer config KEY --unset' write .slicer/config.json, so a glob such as Bash(slicer config *) would admit writes that the read-only allowlist cannot refuse. 'Bash(ork api *)' is already on the list and its subcommands are read-only (adj 816).",
  "options": [
    {
      "label": "ork-api-config",
      "summary": "Add a read-only subcommand 'ork api config KEY [--json]' that runs 'slicer config KEY --json --root WORKTREE' with exactly one key and no value or --unset, and prints the value; no allowlist change",
      "tradeoffs": "One small CLI subcommand and tests in internal/cli/api.go; read-only by construction; the role must learn the ork api form (brief or ork api --help)"
    },
    {
      "label": "exact-keys",
      "summary": "Add exact Bash entries for a fixed list of keys, e.g. Bash(slicer config changelog_categories) and its --json form, plus the project HelpCommand prefix form",
      "tradeoffs": "No new code path, but each key is a hand-kept entry, --root forms multiply the list, and other keys stay denied"
    },
    {
      "label": "glob",
      "summary": "Add Bash(slicer config *) to the spec-check allowlist and state the residual write risk",
      "tradeoffs": "Simplest; admits 'slicer config KEY VALUE' and --unset, which write the worktree config, so the spec check is no longer read-only"
    },
    {
      "label": "drop",
      "summary": "Retire S983; spec checks read config values with Read on .slicer/config.json",
      "tradeoffs": "No change, but AGENTS.md forbids roles from opening tracking files, so the check cannot confirm a config value"
    }
  ],
  "recommendation": {
    "label": "ork-api-config",
    "reasoning": "It keeps the spec check read-only without a pattern that admits writes, follows the ork api precedent (adj 816), and covers every key and project."
  },
  "decision": "ork-api-config",
  "rationale": "Owner chose 'Take all five (Recommended)' for adj 982-986 on 2026-12-05 11:02 ET.",
  "refs": [
    "S983",
    "adj 816"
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
