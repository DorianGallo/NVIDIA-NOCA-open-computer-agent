---
title: Resource Lifecycles and Cleanup
description: Distinguish host resources, task state, Lite sessions, and the scope of removal commands.
---

A host registry entry, running process, persisted task, and target desktop are separate resources. Inspect the resource you are changing before retrying or removing it.

## Autonomous tasks

```mermaid
stateDiagram-v2
  [*] --> starting
  starting --> running
  running --> awaiting_feedback
  running --> paused
  running --> interrupted
  awaiting_feedback --> running: respond and resume
  paused --> running: resume
  interrupted --> running: resume
  running --> completed
  running --> failed
  running --> stopped
```

This diagram shows principal CLI states, not every runtime transition. Native runtime `planning` normalizes to `starting`, `pausing` to `running`, `awaiting_input` to `awaiting_feedback`, and `succeeded` to `completed`. Inspect both runtime status and CLI state when diagnosing a transition.

One active autonomous task is permitted per sandbox. Paused, interrupted, and awaiting-feedback tasks retain the reservation. Resume with the same ID and no query. Completed, failed, and stopped tasks cannot resume as fresh tasks. `task stop` waits for confirmed stopped state before clearing matching host active tracking.

## Lite sessions

A Lite session has its own identifier and persisted request history. Start, view/send, inspect, and terminate are separate operations. A controller browser session or terminal asynchronous operation has its own identifier and cleanup contract. Terminating a Lite session does not undo target changes.

## Cleanup scope

| Operation | Effect | Retained data/resources |
| --- | --- | --- |
| `task stop` | Stops an autonomous task and clears its matching active reservation after confirmation | Task history and artifacts |
| `task session terminate` | Records the running Lite session's final status | Request history, sandbox, target |
| `sandbox unlink` | Removes target access policy/configuration and associated native relay binding | Sandbox and target files |
| `sandbox destroy` | Removes that sandbox and its filesystem | Registered target and target files |
| `vm remove` | Unlinks associated sandboxes and removes target registration/local trust cleanup | Target machine and files |
| `vm destroy` | Also deletes the instance when it is a managed Multipass target | External BYOVM/local machines are not deleted |
| `gateway stop` | Stops the owned user service | Gateway state is retained for later start |
| `gateway destroy` | Removes all hosted sandboxes across workspaces, local sandbox registry, and gateway state | Pinned binary cache and independently registered targets |

`task destroy` is exposed but unsupported for native and Codex. It is not a task-history cleanup mechanism. Retain artifacts before sandbox destruction. Controller browser profiles, downloads, target files, and prior task effects require their own retention/cleanup decisions.

A failed later cleanup step does not imply earlier changes were rolled back. Inspect operation errors and [Diagnostics](/docs/docs/diagnostics) before retrying. Host registry metadata does not back up a sandbox's task database.
