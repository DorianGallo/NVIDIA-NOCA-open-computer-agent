Supported lightweight action domains:

These actions are used to control and inspect the screen, browser, and terminal of a particular virtual machine through directly exposed tool services.

Direct service call format:
- When calling the exposed services directly, use HTTP method + endpoint + JSON payload exactly as the tool implementation expects.
- The shorthand strings below are a compact catalog; the real service contract is the structured request shape.
- Browser calls are session-scoped and usually require `session_id`.
- Computer calls are action-specific endpoints; use `screenshot` first to discover `element_index`.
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
Controls the desktop / computer-use server. Pass the action first, then arguments in the order shown. `element_index` comes from `screenshot`, which should be used to get the current UI state before deciding what to click or type.
`screenshot | click_element <element_index> | double_click_element <element_index> | type <text> | key_press <key> | hotkey <key1> <key2>... | key_down <key> | key_up <key> | drag <start_x> <start_y> <end_x> <end_y> [duration] | move_to <x> <y> | left_click | right_click | double_click | screen_size | valid_keys | health`

Direct computer calls:
- `GET /screenshot/` to capture state and obtain parsed UI elements
- `POST /mouse/clickElement` with `{"element_index":12}`
- `POST /mouse/doubleClickElement` with `{"element_index":12}`
- `POST /keyboard/type` with `{"text":"hello world"}`
- `POST /keyboard/keyPress` with `{"key":"enter"}`
- `POST /keyboard/hotkey` with `{"keys":["ctrl","c"]}`
- `POST /mouse/drag` with `{"start_x":100,"start_y":100,"end_x":500,"end_y":300,"duration":0.5}`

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
- Use `screenshot` to get the current state before computer actions.
- Take the appropriate browser/computer/terminal action for the goal.
- Take another `screenshot` after UI-changing computer actions for verification as needed.
- For browser tasks, use `get_state <query>` or `get_content` when you need page understanding before acting.
