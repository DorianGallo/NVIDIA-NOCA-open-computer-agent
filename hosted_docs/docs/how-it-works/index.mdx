---
title: How It Works
description: Controllers, agent execution, and CLI orchestration in NeMoCUA.
---

This section is organized around three components: **Controllers**, **Agent**, and **CLI**. This overview defines their responsibilities; use [Architecture](/docs/architecture), [Agent sandboxes](/docs/docs/managed), and [Target machines](/docs/docs/vm-byovm) for the corresponding execution paths.

## Controllers

Controllers run on the target machine and expose the interfaces used to inspect and operate it:

| Controller | Responsibility | HTTPS port |
| --- | --- | --- |
| Computer | Capture desktop state and screenshots; execute mouse, keyboard, and accessibility actions | 8000 |
| Browser | Manage Chrome/Chromium sessions, inspect pages, and execute browser actions through CDP | 8001 |
| Terminal | Execute commands, track asynchronous operations, and read or write target files | 8002 |

The sandbox calls these endpoints directly using a controller token and trusted CA certificate. Linking configures the endpoints, authentication, trust, and sandbox network policy. See [Target machines](/docs/docs/vm-byovm) and [Actions and Tools](/docs/docs/actions).

Commands and configuration use identifiers such as `vm services`, `--service`, `--service-tag`, and `[services]` for these controllers.

## Agent

The native agent runs inside an OpenShell sandbox. A planner turns your request into a typed plan, executors run each step with computer, browser, or terminal tools, and an assessor checks every requirement against evidence before a task is marked done. Task state and events are persisted for inspection, pausing, and recovery. By default, actions that could change the target pause for approval; a task can opt into automatic approval as described in the [Agent overview](/docs/how-it-works/agent#approvals). Codex provides an alternative autonomous runtime.

Dedicated pages cover the [Agent overview](/docs/how-it-works/agent), [Planning and completion](/docs/how-it-works/agent/planning-and-completion), [State and recovery](/docs/how-it-works/agent/state-and-recovery), [Context compaction](/docs/how-it-works/agent/context-compaction), [Limits, retries, and audit](/docs/how-it-works/agent/limits-retries-and-audit), and [Lite mode internals](/docs/how-it-works/agent/lite-mode).

Lite allows **local coding agents** to interpret observations and choose actions. The Lite sandbox executes their explicit controller requests and records session history. See [Agent sandboxes](/docs/docs/managed), [Tasks](/docs/cua-task-management), and [Inference](/docs/docs/inference).

## CLI

The `nemocua` CLI runs on the operator machine. It provisions controllers, manages OpenShell sandboxes, links targets, configures inference routes, and exposes task controls, logs, and diagnostics. The TUI provides an interactive interface to these workflows.

The operator machine hosts the sandbox; the target hosts the controllers. Both roles can share one machine. See [Architecture](/docs/architecture) for request paths and trust boundaries, and [CLI Reference](/docs/docs/cli-reference) for commands and options.
