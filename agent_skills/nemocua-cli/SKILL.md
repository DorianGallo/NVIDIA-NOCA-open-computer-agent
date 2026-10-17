---
name: nemocua-cli
description: Use when working with the NeMoCUA CLI to create or link computer-use sandboxes and VMs, send tasks, inspect logs, manage the model router, or discover supported Lite actions.
---

# NeMoCUA CLI

Use `nemocua` to manage NeMoCUA computer-use sandboxes, linked VMs, tasks, logs, and routing. Prefer inspecting current state before changing it.

## Workflow

1. Check available resources with `nemocua sandbox list` and `nemocua vm list`.
2. Inspect or control packaged Windows and Linux VM services with `nemocua vm services <status|start|stop|restart> <vm>`. Lifecycle operations preserve service tokens and TLS material and refuse to terminate foreign port owners.
3. For a new computer-use session, create or identify a VM, create a sandbox, then link the sandbox to the VM.
4. Send persisted work with `nemocua task start <sandbox> --task-id <id> --query "<goal>"`.
5. Inspect progress with `nemocua task status <sandbox> --task-id <id>`, `nemocua task logs <sandbox> --task-id <id>`, and `nemocua sandbox log <sandbox>`.
6. Use `nemocua actions` when you need the browser, computer, or terminal action catalog exposed by the target VM services.

## Lite Mode

Lite mode sends direct Lite service requests from a Lite sandbox to the linked VM services on ports 8000, 8001, and 8002. It is useful for browser, desktop, and terminal control without creating a persisted harness task. Each command runs the sandbox's native agent (`lite-*` commands) and prints its JSON `data`; failures appear as `nemocua-agent: <code>: <message>`.

1. Create or identify a VM with ready NeMoCUA services, then create a Lite sandbox with `nemocua sandbox create --lite`.
2. Link the sandbox to the VM with `nemocua sandbox link <sandbox> <vm>`.
3. Check `nemocua sandbox info <sandbox>` and confirm the policy allows the linked VM host on ports 8000, 8001, and 8002.
4. Start a Lite session with `nemocua task session start <sandbox>`. Only one session runs at a time; use `--force` only when replacing an already-running session (it ends as `interrupted`).
5. List the allowed routes with `nemocua sandbox tools <sandbox>`. `task send` rejects any other path (`unknown_route`).
6. Use `nemocua task view <sandbox>` to capture a screenshot and get its `state_id`, and `nemocua task send <sandbox> --service <computer|browser|terminal> --method <GET|POST|DELETE> --path <service-path> [--json '<body>'] [--param key=value]... [--timeout <seconds>]` for explicit service calls. HTTP error statuses come back as data in `status_code` and `body`.
7. Check progress with `nemocua task session status <sandbox>`, which lists recent requests and error counts.
8. End the Lite session with `nemocua task session terminate <sandbox> [--status succeeded|failed|interrupted]`.

Sandboxes listed with agent `nemocua (recreate required)` predate Lite on the native agent; recreate them with `nemocua sandbox create --lite`.

### Computer service

Computer service calls target the VM Computer Interaction service, usually port 8000. Actions act on an observed state: pass the `state_id` from `nemocua task view` (or `GET /screenshot/`, under `data.state.header.state_id`) with every action. Targets are `{"point":{"space":"capture_px","x":120,"y":48}}` (screenshot pixels), `{"focused":true}` for keyboard input, or `{"ref":"<ref>"}` from an accessibility snapshot.

- `GET /screenshot/` captures the desktop; prefer `nemocua task view <sandbox>`, which also saves the PNG in the sandbox.
- `POST /mouse/click` with `{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":120,"y":48}}}` clicks.
- `POST /mouse/scroll` with `{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":400,"y":300}},"direction":"down","amount":3}` scrolls.
- `POST /keyboard/type` with `{"state_id":"<state_id>","target":{"focused":true},"text":"hello world"}` types text.
- `POST /keyboard/keyPress` with `{"state_id":"<state_id>","target":{"focused":true},"key":"enter"}` presses one key.
- `POST /keyboard/hotkey` with `{"state_id":"<state_id>","target":{"focused":true},"keys":["ctrl","c"]}` presses a key chord.
- `POST /actions` with `{"state_id":"<state_id>","actions":[...]}` runs up to 20 actions in one request.
- `POST /accessibility/snapshot` with `{"scope":{"type":"active_window"},"view":"actionable","retain":true}` returns element `ref`s.

Observe again after UI-changing actions; a `state_id` describes one screenshot. Run `nemocua actions` for more request shapes. The computer service health routes are `GET /health/live` and `GET /health/ready`.

### Browser service

Browser service calls target the VM browser automation service, usually port 8001. Most browser endpoints require a `session_id`; create it first.

- `POST /session/initiate` with `{"browser_args":["--enable-clipboard-read","--enable-clipboard-write"]}` creates a browser session and returns `session_id`.
- `POST /navigation/go_to_url` with `{"session_id":"<session_id>","url":"https://example.com"}` navigates.
- `POST /state/get_current_state` with `{"session_id":"<session_id>"}` returns structured page state.
- `POST /state/get_page_content` with `{"session_id":"<session_id>"}` returns page content.
- `POST /interaction/click_element` with `{"session_id":"<session_id>","index":7}` clicks an indexed page element.
- `POST /interaction/input_text` with `{"session_id":"<session_id>","index":7,"text":"hello"}` types into an indexed page element.
- `POST /session/cleanup` with `{"session_id":"<session_id>"}` cleans up the browser session.

For content smoke tests, prefer a normal HTTP page. `data:` URLs may navigate successfully but return an empty DOM tree from `get_page_content` in some service builds.

### Terminal service

Terminal service calls target the VM terminal service, usually port 8002.

- `GET /command/working-directory` reads the current terminal working directory.
- `POST /command/working-directory` with `--param path=/tmp/project` changes the working directory. Put query parameters in `--param`; paths containing `?` are rejected.
- `POST /command/execute` with `{"command":"printf lite-ok","timeout":30}` runs a blocking shell command.
- `POST /command/execute-async` with `{"command":"sleep 5 && printf done","timeout":30}` starts a long operation and returns an `operation_id`.
- `GET /operation/<operation_id>` checks async operation status.
- `DELETE /operation/<operation_id>` cancels an async operation.
- `POST /file/read` with `{"path":"config.json","encoding":"utf-8"}` reads a file.
- `POST /file/write` with `{"path":"config.json","content":"...","encoding":"utf-8"}` writes a file.

For broad Lite smoke tests, verify at least `nemocua task view`, one harmless computer input endpoint with its `state_id`, browser session initiate/navigation/state/content/cleanup, and terminal working-directory/execute/file/async operation round trips.

## Safety

Ask for confirmation before running destructive commands such as `sandbox destroy`, `vm destroy`, `vm remove`, `task stop`, or `task destroy`.

Also confirm `gateway destroy`. It permanently deletes every sandbox hosted by the NeMoCUA-managed gateway across all workspaces, then removes the service, exact registration, and gateway state. The pinned OpenShell binary cache remains.

Do not assume a sandbox is linked. If a task command reports that no VM is linked, run `nemocua sandbox link <sandbox> <vm>` after checking the intended VM.

Do not create multiple active sandboxes for the same VM unless the user explicitly asks for that shape.

## References

- Read `reference/commands.md` for common CLI commands.
- Read `prompts/sandbox-task.md` for a concise task execution workflow.
