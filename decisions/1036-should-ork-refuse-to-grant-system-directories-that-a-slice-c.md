---
{
  "id": 1036,
  "title": "Should ork refuse to grant system directories that a slice cites?",
  "status": "decided",
  "key": "roles.cited-system-paths",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "A slice that only mentions an existing system path now grants it. Landed S1354 cites `/etc/passwd`; a slice like it would give each Claude role `--add-dir /etc`, and a cloud reviewer runs no hook to narrow that. Your global rules ban agent access to system dirs. adj 1029 and adj 1030 do not mention them. The reviewer's suggested list also held `/tmp` and `/var`; refusing those outright would break this slice's own tests, which build their paths under the temp dir.\n\nQuestion: Should ork refuse to grant system directories that a slice cites?\nOptions:\n1. refuse-system: drop cited paths under /etc, /dev, /proc, /sys, /usr, /bin, /sbin, /run, /boot, /root, /System, /Library, and /var or /private outside the temp dir; never grant them or report them missing\n2. keep: grant every existing cited path that adj 1029 and adj 1030 do not refuse\n3. siblings-only: grant only paths under the project root's parent dir\nRecommend: 1 - it matches your system-dir ban, and no reference repo lives in those dirs\nDecision key: roles.cited-system-paths",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-07: Should ork refuse to grant system directories that a slice cites?",
  "refs": [
    "S1487"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---
