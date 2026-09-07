# NeMoCUA Command Reference

## Core

- `nemocua version` prints the installed CLI version.
- `nemocua actions` prints the browser, computer, and terminal action catalog for lightweight target services.
- `nemocua agent-skill install [--agent all|codex|claude|agents] [--dry-run]` installs this skill for local agents.
- `nemocua agent-skill uninstall [--agent all|codex|claude|agents] [--dry-run]` removes this skill from local agents.

## Gateway

- `nemocua gateway start` creates or restarts the one NeMoCUA-managed OpenShell `v0.0.106` user service.
- `nemocua gateway status` shows gateway status and connection information.
- `nemocua gateway info` shows managed gateway details.
- `nemocua gateway select <gateway>` accepts only the exact gateway recorded in the managed manifest and restores/selects its registration.
- `nemocua gateway stop` stops the managed gateway while preserving its registration and data.
- `nemocua gateway destroy` requires confirmation, deletes every sandbox hosted by the managed gateway across all workspaces, and destroys the gateway while retaining the pinned binary cache.

## Sandboxes

- `nemocua sandbox create [--codex] [--byovm user@host] [--lightweight] [--segment]` creates a managed sandbox.
- `nemocua sandbox list` lists tracked sandboxes, link state, parser state, agent runtime, and image.
- `nemocua sandbox status <sandbox>` shows parsed sandbox state.
- `nemocua sandbox info <sandbox>` shows sandbox config and interface mode.
- `nemocua sandbox link <sandbox> <vm>` links a sandbox to a registered VM.
- `nemocua sandbox unlink <sandbox>` removes a sandbox's VM link.
- `nemocua sandbox log <sandbox>` opens the interactive log viewer.
- `nemocua sandbox model <sandbox> --list` and `nemocua sandbox model <sandbox> --set alias=provider/model` are reserved for per-sandbox model overrides and may be unavailable in the current build.
- `nemocua sandbox destroy <sandbox>` tears down a sandbox pair. Confirm with the user first.

## VMs

- `nemocua vm create` creates a managed VM.
- `nemocua vm add` registers an existing VM.
- `nemocua vm list` lists registered VMs.
- `nemocua vm dashboard` opens the VM dashboard.
- `nemocua vm credentials <vm>` prints connection details for a VM.
- `nemocua vm tunnel <vm> --local-port <port> [--local-host 127.0.0.1] [--remote-port 6080]` forwards a VM noVNC desktop to localhost.
- `nemocua vm remove <vm>` removes a VM registry entry. Confirm with the user first.
- `nemocua vm destroy <vm>` destroys a managed VM. Confirm with the user first.

## Tasks

- `nemocua task list <sandbox>` lists persisted tasks for a target.
- `nemocua task start <sandbox> --task-id <id> --query "<goal>"` starts a new persisted task.
- `nemocua task start <sandbox> --task-id <id>` resumes an existing persisted task.
- `nemocua task status <sandbox> --task-id <id>` checks a task.
- `nemocua task result <sandbox> --task-id <id>` reads a task result.
- `nemocua task events <sandbox> --task-id <id> [--limit N]` reads persisted task events.
- `nemocua task logs <sandbox> --task-id <id> [--limit N]` prints raw task logs.
- `nemocua task inject <sandbox> --task-id <id> --message "<correction>"` injects a user correction and triggers replanning.
- `nemocua task respond <sandbox> --task-id <id> --request-id <id> --message "<answer>"` answers a feedback request.
- `nemocua task feedback list <sandbox> --task-id <id>` lists feedback requests for a task.
- `nemocua task feedback show <sandbox> --task-id <id> --request-id <id>` shows one feedback request.
- `nemocua task plan list <sandbox> --task-id <id>` lists plan versions for a task.
- `nemocua task plan show <sandbox> --task-id <id> --latest` shows the latest plan.
- `nemocua task plan show <sandbox> --task-id <id> --version <version>` shows one plan version.
- `nemocua task session start <sandbox> [--session-id <id>] [--force]` starts a lightweight Lite session. This requires a lightweight sandbox. Without `--force`, nvlumina rejects the start when a Lite session is already running; `--force` replaces the running session after finalizing it as interrupted.
- `nemocua task session terminate <sandbox> [--status success|failed|interrupted] [--cleanup-policy preserve|reset|destroy]` terminates a lightweight Lite session and finalizes observability artifacts. Defaults are `success` and `preserve`.
- `nemocua task view <sandbox> [--segment]` captures a lightweight screenshot/view through the linked VM computer service. This requires a lightweight sandbox and an active Lite session.
- `nemocua task send <sandbox> --service <computer|browser|terminal> --method <HTTP_METHOD> --path <service-path> [--json '<body>'] [--param key=value]...` sends one Lite service request. This requires a lightweight sandbox and an active Lite session.
- `nemocua task pause <sandbox> --task-id <id>` pauses a task cooperatively. Confirm with the user first.
- `nemocua task stop <sandbox> --task-id <id>` stops a task. Confirm with the user first.
- `nemocua task destroy <sandbox> --task-id <id>` deletes task state. Confirm with the user first.

## Lightweight Service Endpoints

