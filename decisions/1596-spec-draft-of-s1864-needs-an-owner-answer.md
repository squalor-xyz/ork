---
{
  "id": 1596,
  "title": "Spec draft of S1864 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1864-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "S1819 already does the \"say plainly that none apply\" half of this title (adj 1223). Building the other half would reopen adj 1223, where \"Build C# revert\" was offered and not chosen. If you pick option 1, retiring S1864 with a pointer to S1819 is probably cleaner than running it through a relay. If you pick option 2 or 3, the sections above need a new draft.\n\nQuestion: What should S1864 still do, now that .NET slices already say no revert command applies?\nOptions:\n1. Close as met: keep adj 1223, change nothing, and close S1864 against S1819 and S1807\n2. Add a next step: keep adj 1223 and add one sentence to the .NET text saying that revert claims rest on the implementer's mutation table\n3. Build C# revert: reverse adj 1223 and design a check that copies the project into the temp directory with one file reverted\nRecommend: 1 - the plain statement is already shipped and tested, and a C# revert needs its own design for copying, restoring and running tests inside role sandboxes\nDecision key: brief.dotnet-base-section-2\nadj check brief.dotnet-base-section: decided as adj 1223; proposed key brief.dotnet-base-section-2.",
  "refs": [
    "S1864"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
