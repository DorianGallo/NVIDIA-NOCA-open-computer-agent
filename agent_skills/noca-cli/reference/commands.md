# NOCA Command Reference

## Core

- `noca version` prints the installed CLI version.
- `noca actions` prints the browser, computer, and terminal action catalog and request shapes for lite target services.
- `noca agent-skill install [--agent all|codex|claude|agents] [--dry-run]` installs this skill for local agents.
- `noca agent-skill uninstall [--agent all|codex|claude|agents] [--dry-run]` removes this skill from local agents.

## Gateway

- `noca gateway start` creates or restarts the one NOCA-managed OpenShell `v0.1.4` user service.
- `noca gateway status` shows gateway status and connection information.
- `noca gateway info` shows managed gateway details.
- `noca gateway select <gateway>` accepts only the exact gateway recorded in the managed manifest and restores/selects its registration.
- `noca gateway stop` stops the managed gateway while preserving its registration and data.
- `noca gateway destroy` requires confirmation, deletes every sandbox hosted by the managed gateway across all workspaces, and destroys the gateway while retaining the pinned binary cache.

## Sandboxes

- `noca sandbox create [--codex] [--parser] [--lite] [--base-tag <tag>] [--agent-image <image>]` creates a managed sandbox. `--lite` creates a Lite sandbox on the native agent image; it cannot be combined with `--codex`.
- `noca sandbox list` lists tracked sandboxes, link state, parser state, agent runtime, and image.
- `noca sandbox status <sandbox>` shows parsed sandbox state.
- `noca sandbox info <sandbox>` shows sandbox config and interface mode.
- `noca sandbox edit <sandbox> --parser` enables parser mode for a sandbox.
- `noca sandbox edit <sandbox> --no-parser` disables parser mode for a sandbox.
- `noca sandbox edit` currently applies parser flags only; `--lite` cannot be changed after creation.
- `noca sandbox link <sandbox> <vm>` links a sandbox to a registered VM.
- `noca sandbox unlink <sandbox>` removes a sandbox's VM link.
- `noca sandbox log <sandbox>` opens the interactive log viewer.
- `noca sandbox tools <sandbox>` prints the sandbox tool catalog; for a Lite sandbox it lists every route `task send` accepts.
- `noca sandbox model <sandbox> --list` and `noca sandbox model <sandbox> --set alias=provider/model` are reserved for per-sandbox model overrides and may be unavailable in the current build.
- `noca sandbox destroy <sandbox>` tears down a sandbox pair. Confirm with the user first.

## VMs

- `noca vm create` creates a managed VM.
- `noca vm add` registers an existing VM.
- `noca vm list` lists registered VMs.
- `noca vm services status <vm>` reports active-stage ownership, liveness, and readiness for Computer, Browser, and Terminal services.
- `noca vm services start <vm>` starts or reconciles the active Windows or Linux service bundle without changing its token or TLS files.
- `noca vm services stop <vm>` stops only processes owned by the active Windows or Linux service stage and refuses foreign port listeners.
- `noca vm services restart <vm>` performs the same safe stop followed by start without rotating credentials.
- `noca vm dashboard` opens the VM dashboard.
- `noca vm credentials <vm>` prints connection details for a VM.
- `noca vm tunnel <vm> --local-port <port> [--local-host 127.0.0.1] [--remote-port 6080]` forwards a VM noVNC desktop to localhost.
- `noca vm remove <vm>` removes a VM registry entry. Confirm with the user first.
- `noca vm destroy <vm>` destroys a managed VM. Confirm with the user first.

## Tasks

