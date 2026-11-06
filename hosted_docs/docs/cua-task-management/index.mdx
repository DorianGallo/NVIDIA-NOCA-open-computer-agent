---
title: Tasks
description: Run autonomous tasks, answer requests, inspect persisted events, and control Lite sessions.
---

Autonomous tasks run in native or Codex sandboxes. Lite sessions let local coding agents send computer, browser, and terminal requests to the linked target. The local coding agent supplies the reasoning; Lite does not run an autonomous planner. Both require an appropriate [sandbox](/docs/docs/managed) linked to a [target machine](/docs/docs/vm-byovm) before execution.

## Start and resume

```bash
nemocua task start cua-1 --task-id report-1 --query "Find the report and summarize its findings"
nemocua task status cua-1 --task-id report-1
nemocua task result cua-1 --task-id report-1
```

Supply `--query` with an unused task ID to create a task. Omit `--query` to resume an existing resumable task:

```bash
nemocua task start cua-1 --task-id report-1
```

Completed, failed, and stopped tasks cannot resume. Paused, interrupted, or awaiting-feedback tasks continue to reserve the sandbox until resumed or stopped. A second task cannot start while that reservation exists. Start waits for the runtime to acknowledge process ownership; successful launch does not imply task completion.

## Inspect state and results

| Command | Purpose |
| --- | --- |
| `task list <sandbox>` | List persisted tasks |
| `task status <sandbox> --task-id <id>` | Inspect state, errors, and pending approvals |
| `task result <sandbox> --task-id <id>` | Read the saved result |
| `task events <sandbox> --task-id <id> --limit 100` | Inspect structured persisted events |
| `task logs <sandbox> --task-id <id> --limit 100` | Read task log entries |
| `sandbox log <sandbox>` | Open the interactive log viewer |

CLI state names include `starting`, `running`, `awaiting_feedback`, `paused`, `interrupted`, `completed`, `failed`, and `stopped`. Runtime planning is reported as starting, pausing as running, and successful completion as completed. Recheck status after a control request.

## Pause, stop, and provide guidance

```bash
nemocua task pause cua-1 --task-id report-1
nemocua task inject cua-1 --task-id report-1 --message "Use the report in the shared folder"
nemocua task start cua-1 --task-id report-1
nemocua task stop cua-1 --task-id report-1
```

Pause requests a resumable interruption. Inject adds guidance to the task context; it does not answer a pending feedback request. Stop waits for confirmed stopped state before clearing matching host active-task tracking. Stop does not delete persisted task history.

`task plan list`, `task plan show`, and `task destroy` are exposed commands but are unsupported for native and Codex runtimes. Sandbox destruction removes its stored task data.

## Questions and approvals

List and answer requests for information:

```bash
nemocua task feedback list cua-1 --task-id report-1
nemocua task feedback show cua-1 --task-id report-1 --request-id <request-id>
nemocua task respond cua-1 --task-id report-1 --request-id <request-id> --message "Use the signed-in session"
nemocua task start cua-1 --task-id report-1
```

Approval requests appear in `task status`; they are distinct from the input requests listed by `task feedback`. Answer an approval with a decision:

```bash
nemocua task respond cua-1 --task-id report-1 --request-id <request-id> --decision approve
```

Use `deny` to reject it, then resume when appropriate. `--message` and `--decision` are alternative response forms. Native `task start --approve-tools` enables automatic approval of ordinary tools when creating a task. Supplying it on resume does not change the existing task policy. Artifact overwrite still requires explicit approval. Codex rejects the `--approve-tools` option and executes tools under its runtime and sandbox restrictions.

## Logs and recovery

Task events are persisted in the sandbox's SQLite task store. Log commands read snapshots; they do not stream model tokens. The compact viewer can omit payload detail, so use `task events` and `task result` when investigating missing output. The Codex sandbox viewer identifies whether it is showing the active task or persisted events across tasks while idle.

`agent.log` contains process stdout and stderr. It can be empty while a task is progressing because structured events are stored separately. Check the task ID, status, event records, and sandbox instance before concluding that logging failed. If no events were created, inspect startup errors, gateway access, router configuration, and target controller health. See [Diagnostics and Recovery](/docs/docs/diagnostics).

## Lite sessions

A local coding agent starts a Lite session, discovers controller routes, reads observations, and sends the actions needed to complete a task. NeMoCUA executes the requests and records their results.

```bash
nemocua task session start lite-1 --session-id inspect-1
nemocua sandbox tools lite-1
nemocua task view lite-1
nemocua task session status lite-1 --limit 20
nemocua task session terminate lite-1 --status succeeded
```

Omit `--session-id` to generate one. Only one session can run at a time. `--force` marks a running session interrupted before replacing it. Termination accepts `succeeded`, `failed`, or `interrupted`. Session status can inspect the running, most recent, or specified session without a target link; start, view, send, and terminate require a link. Lite sessions persist request records independently of autonomous task history.

### Send a request

Observe the desktop first. Substitute the returned `state_id` in the action:

```bash
nemocua task view lite-1
nemocua task send lite-1 --service computer --method POST --path /mouse/click \
  --json '{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":120,"y":48}}}'
```

Select `computer`, `browser`, or `terminal`; methods are `GET`, `POST`, or `DELETE`. `--timeout` accepts 1–600 seconds and defaults to 60. Supply JSON through `--json` and query parameters through repeatable `--param key=value`.

Only routes in `sandbox tools` are allowed. Paths containing query strings, fragments, percent escapes, backslashes, repeated slashes, or dot segments are rejected. A response contains `status_code`, `headers`, and `body`; an HTTP error can be returned as response data, so inspect the status code as well as the CLI exit status.

Browser session IDs and terminal operation IDs are separate from the Lite session ID. See [Actions and Tools](/docs/docs/actions) for request contracts and examples.
