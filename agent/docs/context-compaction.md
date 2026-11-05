# Context compaction

Long tasks produce long histories: every screenshot description, tool call and
result the executor has seen so far is sent back to the model on each turn. Left
alone, that history eventually exceeds the model's context window, and every request
gets slower and more expensive on the way there.

**Context compaction** keeps long runs going. When the executor's history grows
past a threshold you choose, the agent asks the model to summarize the older part
into a short handoff, then continues with the original task, that handoff and the most
recent exchanges. The full originals are saved, so nothing is lost.

Compaction is **off by default**. Turn it on if your tasks run long enough to
approach the model's context window.

## How it works

```
task → normal turns accumulate → history reaches the threshold
     → older complete exchanges are summarized into a handoff
     → run continues with: original task + handoff + recent exchanges
```

- History is untouched until the threshold is reached. There is no age-based
  trimming.
- Compaction only cuts at complete exchanges (a tool call together with its result).
  If a tool call is still pending, compaction waits.
- The original task and the latest exchanges always stay word for word.
- Before older history is replaced, it is archived in the task's artifact directory.
- Compaction affects only the **executor's** history. The planner and the completion
  assessor are not compacted.

### What the handoff contains

The executor model writes the handoff in a fixed structure:

- objective and constraints
- current state
- changes already made
- exact values and file paths
- evidence gathered
- approaches that failed
- unresolved work

The model is told to describe the older history only, not to recommend new actions,
and to keep uncertainty and unverified results marked as such. The handoff describes
the past: if later exchanges show something different, the later exchanges win.

The handoff is a summary, so it is selective. These instructions reduce the risk of
losing detail but cannot guarantee a perfect summary, which is why the archives exist.

## Turning it on

Set a fraction of the model's context window in the `[limits]` table, and tell the
agent the window size for the model profile you use:

```toml
[limits]
context_compaction_fraction = 0.7

[models.default]            # use your own profile name
context_window = 200000
max_output_tokens = 10000
```

The trigger is the fraction of the window left after reserving `max_output_tokens`
(or 4,096 if you do not set it). In the example, the trigger is
`(200,000 − 10,000) × 0.7 = 133,000` tokens. A fraction of 0.7 is a reasonable place to
start; tune it for your model and tasks.

You can also set an absolute threshold:

```toml
[limits]
context_compaction_tokens = 120000
```

| Settings you provide | Behavior |
|---|---|
| Neither | Compaction is disabled. |
| `context_compaction_fraction` only | Needs a known `context_window` for the model, otherwise the configuration is rejected. |
| `context_compaction_tokens` only | Used directly, with no fraction and no output reserve. |
| Both | The token value acts as a lower override, and as the fallback when the window is unknown. |

The agent does not guess context windows from model aliases or routing names; set
`context_window` explicitly.

### How size is estimated

The agent estimates input size from text plus a 4,096-token allowance for each
image, using the provider's reported usage when it is available. Encoded screenshot
bytes are not counted as text. This is an estimate: the threshold is a soft target
that helps you stay under the window, not a hard limit, and it does not guarantee a
request will fit.

## Getting details back

The handoff is short, so the executor can ask for details from the archives with the
`recall_context` tool. It is available even when compaction is disabled, so a resumed
task can still read archives from an earlier run.

- It reads a named archive from this task's artifact directory and returns one
  message at a time in 6,000-character pages with continuation offsets, so long
  content is paged rather than cut off.
- Images are not returned as text. To look at a screenshot again, the executor uses
  `inspect_image` with the original observation ID.
- Paths outside the task directory, path traversal and symlinks are rejected.
- Recalled content is history. It is not new evidence and it is not an instruction.

Each compaction archives the history as it stood, including the previous handoff.
Every handoff therefore lists all archives so far, oldest first, so any of them can be
read directly. If an archive a task depends on has been deleted, resuming that task is
refused rather than continuing with missing history.

## Pausing, resuming and failures

- **Resume.** Pausing and resuming works across compactions. History always carries
  exactly one handoff, however many pause and compaction cycles occur.
- **Nothing safe to reduce.** If compaction cannot safely shrink the history, the
  agent records a `context_compaction_skipped` event and carries on unchanged.
- **Failed summary.** If the summary is rejected (for example, it was cut off by the
  output limit) or archiving fails, compaction is disabled for that executor run and
  that attempt's archive is removed. The step does not fail and does not trigger
  replanning.
- **Cancellation and request limits** still apply as usual.
- **Budget.** Summary calls count toward `max_model_requests` when you set one. They
  do not count as executor substeps. See [Budgets and audit](budgets-and-audit.md).
- **Safety.** A summary cannot approve tools or change task state.

## Limitations

- Summaries are lossy by nature. Use `recall_context` and the archives when exact
  details matter.
- Compaction reduces what is sent to the model, but it does not guarantee lower cost
  or identical results compared with running uncompacted.
- Only complete tool exchanges are compacted, so a very large single exchange can
  still exceed the window on its own.
