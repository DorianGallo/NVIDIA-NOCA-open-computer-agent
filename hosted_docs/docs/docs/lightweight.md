---
id: lightweight
title: Lightweight Mode
description: Lightweight mode validation rules and current boundary.
---

## Exposed commands

**[Upcoming]**

Lightweight mode allows your local IDE harness to act on the linked target machine without an intermediate managed agent sandbox. These actions are not sandboxed and have a broader operating scope. NVIDIA internal LLM policies apply.

```bash
nemocua sandbox create --lightweight
nemocua task view <sandbox-name>
nemocua task send <sandbox-name> --action "click 10 20"
```

The intended shape is direct access to lightweight view/send operations against the linked target machine.

## Validation rules

- `--segment` requires `--lightweight`.
- Lightweight and segment modes are creation-time runtime choices. `sandbox edit --lightweight` and `sandbox edit --segment` fail without changing the sandbox; create a replacement with `sandbox create --lightweight [--segment]`.

## Current boundary

`nemocua task view` and `nemocua task send` currently return lightweight-mode-not-implemented errors after verifying the sandbox record exists. For working execution today, use the `task start` pattern:

```bash
nemocua task start <sandbox-name> --task-id demo-task --query "open settings"
```
