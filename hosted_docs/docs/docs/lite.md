---
id: lite
title: Lite Mode
description: Lite mode validation rules and current boundary.
---

## Exposed commands

**[Upcoming]**

Lite mode allows your local IDE harness to act on the linked target machine without an intermediate managed agent sandbox. These actions are not sandboxed and have a broader operating scope. NVIDIA internal LLM policies apply.

```bash
nemocua sandbox create --lite
nemocua task view <sandbox-name>
nemocua task send <sandbox-name> --action "click 10 20"
```

The intended shape is direct access to Lite view/send operations against the linked target machine.

## Validation rules

- `--segment` requires `--lite`.
- Lite and segment modes are creation-time runtime choices. `sandbox edit --lite` and `sandbox edit --segment` fail without changing the sandbox; create a replacement with `sandbox create --lite [--segment]`.

## Current boundary

`nemocua task view` and `nemocua task send` currently return Lite-mode-not-implemented errors after verifying the sandbox record exists. For working execution today, use the `task start` pattern:

```bash
nemocua task start <sandbox-name> --task-id demo-task --query "open settings"
```
