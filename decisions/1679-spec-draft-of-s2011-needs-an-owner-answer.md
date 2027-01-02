---
{
  "id": 1679,
  "title": "Spec draft of S2011 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2011-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-02",
  "context": "Question: How should ork treat an adj number written after another project's name, such as \"ork adj 1116\"?\nThis refines adj 1639, which chose to list every absent number as not found and did not take the option to skip qualified numbers.\nOptions:\n1. label: list it as another project's record, do not look it up locally, and leave it out of the diff checks\n2. skip: drop it from every section and check without a line\n3. close: keep today's behaviour under adj 1639 and close S2011 as covered by S1937, accepting that a colliding number shows the local record\nRecommend: 1 - the reader sees what was cited, and an unrelated local record is never shown for it\nDecision key: spec.cited-foreign-record\n\nQuestion: Which words before \"adj N\" count as another project's name?\nRoutine: yes\nOptions:\n1. registered: names of registered projects and their feedback_for tool names, other than the current project\n2. fixed-list: a built-in list of sibling tool names such as ork, slicer, adj and agents\nRecommend: 1 - it reuses the lookup that tool feedback already uses and needs no list in code\nDecision key: spec.foreign-project-names",
  "refs": [
    "S2011"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    }
  ]
}
---
