---
{
  "id": 1609,
  "title": "Spec draft of S1884 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1884-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Does S1884 still need its own report when S1652 already warns about wide lines on the approval card?\nRoutine: yes\nS1652 is open, specced and has a worktree. Its warning reaches the owner after the UI pass, not the role that runs the render test. If you choose option 1, S1884 should depend on S1652.\nOptions:\n1. harness-too: after S1652 lands, the render test also lists wide lines for the UI pass, using the same rule\n2. close-duplicate: retire S1884 and rely on the S1652 card warning\nRecommend: 1 - the reported gap was the UI pass counting by hand, and the card warning does not reach it\nDecision key: ui.wide-render-harness\n\nQuestion: How should the CLI render test report lines over 80 columns?\nRoutine: yes\nSome existing fixtures are already wide (adj 1532 records a 679-column line in show.txt), so a failing test would break unrelated slices.\nOptions:\n1. log-file: write wide-lines.log in the renders directory and tell the UI pass to read it\n2. test-output: log the lines with t.Logf and add -v to the UI brief's render command\n3. fail-test: fail the render test on any wide line, with an allow list for the known wide fixtures\nRecommend: 1 - it does not depend on go test flags, keeps the card's file list unchanged and blocks nothing\nDecision key: ui.wide-render-report\n\nBlocked command, which I did not retry: `go -C /home/jon/.local/state/ork/spec-checks/a5f7056ce3d12288929e7797d35fe5247d6c491d811f322bea948161c59bc5f1/20ae087d957fe1bd65e90d6fe7364c49fb338ac3431f6714d3327ac5665ebc58/draft/tmp/probe test -run TestProbe .`. The denial read: \"Permission for this tool use was denied. It requires approval, and this session has no approval surface\". It was a probe of whether plain `go test` shows a passing test's output. That stays unverified, and the recommended option does not depend on it. The two probe files are still in the temp directory.",
  "decision": "ui.wide-render-harness: 1 - harness-too\nui.wide-render-report: 1 - log-file",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1884 needs an owner answer",
  "refs": [
    "S1884"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