- `noca task list <sandbox>` lists persisted tasks for a target.
- `noca task start <sandbox> --task-id <id> --query "<goal>"` starts a new persisted task.
- `noca task start <sandbox> --task-id <id>` resumes an existing persisted task.
- `noca task status <sandbox> --task-id <id>` checks a task.
- `noca task result <sandbox> --task-id <id>` reads a task result.
- `noca task events <sandbox> --task-id <id> [--limit N]` reads persisted task events.
- `noca task logs <sandbox> --task-id <id> [--limit N]` prints raw task logs.
- `noca task inject <sandbox> --task-id <id> --message "<correction>"` injects a user correction and triggers replanning.
- `noca task respond <sandbox> --task-id <id> --request-id <id> --message "<answer>"` answers a feedback request.
- `noca task feedback list <sandbox> --task-id <id>` lists feedback requests for a task.
- `noca task feedback show <sandbox> --task-id <id> --request-id <id>` shows one feedback request.
- `noca task plan list <sandbox> --task-id <id>` lists plan versions for a task.
- `noca task plan show <sandbox> --task-id <id> --latest` shows the latest plan.
- `noca task plan show <sandbox> --task-id <id> --version <version>` shows one plan version.
- `noca task session start <sandbox> [--session-id <id>] [--force]` starts a Lite session. This requires a linked Lite sandbox. Only one session runs at a time: without `--force` the start fails while a session is running; `--force` ends the running session as interrupted and starts the new one.
- `noca task session status <sandbox> [--session-id <id>] [--limit <n>]` shows the running (or given, or latest) Lite session with its request and error counts and recent requests (default 20).
- `noca task session terminate <sandbox> [--status succeeded|failed|interrupted]` terminates the running Lite session. The default status is `succeeded`.
- `noca task view <sandbox>` captures a screenshot through the linked VM computer service, saves the PNG in the sandbox, and returns it with its `state_id`. This requires a linked Lite sandbox and a running Lite session.
- `noca task send <sandbox> --service <computer|browser|terminal> --method <GET|POST|DELETE> --path <service-path> [--json '<body>'] [--param key=value]... [--timeout <seconds>]` sends one Lite service request. This requires a linked Lite sandbox and a running Lite session. `--path` must be a route listed by `noca sandbox tools <sandbox>`; HTTP error statuses are returned in `status_code` and `body`, not as command errors.
- `noca task pause <sandbox> --task-id <id>` pauses a task cooperatively. Confirm with the user first.
- `noca task stop <sandbox> --task-id <id>` stops a task. Confirm with the user first.
- `noca task destroy <sandbox> --task-id <id>` deletes task state. Confirm with the user first.

## Lite Service Endpoints

Lite sandboxes talk to the linked VM services through the policy allowlist for ports 8000, 8001, and 8002. Start the session first with `noca task session start <sandbox>`. `noca sandbox tools <sandbox>` is the authoritative list of allowed routes; any other path fails with `unknown_route`. Path parameters such as `<operation_id>` accept 1–128 letters, digits, `_`, `.`, `:`, or `-`. Put query parameters in `--param`; paths containing `?`, `#`, `%`, `\`, `//`, or `.`/`..` segments fail with `invalid_path`. Use `noca actions` for request shapes.

Errors appear as `noca-agent: <code>: <message>`. If the CLI reports `noca-agent: no_running_session`, run `noca task session start <sandbox>`. If it reports that the sandbox's noca-agent image does not support Lite mode, or the sandbox is listed with agent `noca (recreate required)`, recreate the sandbox with `noca sandbox create --lite`.

### Computer service

- Service: `computer`; VM service port: usually `8000`.
- Screenshot and `state_id`: `noca task view <sandbox>`
- Click: `noca task send <sandbox> --service computer --method POST --path /mouse/click --json '{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":120,"y":48}}}'`
- Scroll: `noca task send <sandbox> --service computer --method POST --path /mouse/scroll --json '{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":400,"y":300}},"direction":"down","amount":3}'`
- Type text: `noca task send <sandbox> --service computer --method POST --path /keyboard/type --json '{"state_id":"<state_id>","target":{"focused":true},"text":"hello world"}'`
- Press key: `noca task send <sandbox> --service computer --method POST --path /keyboard/keyPress --json '{"state_id":"<state_id>","target":{"focused":true},"key":"enter"}'`
- Hotkey: `noca task send <sandbox> --service computer --method POST --path /keyboard/hotkey --json '{"state_id":"<state_id>","target":{"focused":true},"keys":["ctrl","c"]}'`
- Batch: `noca task send <sandbox> --service computer --method POST --path /actions --json '{"state_id":"<state_id>","actions":[{"action":"click","target":{"point":{"space":"capture_px","x":30,"y":14}}}]}'` (up to 20 actions)
- Accessibility snapshot: `noca task send <sandbox> --service computer --method POST --path /accessibility/snapshot --json '{"scope":{"type":"active_window"},"view":"actionable","retain":true}'` returns element `ref`s for `{"ref":"<ref>"}` targets.

