---
title: Agent Skills
description: Give local coding agents the instructions needed to automate computer-use tasks through NeMoCUA.
---

The `nemocua-cli` skill teaches a local coding agent to operate NeMoCUA: inspect resources, create and link sandboxes and targets, run autonomous tasks, inspect results, and send Lite computer, browser, and terminal requests. Install it for the agent you use on the operator machine.

The skill supplies workflow instructions. It does not install the CLI, create a sandbox, provision a target, configure inference, or grant additional permissions. Complete [Installation](/docs/quickstart/installation) and [Quickstart](/docs/quickstart) as needed.

## Install

```bash
nemocua agent-skill install --dry-run
nemocua agent-skill install
```

The default target is `all`. Select a single target with `--agent`:

| Target | Command | Installed directory |
| --- | --- | --- |
| Codex | `nemocua agent-skill install --agent codex` | `~/.codex/skills/nemocua-cli` |
| Claude | `nemocua agent-skill install --agent claude` | `~/.claude/skills/nemocua-cli` |
| Generic agents | `nemocua agent-skill install --agent agents` | `~/.agents/skills/nemocua-cli` |

Open an agent session that loads the installed skill. Ask it to use NeMoCUA and identify the intended sandbox or target when more than one is available.

## Select an execution workflow

| Workflow | Local coding agent responsibility | NeMoCUA responsibility |
| --- | --- | --- |
| Autonomous task | Submit the goal, answer questions, inspect results | Run the native or Codex task in a sandbox |
| Lite control | Reason about observations and choose each action | Execute explicit requests against linked target controllers |

Lite allows local coding agents to automate target-machine tasks by choosing and sending each controller request. The local coding agent should discover supported routes with `sandbox tools`, observe before acting, and preserve state and session identifiers. See [Tasks](/docs/cua-task-management) and [Actions and Tools](/docs/docs/actions).

CLI releases also publish `nemocua-cli.tar.gz` and `install-agent-skill.sh`. Retrieve them from the selected GitHub CLI release and verify the matching checksums before use. The embedded `agent-skill install` flow above avoids pending hosted installer URLs. See [Artifact access](/docs/quickstart/access).

## Remove

```bash
nemocua agent-skill uninstall --agent codex --dry-run
nemocua agent-skill uninstall --agent codex
```

Omit `--agent` to remove the skill from all supported locations. Install and uninstall operate on the exact `nemocua-cli` directory for the selected target.

## Skills inside a sandbox

`sandbox skill upload` installs task-specific instructions and resources into a native or Codex sandbox. It does not install the operator's CLI skill. Use it when the sandbox agent needs a domain workflow, then start a separate task to load that skill. See [Upload inputs and skills](/docs/docs/managed#upload-inputs-and-skills).
