---
title: CUA Task Management
---

# CUA Task Management

Use `nemocua task` to start, inspect, and control computer-use tasks inside a sandbox. Task commands operate on a sandbox target, so create or select a sandbox first, then link it to a target machine before starting work.

## Typical Workflow

Create a sandbox, register or create a target machine, link them, then start a task:

```bash
nemocua sandbox create --codex
nemocua vm add ...
nemocua sandbox link <sandbox> <vm>
nemocua task start <sandbox> --task-id <id> --query "Open the browser and ..."
```

See [VM and BYOVM](../docs/vm-byovm.md) for target-machine setup details. Watch progress with:

```bash
nemocua task status <sandbox> --task-id <id>
nemocua task events <sandbox> --task-id <id> --limit 50
nemocua task logs <sandbox> --task-id <id> --limit 100
```

## Start Or Resume A Task

Use `--query` when starting a new task:

```bash
nemocua task start <sandbox> --task-id <id> --query "Find the latest report and summarize it"
```

Omit `--query` to resume the same task ID:

```bash
nemocua task start <sandbox> --task-id <id>
```

`task start` requires a linked target machine:

```bash
nemocua sandbox link <sandbox> <vm>
```

## Inspect A Task

Check task state, output, events, feedback, and saved plans:

```bash
nemocua task list <sandbox>
nemocua task status <sandbox> --task-id <id>
nemocua task result <sandbox> --task-id <id>
nemocua task events <sandbox> --task-id <id> --limit 50
nemocua task feedback list <sandbox> --task-id <id>
nemocua task feedback show <sandbox> --task-id <id> --request-id <request-id>
nemocua task plan list <sandbox> --task-id <id>
nemocua task plan show <sandbox> --task-id <id> --latest
nemocua task plan show <sandbox> --task-id <id> --version <version>
```

## Control A Task

Pause, stop, inject guidance, respond to feedback, or destroy task state:

```bash
nemocua task pause <sandbox> --task-id <id>
nemocua task stop <sandbox> --task-id <id>
nemocua task inject <sandbox> --task-id <id> --message "Use Browser 1"
nemocua task respond <sandbox> --task-id <id> --request-id <request-id> --message "Proceed"
nemocua task destroy <sandbox> --task-id <id>
```

`stop` and `destroy` clear matching local active-task tracking after the sandbox command succeeds.

## Agent Questions

If the agent needs input, it asks through the feedback mechanism. Answer the request through the feedback surface, then resume the task so execution can continue:

```bash
nemocua task feedback list <sandbox> --task-id <id>
nemocua task feedback show <sandbox> --task-id <id> --request-id <request-id>
nemocua task respond <sandbox> --task-id <id> --request-id <request-id> --message "Use the signed-in browser session"
nemocua task start <sandbox> --task-id <id>
```

## Logs

Read task logs directly or open the interactive sandbox log viewer:

```bash
nemocua task logs <sandbox> --task-id <id> --limit 100
nemocua sandbox log <sandbox>
```

For Codex sandboxes, task and sandbox logs include Codex stdout/stderr paths when the task manifest provides them.

## Sandbox Options

Create a Codex-backed sandbox:

```bash
nemocua sandbox create --codex
```

## Important Behavior

- One active task is allowed per sandbox target.
- A second `task start` is rejected when another task is active on the same target.
- Starting with the same task ID and no `--query` resumes that task.
- Task commands use CLI flags and command output; there is no stdin task message flow.
- Upcoming: `nemocua task view` and `nemocua task send` are exposed lightweight command surfaces, but they are not working task-execution paths.
