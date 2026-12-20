# Review 2026-12-20: local-model concurrency

Owner feedback, pasted 2026-12-20. Kept as written; processing notes and
filed slices follow at the end.

## Context
- Host: Mac Studio M5 Max, 128 GB. vllm-metal serves a local model over the tailnet.
- ork (github.com/Squalor-xyz/ork, Go): daemon that runs slice relays. Per slice: worktree → implementer → project checks → reviewer → gate → owner approval. Each role is its own `claude`, `codex` or `grok` process. Local launchers: `claude-local`, `codex-local`, `grok-local`.
- Basis: a read of the repo on 2026-12-20 plus web research. Nothing was run or measured.
- Rules: read AGENTS.md and CLAUDE.md first. Design choices belong to the owner: file them as adj questions or slices, don't decide them. ork touches slicer and adj only through their CLIs. Don't edit the role matrix.

## Facts from the repo
- `LocalSlotCap = 2` (internal/engine/vendors.go): one pool for all projects and all three local launchers. adj 1008 cut it from 4.
- A local-primary run holds its slot for its whole life: fallback, review and gate rounds, pauses, approval waits (docs/design.md, around lines 662–672).
- adj 1008 (2026-12-05): S1390 and S1362, `claude-local` on qwen3.6-35b-a3b, timed out at Claude Code's 600000 ms after ~50 min each, with 4 local runs sharing the server. Fix chosen: `API_TIMEOUT_MS=1800000` plus cap 2. At that time `claudeEnv` set only TMPDIR and BASH_MAX_OUTPUT_LENGTH.
- S1791 (12-12) and S1898 (12-14): `codex-local` qwen3.6-35b-a3b exited ok with no diff and no report. S1898 attempt 1: 9 min, 55K tokens.
- Matrix local rows: r40, r41, r43. All are implementer, `codex-local`, qwen3.6-35b-a3b, reasoning low, placed after the cloud rows.
- S1933: local fit = size S, at most 3 files, no internal/engine or internal/daemon paths. S1797: a no-output local round becomes an error exit and falls to the next row.

## Recommendations
R1. Measure before changing the cap.
- Log per turn: prompt tokens, cached tokens, time to first token, output tok/s, concurrent local roles.
- Replay at 1, 2, 4 and 8 concurrent. adj 1008 offered "measure-first" and it was not chosen.

R2. Fix prompt-cache reuse (hypothesis for the 50-minute turns).
- Check whether `claude-local` sends a stable prefix. Known causes of misses: Claude Code's per-request attribution hash (`CLAUDE_CODE_ATTRIBUTION_HEADER=0`), tools reordered between turns, and a 20k+ token system prompt.
- Check whether `local-system.md` (internal/daemon/runner.go) replaces or adds to Claude Code's default prompt. Not verified.
- Pass local roles only the tools their allowlist needs.
- Confirm prefix caching is on in vllm-metal for the served model.

R3. Release the local slot when no local role is running.
- Option A (recommended): hold a slot only while a local process runs; re-acquire for a local fix round.
- Option B: keep the lifetime reservation.
- Risk of A: a fix round may queue behind new work. Needs an adj decision; it changes S1405 behaviour.

R4. Make the cap a setting, not a constant. Raise it only if R1 shows turns stay well under the timeout.

R5. Diagnose the `codex-local` no-output stalls.
- Hypothesis: the model prints the tool call as text and the server doesn't parse it.
- Check the server's tool-call parser for this model (vLLM: `--enable-auto-tool-choice --tool-call-parser qwen3_coder`) and which API Codex calls.
- Capture one raw response from a stalled round.

R6. Add local read-only roles (spec check, first-pass review). Keep the gate on cloud. Candidate model: Muse Glimmer 1.5.

R7. After S1933 and S1797 land, consider local first for carved slices, cloud as fallback. Owner's call.

## Conflicts and notable findings
C1. Correction: docs/design.md describes "Local spec check row" trial rows and local spec checks sharing the pool. I earlier said ork has no local spec-check rows. I read the rows, not the rules; check `slicer relay-roles show`.
C2. Served model: setup notes say Qwen3.8-27B; the matrix and adj 1008 say qwen3.6-35b-a3b. If it is already Qwen3.6, the report's "swap worker model" step is done, and its recommended worker is the model that stalled in S1791 and S1898.
C3. The report suggests 8–12 workers from memory math. The only real data from this machine (adj 1008) shows 4 concurrent runs failing. Treat 8–12 as unproven.
C4. The report recommends writing a stdlib dispatcher. ork already is that dispatcher; skip it.
C5. The report says "vllm-metal v0.29+". Muse Glimmer text serving arrived in v0.33.0, so use the latest release.
C6. Glimmer 1.5 numbers differ by source: Terminal-Bench 4.1 34.9 (Meta) vs 34.8 (Artificial Analysis); AA Intelligence Index 34 (Meta blog) vs 31 (dev.to, v5.1); Qwen4 DeepSWE 63.0 vs 61.8.
C7. Glimmer 1.5 speed on M5 Max varies: ~32 tok/s plain MLX, 55.6 per Meta with the DFlash-2 drafter, 75–121 in one community run. oMLX's community benchmark is non-monotonic (45 at 32k context, 124 at 16k), so don't trust it.
C8. Speculative decoding gains fade under batching (+20% at 1 concurrent, ~0% at 8 for Gemma 4 on vllm-metal). At ork's current cap of 2, a drafter still helps, so dense Glimmer 1.5 is more competitive than the report implies. vllm-metal doesn't support Glimmer's drafter; oMLX or llama.cpp would be needed.
C9. One writeup found dense models passing an agent workflow where MoE models failed. That fits the Qwen3.6 stalls, but it is a single small test.

## Sources
- https://vllm.ai/blog/2026-09-22-vllm-metal-v0-28-0
- https://docs.vllm.ai/en/latest/serving/integrations/claude_code/
- https://docs.vllm.ai/projects/vllm-metal/en/latest/supported_models/
- https://research.meta.ai/blog/muse-glimmer-1-5
- https://spicyneuron.substack.com/p/a-mac-studio-for-local-ai-6-months
- https://dev.to/thlandgraf/four-failure-modes-youll-hit-running-a-local-llm-in-a-multi-step-agentic-loop-3kd9

## Processing (2026-12-20)

Verified against the repo by an agent; owner decisions recorded in adj.

- R2 was already done: `local-system.md` replaces Claude Code's default
  prompt (S364, adj 351), and claude-local runs with a reduced tool list
  (adj 352). All local rows are `codex-local`, so claude-local env changes
  affect no running row today.
- R6 is not filed: rule u14 (local models implement only, owner
  2026-12-07) stands.
- Decisions: adj 1341 (slot freed during approval waits and pauses;
  supersedes adj 242), adj 1342 (cap is a setting, default 2), adj 1343
  (pause local rows, diagnose, then trial), adj 1344 (A/B qwen3.6-35b-a3b
  against Muse Glimmer 1.5 on vllm-metal 0.33+, no new serving stack),
  adj 1345 (replay set: micro-task plus about 6 recent local-fit slices).
- Slices: S2136 per-round metrics (R1), S2137 raw stream on a stall (R5),
  S2138 cap setting (R4), S2139 slot release (R3), S2140 served model per
  round, S2141 replay harness.
- codex-local is marked out until the replay can run.
- Owner steps at the Mac: confirm the served model (S364 notes show
  qwen3.8-27b in November) and the vllm-metal version, the tool-call parser
  flags, prefix caching, and whether the `*-local` launchers pass `--model`.
