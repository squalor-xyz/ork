---
{
  "id": 1266,
  "title": "Spec draft of S1123 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1123-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "This widens what a read-only role may run, so it is your call. The script is worktree code that the implementer can edit.\n\nA Check line does not cover this case when the reference source is outside the worktree, because ork does not run a row that names a path outside it (`docs/design.md`, the Check command groups).\n\nQuestion: How should a reviewer be allowed to run a project script such as slicer-go's extract.py?\nOptions:\n1. per-project-script: the owner names script paths in the project settings, and ork admits only `python3 -I -B <worktree>/<script>` with any arguments\n2. reviewer-allow: let `ork projects set --allow reviewer=PATTERN` add any pattern to the read-only list, which is more flexible but can admit writes\n3. no-change: keep the list as it is and retire the slice, so reviewers keep judging extractor output from the source\nRecommend: 1 - it is the narrowest grant that solves the report and puts no project path into ork\nDecision key: launch.reviewer-project-scripts\n\nQuestion: Which roles get the allowed project scripts?\nOptions:\n1. reviewer-gate: the claude and claude-local reviewer and gate, as for `python3 -m unittest` (adj 917)\n2. reviewer-only: only the claude and claude-local reviewer, as the slice title says\nRecommend: 1 - the gate judges the same evidence, and earlier read-only grants of this kind went to both\nDecision key: launch.reviewer-project-scripts-roles",
  "decision": "launch.reviewer-project-scripts = 1, per-project-script: the owner names script paths in the project settings, and ork admits only python3 -I -B <worktree>/<script> with any arguments. launch.reviewer-project-scripts-roles = 1, reviewer-gate: the claude and claude-local reviewer and gate.",
  "rationale": "Owner answer (Jon Robbins, ork session 2026-12-16, chat): \"Yes both\", to allowing Claude reviewer and gate roles the project scripts listed in settings (adj 1266) and Python scripts from their own temp folder (adj 1268).",
  "refs": [
    "S1123"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
