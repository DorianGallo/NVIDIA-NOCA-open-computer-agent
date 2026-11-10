# Executor context compaction

## Flow and scope

Task → accumulate normal exchanges → reach the configured context threshold →
summarize older complete exchanges → continue with original task + factual handoff
+ recent exchanges. History stays unchanged between compactions. Full originals
are archived before replacement.

This changes executor history only. Planner/assessment context selection and
cross-step memory redesign are separate work. The existing Pydantic AI
`ProcessHistory` hook applies the changed history to subsequent requests and
persisted continuation; no new dependency is needed.

## Configuration

Set `[limits] context_compaction_fraction = 0.7` and configure the actual
`models.<profile>.context_window` (or the default model's window). The trigger is
70% of the window after reserving `max_output_tokens`, or 4096 when unspecified.
For example, a 200,000-token window with 10,000 output tokens triggers at 133,000.
70% is a starting policy to validate, not a proven optimum.

`context_compaction_tokens` alone uses the explicit threshold directly, without a
fraction or an implicit output reserve. With both settings supplied, it is a lower
override, or a fallback when the window is unknown or the output reserve leaves no
usable window. A fraction without either a usable known window or a token fallback
is a configuration error. Omit both settings to
disable compaction. Routing aliases are not used to guess context windows.

Input size is estimated from text and a 4096-token allowance per media item,
using recent provider usage plus estimated newly appended content while that usage
still describes the history. A full heuristic estimate is used when no valid usage
is available, including immediately after history replacement.
Encoded screenshot bytes are not counted as text tokens. This heuristic does not
guarantee that a provider request fits; the trigger is a soft optimization target,
not an execution budget or a hard context limit.

## Reduction and summarization

There is no age-based payload removal. Below the trigger, history remains intact.
Above it, choose a complete-exchange boundary that leaves room for a handoff and
recent context. Aim below 65% of the trigger (about 45% of usable context at a
70% trigger), reserving 20% of that target for the summary. If even the original
task and latest exchange cannot fit, preserve the history.

The executor model summarizes the original prefix into a structured continuation
handoff: objective/constraints, current state, completed changes, exact values and
paths, evidence, failed approaches and unresolved work. The summary sees original
outputs, not archive placeholders. The summary explicitly describes the older prefix, not the current UI state; later
verbatim exchanges supersede it. Instructions prohibit new recommendations and
require preserving uncertainty, unresolved candidates, and attempted versus verified
effects. These instructions reduce a risk; they do not guarantee semantic fidelity.
The first task and recent complete exchanges remain verbatim; pending tool calls prevent compaction. Full histories remain in
artifacts. Archive references supplement the handoff rather than replacing facts.

There is no special 2048-token summary cap. The configured model output allowance
still applies. Explicit non-normal finish reasons (including `length`) are rejected;
a provider that omits its finish reason cannot offer this completeness check.
Summaries are inherently selective; raw evidence and originals remain in artifacts.
Summary calls count against an explicit global request budget but not executor
substeps or benchmark predictions. Summaries cannot approve tools or change task state.

When nothing can safely be reduced, emit `context_compaction_skipped` and continue
with unchanged history. A rejected summary or archive failure disables compaction
for that executor run and deletes that attempt's archive, so no unreferenced archive
is left behind. These conditions do not fail the step or trigger replanning.
Cancellation and explicit request limits still propagate normally. They are checked,
and the prediction reserved, before compaction runs, so a compaction that was
summarized, archived and reported is never discarded afterwards.

On resume, the SDK merges the task and the previous handoff into one first request.
Compaction strips stale handoffs from that request, so history always carries
exactly one handoff however many pause/resume and compaction cycles occur. Callers
that continue a compacted history must pass `substeps`, because the count of
earlier predictions can no longer be derived from the compacted messages.

## Historical detail recall

`recall_context` remains available even when compaction is disabled, so resumed
summaries can still retrieve their archived details. It reads a named compaction
archive in this task's artifact directory. It returns one message's text in
6,000-character pages with explicit continuation offsets; this is pagination, not silent loss.
Binary media is omitted from text recall; screenshot inspection continues through
`inspect_image` and the original observation ID. Absolute paths, traversal and
symlinks are rejected. Historical content is not fresh evidence or new instructions.
The archive remains available across executor restarts in the same task workspace.

Each compaction archives the history as it stood, including the previous handoff,
so exact details of older work live only in older archives. Every handoff therefore
carries the whole lineage as `Archive manifest, oldest first: [...]`, extended by each
later compaction, including across pause and resume. Any listed archive can be read
directly, with no need to walk the chain. Step results record the complete lineage in
`archives`, and the store reports any missing archive, so resume refuses a task whose
history depends on a deleted one. Only the harness-written handoff header is parsed;
names in the model-written summary are ignored. Handoffs written before manifests
existed name only their own archive; the lineage is then recovered by following each
archive's own handoff back to the oldest, and the next compaction writes the complete
manifest. Resume also checks this recovered lineage directly, so step results saved
before `archives` was recorded still refuse to continue from a deleted archive.

## Planning and execution context

Planning instructions favor the smallest sufficient plan, meaningful outcome steps,
and expansion only for observed gaps. They distinguish user requirements from
assumptions and optional improvements. Assessment checks selected targets against
the original request and whether later actions invalidated earlier evidence.
These are model instructions, not deterministic guarantees of interpretation.

Hosts can pass `execution_context` to `Orchestrator` to describe capabilities and
restrictions without appending them to the user query. It reaches planning,
execution and assessment, and is bound to the checkpoint configuration on resume.
Omitting it preserves the configuration fingerprint of existing callers.

## Validation

Final local validation: 326 agent tests run, 34 skipped; 30 benchmark adapter tests
passed. Focused tests cover fraction/fallback configuration, unchanged history below
the trigger, complete tool exchanges, original-prefix summarization, archive fidelity,
summary completion checks, failure fallback, accounting, approvals, exact fact recall,
pagination, path restrictions and execution through the real SDK tool path.

The latest selected OSWorld validation passed 10/10 tasks using Opus 5 and a 10%
trigger with a configured 1,000,000-token window and 8,192-token output allowance.
Seven compactions occurred across three tasks; all three passed. The other seven
passed without compaction and do not validate summarization. VM setup retries, a
Wi-Fi interruption and a VS Code retry after malformed planning output followed by
HTTP 503 are included. Earlier failed attempts remain preserved.

This is not a single-pass or isolated compaction comparison: planning instructions
also changed, and the original 36-task baseline includes retries and older harness
revisions. Some tasks used more input tokens and predictions. Compaction remains
opt-in; neither semantic non-regression nor lower billed cost is guaranteed.
The benchmark repository contains `docs/COMPACTION_RESULTS.md` under
`september-2026-osworld-1.0`, with the per-task results and reproduction settings.
