---
id: lite
title: Lite Mode
description: Lite mode commands, validation rules, and request boundary.
---

## Exposed commands

Lite (Lite) mode lets your local IDE harness do its own reasoning and act on the linked target machine through direct service requests. Each command runs the native agent inside the managed sandbox, which forwards the request to the linked target's computer, browser, or terminal service.

```bash
nemocua sandbox create --lite
nemocua sandbox link <sandbox-name> <vm>
nemocua task session start <sandbox-name> [--session-id <id>] [--force]
nemocua sandbox tools <sandbox-name>
nemocua task view <sandbox-name>
nemocua task send <sandbox-name> --service computer --method POST --path /mouse/click \
  --json '{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":10,"y":20}}}'
nemocua task session status <sandbox-name>
nemocua task session terminate <sandbox-name> [--status succeeded|failed|interrupted]
```

- One Lite session runs at a time; `--force` ends the running session as `interrupted` before starting a new one.
- `task view` captures a screenshot, saves it in the sandbox, and returns it with a `state_id`. Computer actions (`/actions`, `/mouse/*`, `/keyboard/*`) require that `state_id`.
- `task send` returns `status_code`, `headers`, and `body`; HTTP error statuses are data, not command errors. `--timeout` accepts 1–600 seconds (default 60).
- `task session status` shows the session with its request and error counts and recent requests.
- `nemocua actions` describes the request shapes for each service.

## Validation rules

- Lite sandboxes use the native agent image (`ghcr.io/nvidia/nemocua:latest` by default) and its Cosign verification. `--base-tag` and `--agent-image` work with `--lite`; `--lite` cannot be combined with `--codex`.
- Lite mode is a creation-time choice. `sandbox edit --lite` fails without changing the sandbox; create a replacement with `sandbox create --lite`.
- All Lite commands require a sandbox created with `--lite`; all except `task session status` also require a linked target machine.
- `task send --path` must be a route listed by `nemocua sandbox tools <sandbox-name>` for that service and method; other paths fail with `unknown_route`. Put query parameters in `--param key=value`; paths containing `?`, `#`, `%`, `\`, `//`, or `.`/`..` segments fail with `invalid_path`.

## Current boundary

Lite sandboxes created before Lite moved to the native agent appear as `nemocua (recreate required)` in `sandbox list`. Their older runner schema is unsupported; recreate them with `nemocua sandbox create --lite`. For autonomous execution, use the `task start` pattern:

```bash
nemocua task start <sandbox-name> --task-id demo-task --query "open settings"
```