Lightweight sandboxes talk to the linked VM services through the policy allowlist for ports 8000, 8001, and 8002. Start the session first with `nemocua task session start <sandbox>`, then use `nemocua actions` for the installed action catalog and prefer the explicit `task send` request shape below.

If the CLI reports `Lite session manifest not found at /app/.nemocua_lite/session.json`, run `nemocua task session start <sandbox>`. If the installed CLI does not expose `task session`, use `$HOME/.nemocua/openshell/<version>/<platform>/openshell sandbox exec -n <sandbox> --no-tty --timeout 60 -- python3 /app/run_lite.py start`.

### Computer service

- Service: `computer`; VM service port: usually `8000`.
- Screenshot: `nemocua task send <sandbox> --service computer --method GET --path /screenshot/`
- Click element: `nemocua task send <sandbox> --service computer --method POST --path /mouse/clickElement --json '{"element_index":12}'`
- Double-click element: `nemocua task send <sandbox> --service computer --method POST --path /mouse/doubleClickElement --json '{"element_index":12}'`
- Type text: `nemocua task send <sandbox> --service computer --method POST --path /keyboard/type --json '{"text":"hello world"}'`
- Press key: `nemocua task send <sandbox> --service computer --method POST --path /keyboard/keyPress --json '{"key":"enter"}'`
- Hotkey: `nemocua task send <sandbox> --service computer --method POST --path /keyboard/hotkey --json '{"keys":["ctrl","c"]}'`
- Drag: `nemocua task send <sandbox> --service computer --method POST --path /mouse/drag --json '{"start_x":100,"start_y":100,"end_x":500,"end_y":300,"duration":0.5}'`

Capture a fresh screenshot before using element indices. Do not assume `/health` exists on the computer service; some builds return 404 while screenshot and input endpoints are healthy.

### Browser service

- Service: `browser`; VM service port: usually `8001`.
- Initiate: `nemocua task send <sandbox> --service browser --method POST --path /session/initiate --json '{"browser_args":["--enable-clipboard-read","--enable-clipboard-write"]}'`
- Navigate: `nemocua task send <sandbox> --service browser --method POST --path /navigation/go_to_url --json '{"session_id":"<session_id>","url":"https://example.com"}'`
- Current state: `nemocua task send <sandbox> --service browser --method POST --path /state/get_current_state --json '{"session_id":"<session_id>"}'`
- Page content: `nemocua task send <sandbox> --service browser --method POST --path /state/get_page_content --json '{"session_id":"<session_id>"}'`
- Click element: `nemocua task send <sandbox> --service browser --method POST --path /interaction/click_element --json '{"session_id":"<session_id>","index":7}'`
- Input text: `nemocua task send <sandbox> --service browser --method POST --path /interaction/input_text --json '{"session_id":"<session_id>","index":7,"text":"hello"}'`
- Cleanup: `nemocua task send <sandbox> --service browser --method POST --path /session/cleanup --json '{"session_id":"<session_id>"}'`

Most browser endpoints require the `session_id` returned by `/session/initiate`. For content smoke tests, prefer a normal HTTP page. `data:` URLs may navigate successfully but return an empty DOM tree from `get_page_content` in some service builds.

### Terminal service

- Service: `terminal`; VM service port: usually `8002`.
- Working directory: `nemocua task send <sandbox> --service terminal --method GET --path /command/working-directory`
- Set working directory: `nemocua task send <sandbox> --service terminal --method POST --path /command/working-directory --param path=/tmp/project`
- Execute command: `nemocua task send <sandbox> --service terminal --method POST --path /command/execute --json '{"command":"printf lightweight-ok","timeout":30}'`
- Execute async: `nemocua task send <sandbox> --service terminal --method POST --path /command/execute-async --json '{"command":"sleep 5 && printf done","timeout":30}'`
- Operation status: `nemocua task send <sandbox> --service terminal --method GET --path /operation/<operation_id>`
- Cancel operation: `nemocua task send <sandbox> --service terminal --method DELETE --path /operation/<operation_id>`
- Read file: `nemocua task send <sandbox> --service terminal --method POST --path /file/read --json '{"path":"config.json","encoding":"utf-8"}'`
- Write file: `nemocua task send <sandbox> --service terminal --method POST --path /file/write --json '{"path":"config.json","content":"...","encoding":"utf-8"}'`

## Router

- `nemocua router start [--foreground]` starts the model router.
- `nemocua router stop` stops the model router.
- `nemocua router status` shows router status.
- `nemocua router route add --alias <alias> --provider <provider> --model <model> [--capability chat|parser] [--timeout 60]` adds a model alias route.
- `nemocua router route list` lists configured routes.
- `nemocua router route remove <alias>` removes a model alias route.
- `nemocua router provider create --name <name> --type nvidia|nvcf|openai|anthropic|local [--from-existing] [--base-url <url>] [--api-key-env <env>] [--api-key <key>]` creates a provider.
- `nemocua router provider list` lists configured providers.
- `nemocua router provider update <name> [--type <type>] [--base-url <url>] [--api-key-env <env>] [--api-key <key>]` updates a provider.
- `nemocua router provider delete <name>` removes a provider.
- `nemocua router probe <sandbox>` verifies `inference.local` reachability from a sandbox.
