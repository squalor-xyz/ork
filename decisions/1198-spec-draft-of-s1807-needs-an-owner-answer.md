---
{
  "id": 1198,
  "title": "Spec draft of S1807 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1807-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: Which single-test dotnet command and sandbox workaround does the reviewer prompt give?\nOptions:\n1. Filter plus env: `dotnet test --no-build --filter \"FullyQualifiedName~NAME\"` with env settings that turn off the build server and node reuse (for example `DOTNET_CLI_USE_MSBUILD_SERVER=0`, `-nodeReuse:false`), written into the prompt. These settings are unverified against the SocketException (13) cause.\n2. Filter only: give the `--filter` command with no environment workaround, and tell the reviewer to report a sandbox abort as a finding instead of probing.\n3. Brief section: ork writes the ready .NET command into the brief (like `## Base overlays`), and the prompt only points to it.\nRecommend: 1 - it removes the reported abort, but the implementer must confirm the settings fix SocketException (13) in the role sandbox before landing.\nDecision key: roles.dotnet-probe\n\nWhether the env settings in option 1 cure SocketException (13) is not known from this checkout. I found no .NET sandbox evidence in the code, only the reviewer's report quoted in the slice.",
  "rationale": "Superseded: the draft's question was settled by adj 1204, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1807"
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
