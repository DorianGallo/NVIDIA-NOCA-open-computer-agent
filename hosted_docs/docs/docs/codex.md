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

OpenShell sandboxes with the Codex agent runtime run on the operator machine, use `ghcr.io/nvidia/nemocua:codex-v1`, and write `agent_runtime: codex` to `~/.nemocua/sandboxes.yaml`. Docker must already have access to the image. Link the sandbox to a target machine before starting Codex tasks.

This runtime is based on the Codex CLI from [openai/codex](https://github.com/openai/codex).

## Model alias

The embedded Codex config uses the `nemocua/general` model alias. Configure that alias before launching Codex tasks.

Set `NVIDIA_API_KEY` to a key for your NVIDIA inference provider account:

```bash
export NVIDIA_API_KEY="<your-inference-hub-api-key>"
nemocua router provider create --name nvidia-prod --type nvidia --from-existing
nemocua router route add --alias nemocua/general --provider nvidia-prod --model azure/openai/gpt-5.5 --timeout 60
```

## Logs

```bash
nemocua task logs <sandbox-name> --task-id <task-id> --limit 100
```

For the Codex agent runtime, task and sandbox log commands include the harness log plus the Codex stdout/stderr paths recorded in the task manifest. For the full task command surface, see [CUA Task Management](../cua-task-management/index.md).
