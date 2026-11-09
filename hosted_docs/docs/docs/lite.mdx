---
title: First Lite Session
description: Discover controller routes, observe a target, and inspect a direct request without an autonomous model loop.
---

Lite executes controller requests selected by your local coding agent. That agent interprets observations and chooses actions. Lite does not run an autonomous planner and does not require a NeMoCUA model provider for direct requests.

## Starting state

Install the CLI, prepare [artifact access](/docs/quickstart/access), and start the [gateway](/docs/docs/gateway). Register a target with working controllers using [Target machines](/docs/docs/vm-byovm). Use an unlinked target: a registration can be linked to one sandbox at a time. If reusing the autonomous quickstart target, finish/stop its task and deliberately unlink the previous sandbox first.

Replace `<target-name>` with that registration. This guide uses a new sandbox `docs-lite` and session `docs-inspect-1`.

## Create and discover

```bash
nemocua sandbox create --name docs-lite --lite
nemocua sandbox link docs-lite '<target-name>'
nemocua sandbox info docs-lite
nemocua sandbox tools docs-lite
```

Confirm the link and inspect the deployed route catalog. Native/Lite image access and signature verification are required even though Lite does not need a reasoning model route.

## Start and observe

```bash
nemocua task session start docs-lite --session-id docs-inspect-1
nemocua task view docs-lite
nemocua task session status docs-lite --session-id docs-inspect-1 --limit 20
```

Require a running session and a successful screenshot observation. Preserve its `state_id` and geometry before choosing a computer action. Fresh observations are needed after UI changes. Parser bounding boxes, accessibility references, and browser element indices are different forms of target identification.

Only one Lite session can run at once. Reuse it while working. `--force` explicitly interrupts/replaces a running session; it is not needed for normal reuse.

## Send one read-only request

This example reads the target terminal's working directory:

```bash
nemocua task send docs-lite --service terminal --method GET \
  --path /command/working-directory
nemocua task session status docs-lite --session-id docs-inspect-1 --limit 20
```

Inspect the response's `status_code`, `headers`, and `body`, then confirm the request appears in session history. An HTTP failure may be returned as response data even when the CLI process exits successfully.

Computer actions require the current observation ID. Browser operations have a separate browser `session_id`; it is not the Lite session ID. Terminal asynchronous execution returns a separate `operation_id`. See [Actions and tools](/docs/docs/actions) for request examples and cleanup.

## End the session

After cleaning up any browser sessions or terminal operations created during your work:

```bash
nemocua task session terminate docs-lite --status succeeded
nemocua task session status docs-lite --session-id docs-inspect-1
```

Inspect its final state. Termination records the result and retains request history. It does not delete the sandbox, undo target actions, or substitute for controller-specific cleanup. Use `failed` or `interrupted` when those describe the actual outcome.

When the demo sandbox is no longer needed, retain required observations/history and run `nemocua sandbox destroy docs-lite`. The target remains registered and running. See [Cleanup boundaries](/docs/docs/lifecycles#cleanup-scope).