Actions require the `state_id` of an observed screenshot; capture a fresh one with `noca task view` after UI-changing actions. The computer service health routes are `GET /health/live` and `GET /health/ready`.

### Browser service

- Service: `browser`; VM service port: usually `8001`.
- Initiate: `noca task send <sandbox> --service browser --method POST --path /session/initiate --json '{"browser_args":["--enable-clipboard-read","--enable-clipboard-write"]}'`
- Navigate: `noca task send <sandbox> --service browser --method POST --path /navigation/go_to_url --json '{"session_id":"<session_id>","url":"https://example.com"}'`
- Current state: `noca task send <sandbox> --service browser --method POST --path /state/get_current_state --json '{"session_id":"<session_id>"}'`
- Page content: `noca task send <sandbox> --service browser --method POST --path /state/get_page_content --json '{"session_id":"<session_id>"}'`
- Click element: `noca task send <sandbox> --service browser --method POST --path /interaction/click_element --json '{"session_id":"<session_id>","index":7}'`
- Input text: `noca task send <sandbox> --service browser --method POST --path /interaction/input_text --json '{"session_id":"<session_id>","index":7,"text":"hello"}'`
- Cleanup: `noca task send <sandbox> --service browser --method POST --path /session/cleanup --json '{"session_id":"<session_id>"}'`

Most browser endpoints require the `session_id` returned by `/session/initiate`. For content smoke tests, prefer a normal HTTP page. `data:` URLs may navigate successfully but return an empty DOM tree from `get_page_content` in some service builds.

### Terminal service

- Service: `terminal`; VM service port: usually `8002`.
- Working directory: `noca task send <sandbox> --service terminal --method GET --path /command/working-directory`
- Set working directory: `noca task send <sandbox> --service terminal --method POST --path /command/working-directory --param path=/tmp/project`
- Execute command: `noca task send <sandbox> --service terminal --method POST --path /command/execute --json '{"command":"printf lite-ok","timeout":30}'`
- Execute async: `noca task send <sandbox> --service terminal --method POST --path /command/execute-async --json '{"command":"sleep 5 && printf done","timeout":30}'`
- Operation status: `noca task send <sandbox> --service terminal --method GET --path /operation/<operation_id>`
- Cancel operation: `noca task send <sandbox> --service terminal --method DELETE --path /operation/<operation_id>`
- Read file: `noca task send <sandbox> --service terminal --method POST --path /file/read --json '{"path":"config.json","encoding":"utf-8"}'`
- Write file: `noca task send <sandbox> --service terminal --method POST --path /file/write --json '{"path":"config.json","content":"...","encoding":"utf-8"}'`

## Router

- `noca router start [--foreground]` starts the model router.
- `noca router stop` stops the model router.
- `noca router status` shows router status.
- `noca router route add --alias <alias> --provider <provider> --model <model> [--capability chat|parser] [--timeout 60]` adds a model alias route.
- `noca router route list` lists configured routes.
- `noca router route remove <alias>` removes a model alias route.
- `noca router provider create --name <name> --type nvidia|nvcf|openai|anthropic|local [--from-existing] [--base-url <url>] [--api-key-env <env>] [--api-key-stdin]` creates a provider. Raw `--api-key` values are no longer accepted.
- `noca router provider list` lists configured providers.
- `noca router provider update <name> [--type <type>] [--base-url <url>] [--api-key-env <env>] [--api-key-stdin]` updates a provider. Stdin keys are process-local, not persisted; a running router restarted by this command inherits the key.
- `noca router provider delete <name>` removes a provider.
- `noca router probe <sandbox>` repairs the owned router policy block and verifies sandbox access to `http://host.openshell.internal:8090/v1`. Port 8090 is fixed; model credentials remain in the router.
