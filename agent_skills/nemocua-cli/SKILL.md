---
name: nemocua-cli
description: Use when working with the NeMoCUA CLI to create or link computer-use sandboxes and VMs, send tasks, inspect logs, manage the model router, or discover supported lightweight actions.
---

# NeMoCUA CLI

Use `nemocua` to manage NeMoCUA computer-use sandboxes, linked VMs, tasks, logs, and routing. Prefer inspecting current state before changing it.

## Workflow

1. Check available resources with `nemocua sandbox list` and `nemocua vm list`.
2. For a new computer-use session, create or identify a VM, create a sandbox, then link the sandbox to the VM.
3. Send persisted work with `nemocua task start <sandbox> --task-id <id> --query "<goal>"`.
4. Inspect progress with `nemocua task status <sandbox> --task-id <id>`, `nemocua task logs <sandbox> --task-id <id>`, and `nemocua sandbox log <sandbox>`.
5. Use `nemocua actions` when you need the browser, computer, or terminal action catalog exposed by the target VM services.

## Lightweight Mode

Lightweight mode sends direct Lite service requests from a lightweight sandbox to the linked VM services on ports 8000, 8001, and 8002. It is useful for browser, desktop, and terminal control without creating a persisted harness task.

1. Create or identify a VM with ready NeMoCUA services, then create a lightweight sandbox with `nemocua sandbox create --lightweight`.
2. Link the sandbox to the VM with `nemocua sandbox link <sandbox> <vm>`.
3. Check `nemocua sandbox info <sandbox>` and confirm the policy allows the linked VM host on ports 8000, 8001, and 8002.
4. Start a Lite session with `nemocua task session start <sandbox>`. Use `--force` only when replacing an already-running session.
5. Use `nemocua task view <sandbox>` for a screenshot shortcut, or `nemocua task send <sandbox> --service <computer|browser|terminal> --method <HTTP_METHOD> --path <service-path> [--json '<body>'] [--param key=value]...` for explicit service calls.
6. End the Lite session with `nemocua task session terminate <sandbox> [--status success|failed|interrupted] [--cleanup-policy preserve|reset|destroy]`.

If the installed CLI does not expose `nemocua task session`, use the sandbox runner fallback:
`$HOME/.nemocua/openshell/v0.0.106/<platform>/openshell sandbox exec -n <sandbox> --no-tty --timeout 60 -- python3 /app/run_lite.py start`

Here, `$HOME/.nemocua` is the default NeMoCUA install root; replace `<platform>` with the host platform directory, or use the exact external OpenShell `0.0.106` executable that the cache symlink targets.

### Computer service

Computer service calls target the VM desktop service, usually port 8000.

- `GET /screenshot/` captures the desktop and returns a screenshot payload plus parsed UI details when available.
- `POST /mouse/clickElement` with `{"element_index":12}` clicks a parsed UI element from the screenshot result.
- `POST /mouse/doubleClickElement` with `{"element_index":12}` double-clicks a parsed UI element.
- `POST /mouse/drag` with `{"start_x":100,"start_y":100,"end_x":500,"end_y":300,"duration":0.5}` drags by coordinates.
- `POST /keyboard/type` with `{"text":"hello world"}` types text.
- `POST /keyboard/keyPress` with `{"key":"enter"}` presses one key.
- `POST /keyboard/hotkey` with `{"keys":["ctrl","c"]}` presses a key chord.

Always capture `GET /screenshot/` before using element-index actions; indices are only meaningful for the current screenshot state. Do not assume `/health` exists on the computer service; some builds return 404 while screenshot and input endpoints are healthy.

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
- `POST /command/working-directory?path=/tmp/project` changes the working directory.
- `POST /command/execute` with `{"command":"printf lightweight-ok","timeout":30}` runs a blocking shell command.
- `POST /command/execute-async` with `{"command":"sleep 5 && printf done","timeout":30}` starts a long operation and returns an `operation_id`.
- `GET /operation/<operation_id>` checks async operation status.
- `DELETE /operation/<operation_id>` cancels an async operation.
- `POST /file/read` with `{"path":"config.json","encoding":"utf-8"}` reads a file.
- `POST /file/write` with `{"path":"config.json","content":"...","encoding":"utf-8"}` writes a file.

For broad Lite smoke tests, verify at least `computer GET /screenshot/`, one harmless computer input endpoint, browser session initiate/navigation/state/content/cleanup, and terminal working-directory/execute/file/async operation round trips.

## Safety

Ask for confirmation before running destructive commands such as `sandbox destroy`, `vm destroy`, `vm remove`, `task stop`, or `task destroy`.

Also confirm `gateway destroy`. It permanently deletes every sandbox hosted by the NeMoCUA-managed gateway across all workspaces, then removes the service, exact registration, and gateway state. The pinned OpenShell binary cache remains.

Do not assume a sandbox is linked. If a task command reports that no VM is linked, run `nemocua sandbox link <sandbox> <vm>` after checking the intended VM.

Do not create multiple active sandboxes for the same VM unless the user explicitly asks for that shape.

## References

- Read `reference/commands.md` for common CLI commands.
- Read `prompts/sandbox-task.md` for a concise task execution workflow.
