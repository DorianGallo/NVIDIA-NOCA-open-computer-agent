Supported Lite action domains:

These actions are used to control and inspect the screen, browser, and terminal of a particular virtual machine through directly exposed tool services. Send them with `noca task send <sandbox> --service <service> --method <method> --path <path> [--json ...]` inside a session (`noca task session start <sandbox>`); `noca sandbox tools <sandbox>` lists every allowed route.

Direct service call format:
- When calling the exposed services directly, use HTTP method + endpoint + JSON payload exactly as the tool implementation expects.
- The shorthand strings below are a compact catalog; the real service contract is the structured request shape.
- Browser calls are session-scoped and usually require `session_id`.
- Computer actions act on an observed state: take a screenshot (`noca task view <sandbox>`) and pass its `state_id` with each action.
- Terminal calls use operation-specific endpoints and payload keys like `command`, `path`, `content`, and `operation_id`.

Browser:
Controls the remote browser automation server. Pass the command first, then the arguments in the order shown. `index` refers to a browser element index from browser state/content introspection, `target_id` is a browser tab/session target, and `download_id` identifies a tracked download.
`init_session | navigate <url> | go_back | click <index> | input_text <index> <text> | scroll <x> <y> | scroll_to_text <text> | get_content | get_state <query> | get_dropdown_options <index> | select_dropdown <index> <option_index> | create_new_tab [url] | switch_tab <target_id> | close_tab <target_id> | copy_element_text <index> | paste_text <index> | get_clipboard | clear_clipboard | get_download_status <download_id> | get_download_progress <download_id> | get_all_downloads | cleanup`

Direct browser calls:
- `POST /session/initiate` with `{"browser_args":["--enable-clipboard-read","--enable-clipboard-write"]}`
- `POST /navigation/go_to_url` with `{"session_id":"<session_id>","url":"https://example.com"}`
- `POST /interaction/click_element` with `{"session_id":"<session_id>","index":7}`
- `POST /interaction/input_text` with `{"session_id":"<session_id>","index":7,"text":"hello"}`
- `POST /state/get_current_state` with `{"session_id":"<session_id>"}`
- `POST /state/get_page_content` with `{"session_id":"<session_id>"}`
- `POST /session/cleanup` with `{"session_id":"<session_id>"}`

Computer:
Controls the desktop through the Computer Interaction service. Observe first: a screenshot returns `data.state.header.state_id` and geometry. Targets are `{"point":{"space":"capture_px","x":30,"y":14}}` (screenshot pixels; `desktop_px` for absolute desktop coordinates), `{"focused":true}` for keyboard input, or `{"ref":"<ref>"}` from an accessibility snapshot. Observe again after UI-changing actions.
`screenshot | screen | click <target> [button] [count] | move_to <point> | drag <from> <to> | scroll <target> <direction> <amount> | type <text> | key_press <key> | hotkey <key>... | key_down_up <key> <duration_ms> | actions <action>... | accessibility_snapshot | accessibility_action <ref> <action>`

Direct computer calls:
- `GET /screenshot/` (or `noca task view <sandbox>`) to capture the desktop and get `state_id`
- `POST /mouse/click` with `{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":120,"y":48}}}`
- `POST /mouse/scroll` with `{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":400,"y":300}},"direction":"down","amount":3}`
- `POST /keyboard/type` with `{"state_id":"<state_id>","target":{"focused":true},"text":"hello world"}`
- `POST /keyboard/keyPress` with `{"state_id":"<state_id>","target":{"focused":true},"key":"enter"}`
- `POST /keyboard/hotkey` with `{"state_id":"<state_id>","target":{"focused":true},"keys":["ctrl","c"]}`
- `POST /actions` with `{"state_id":"<state_id>","actions":[{"action":"click","target":{"point":{"space":"capture_px","x":30,"y":14}}}]}` for up to 20 actions in one lane
- `POST /accessibility/snapshot` with `{"scope":{"type":"active_window"},"view":"actionable","retain":true}` to get element `ref`s

Terminal:
Controls the terminal server for command execution and file/workdir operations. Pass the operation name first, then its payload. Use `run_command` for blocking shell work, `run_command_async` for long-running tasks, and use returned `operation_id` values with status/cancel calls.
`run_command <shell_command> | run_command_async <shell_command> [timeout] | get_working_directory | set_working_directory <path> | read_file <path> | write_file <path> <content> | exists <path> | is_directory <path> | get_operation_status <operation_id> | get_active_operations | cancel_operation <operation_id> | health_check`

Direct terminal calls:
- `POST /command/execute` with `{"command":"ls -la","timeout":300}`
- `POST /command/execute-async` with `{"command":"npm install","timeout":300}`
- `GET /command/working-directory`
- `POST /command/working-directory?path=/tmp/project`
- `POST /file/read` with `{"path":"config.json","encoding":"utf-8"}`
- `POST /file/write` with `{"path":"config.json","content":"...","encoding":"utf-8"}`
- `GET /operation/<operation_id>`
- `DELETE /operation/<operation_id>`

Recommended workflow:
- Use `screenshot` to get the current state and `state_id` before computer actions.
- Take the appropriate browser/computer/terminal action for the goal.
- Take another `screenshot` after UI-changing computer actions for verification as needed.
- For browser tasks, use `get_state <query>` or `get_content` when you need page understanding before acting.
