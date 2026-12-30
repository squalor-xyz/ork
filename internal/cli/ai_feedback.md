# The tool feedback entry

One entry format takes feedback about ork, slicer and adj. Any role, the
orchestrator or the owner can write one. This text is the definition; the ork
docs, slicer and adj refer to ork ai feedback and do not copy it.

## Fields

- tool: the tool the feedback is about (slicer, ork, adj or another name).
- kind: one of the three kinds below.
- proposal: what to change, one line, no pipe character.
- evidence: what was seen, such as a command and its output. Last on a line.
- source: who wrote it, a role name or a person.
- project: the project the source was working in.
- item: the slice or item it came up on (optional).
- run: an ork run id or a spec check (optional).
- date: when it was written, RFC 3339 UTC, as ork's filed_at.
- key: the stable identity of the entry, from the rule below.

## Kinds

- friction: something got in the way or took more steps than it should.
- feature: a capability the tool lacks. ork stages it for the owner, as for any kind.
- deterministic-check: a step done by hand or by a model that a tool should do.

slicer's old kind bug is friction. No other kind exists.

## Key

The key is tool-feedback-SLUG-HASH. SLUG is the tool in lower case, with each
character outside a-z, 0-9 and - turned into - and the ends trimmed. HASH is the
first 8 hex digits of the sha256 of the slug, the kind and the proposal (lower
case, white space folded to one space), joined by a NUL byte. The same entry
in one run or a later one has the same key, so it is staged once.

Example: tool slicer, kind friction, proposal "show prints no date for a note".
Key: tool-feedback-slicer-26996c1a

## Report line

A role ends its report with up to 3 lines, evidence last:

tool feedback: N. ROLE | tool: slicer|ork|NAME | kind: friction|feature|deterministic-check | proposal: TEXT | evidence: TEXT

N counts from 1 and ROLE is the reporting role. Use no pipe character in any
value but evidence. Put no secret in evidence. The line is advisory.

## Where it goes

- ork: stages every entry, from a role's report, from ork feedback (outside a
  run) and from slicer's feedback log (slicer feedback --json), in one feedback
  inbox in ork's state directory. Staging writes to no repository and asks adj
  nothing. ork feedback needs --by NAME, the source, and takes no default.
- The owner triages the inbox: ork feedback accept KEY publishes an entry to its
  registered project as one commit and one push, after a y answer; ork feedback
  merge KEY INTO and ork feedback drop KEY change only the inbox. Accept an
  entry that shows 2 or more runs; an entry with fewer stays in the inbox, though
  the owner may still accept it. A run is a different ork run id, or a spec
  check of a different set of items in a project.
- An entry whose key adj already holds is not staged; its result names the adj
  record.
- slicer (slicer s493) and adj (adjudicate S57): not built yet; each will take
  this entry in its own feedback command.
