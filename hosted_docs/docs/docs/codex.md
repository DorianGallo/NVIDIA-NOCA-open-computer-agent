---
id: codex
title: Codex Agent
description: Configure and run Codex sandboxes through NeMoCUA CLI.
---

## Create and link

```bash
nemocua gateway start
nemocua router start --foreground
nemocua sandbox create --codex
nemocua sandbox link <sandbox-name> <vm-name>
```

OpenShell sandboxes with the Codex agent runtime run on the operator machine, use the packaged Codex base image, and write `agent_runtime: codex` to `~/.nemocua/sandboxes.yaml`. Link the sandbox to a target machine before starting Codex tasks.

This runtime is based on the Codex CLI from [openai/codex](https://github.com/openai/codex).

The pinned Codex image is `ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1`. For a private package, use the operator's Docker login or the same `NEMOCUA_REGISTRY_USERNAME` and `NEMOCUA_REGISTRY_TOKEN` flow used for native images. Codex images remain outside the native agent signing-key check. Use `nemocua sandbox create --codex --agent-image <image-reference>` to select a compatible test image. The default Codex tag requires `--codex`, including when selected through a mirror.

## Model alias

The Codex harness reads the model, endpoint, and credentials from `/app/config/config.toml`, which defaults to the `nemocua/general` model alias. Configure that alias before launching Codex tasks.

The packaged Codex config uses the Responses API. Use a provider that supports that API, not just Chat Completions. This example uses OpenAI; replace the model placeholder with a vision-capable model available to your account and compatible with the Codex runtime.

```bash
printf 'OpenAI API key: '
read -r -s OPENAI_API_KEY
printf '\n'
export OPENAI_API_KEY
nemocua router provider create --name openai-prod --type openai --from-existing
nemocua router route add --alias nemocua/general --provider openai-prod --model '<available-vision-model-id>' --timeout 60
```

## Logs

```bash
nemocua task logs <sandbox-name> --task-id <task-id> --limit 100
```

For the Codex agent runtime, task logs read persisted SQLite events. The sandbox log viewer shows the active task, or all persisted task events when idle, with a note identifying the scope. For the full task command surface, see [CUA Task Management](../cua-task-management/index.md).

## Parser flag

Codex rejects `--parser` at creation and parser edits after creation. It also rejects `--lite`, `--base-tag`, and explicit `task start --approve-tools` flags (including `--approve-tools=false`). Codex runs tools without approval prompts by default, within OpenShell policy restrictions.

## Tasks and skills

Codex uses the shared SQLite task store for start/resume, pause, stop, status, list, events, result, context injection, and feedback. Startup waits for the launched process to acknowledge ownership; stop waits for confirmed stopped state. Plan inspection, task destruction, and Lite commands are unsupported. Use `nemocua sandbox tools <sandbox-name>` to inspect the Codex tool catalog.

Upload skills with `nemocua sandbox skill upload <sandbox-name> <skill-directory>`. They are installed under `/app/.codex-home/skills/<name>`; start a new task to load changes. Directory uploads append the source basename to the destination parent.

## OpenShell v0.1.4

The shared model config points at `http://host.openshell.internal:8090/v1`. The host router owns upstream credentials; sandbox policy grants access without an OpenShell provider attachment. The validated default image is Linux ARM64. The derived image adapts the selected runner’s cleanup to positive-PID signals because OpenShell rejects process-group signals; unexpected runner source fails the build.
