---
title: Actions and Tools
description: Discover controller routes and preserve observation, browser-session, and terminal-operation identifiers.
---

Lite allows local coding agents to inspect and control target desktops, browsers, and terminals through explicit controller requests. The local coding agent chooses the actions and interprets their results.

Use `nemocua actions` for the action catalog and `nemocua sandbox tools <lite-sandbox>` for allowed controller routes. Send explicit HTTP requests with `task send` inside a running Lite session. Autonomous native agents invoke their own computer, browser, terminal, MCP, and artifact tools; this direct-request interface is specific to Lite.

## Request envelope

```bash
nemocua task session start lite-1
nemocua task send lite-1 --service terminal --method GET --path /command/working-directory
```

`--service` selects `computer`, `browser`, or `terminal`; `--method` selects `GET`, `POST`, or `DELETE`. `--json` supplies the body, repeatable `--param key=value` supplies query parameters, and `--timeout` controls the request timeout. Inspect `status_code`, `headers`, and `body` in the response. HTTP failures can be returned as response data.

## Computer observations and coordinates

```bash
nemocua task view lite-1
```

A screenshot supplies an image, geometry, and `state_id` identifying the observed desktop state. Direct screenshot responses expose the identifier under `data.state.header.state_id`. Supply that state ID with computer `/actions`, mouse, and keyboard requests. Observe again after UI changes; stale observations can invalidate actions.

| Target form | Meaning |
| --- | --- |
| `{"point":{"space":"capture_px","x":120,"y":48}}` | Position in captured screenshot pixels |
| `{"point":{"space":"desktop_px","x":120,"y":48}}` | Absolute desktop coordinates |
| `{"focused":true}` | Currently focused input target |
| `{"ref":"<ref>"}` | Element reference from a retained accessibility snapshot |

Do not assume screenshot pixels equal desktop coordinates when scaling, cropping, or multiple displays are involved. Parser bounding boxes are visual hints; they are not accessibility references.

```bash
nemocua task send lite-1 --service computer --method POST --path /keyboard/type \
  --json '{"state_id":"<state_id>","target":{"focused":true},"text":"hello"}'
nemocua task send lite-1 --service computer --method POST --path /mouse/scroll \
  --json '{"state_id":"<state_id>","target":{"point":{"space":"capture_px","x":400,"y":300}},"direction":"down","amount":3}'
```

Computer tools include screenshot and screen inspection, mouse click/move/drag/scroll, keyboard typing/key presses/hotkeys, batched `/actions` with up to 20 actions, and accessibility inspection/actions. Platform accessibility support and application permissions determine which semantic actions are available.

```bash
nemocua task send lite-1 --service computer --method POST --path /accessibility/snapshot \
  --json '{"scope":{"type":"active_window"},"view":"actionable","retain":true}'
```

## Browser sessions

```bash
nemocua task send lite-1 --service browser --method POST --path /session/initiate --json '{}'
nemocua task send lite-1 --service browser --method POST --path /navigation/go_to_url \
  --json '{"session_id":"<browser-session-id>","url":"https://example.com"}'
nemocua task send lite-1 --service browser --method POST --path /state/get_current_state \
  --json '{"session_id":"<browser-session-id>"}'
```

Reuse the returned browser `session_id`; it is distinct from the Lite session ID. Browser element indices come from browser state/content inspection and are not desktop coordinates or parser indices. Refresh state when navigation or page changes invalidate them.

The browser controller supports navigation, page state/content, element clicks and text input, scrolling, dropdowns, tabs, clipboard operations, download tracking, and session cleanup. A `target_id` identifies a browser tab/target; a `download_id` identifies a tracked download.

```bash
nemocua task send lite-1 --service browser --method POST --path /interaction/click_element \
  --json '{"session_id":"<browser-session-id>","index":7}'
nemocua task send lite-1 --service browser --method POST --path /session/cleanup \
  --json '{"session_id":"<browser-session-id>"}'
```

Browser cleanup and Lite session termination are separate operations.

## Terminal operations and files

Terminal paths and commands refer to the target machine, not the operator host or agent sandbox.

```bash
nemocua task send lite-1 --service terminal --method POST --path /command/execute \
  --json '{"command":"pwd","timeout":30}'
nemocua task send lite-1 --service terminal --method POST --path /command/working-directory \
  --param path=/tmp
nemocua task send lite-1 --service terminal --method POST --path /file/read \
  --json '{"path":"report.txt","encoding":"utf-8"}'
```

For long operations, use `/command/execute-async` and retain its `operation_id`. Poll `GET /operation/<operation_id>` or cancel with `DELETE` on the same path. The controller execution timeout in the JSON body and the CLI HTTP `--timeout` control different stages.

Terminal tools also support working-directory changes, file writes, existence/type checks, active-operation listing, and health checks. A file read/write is a target controller operation; use [artifact transfers](/docs/docs/transfers) to move files between target and sandbox.

## Discover before acting

Route availability and request schemas must match the deployed controller package. Use the route catalog instead of inventing endpoint paths. `task send` rejects unlisted routes and malformed paths before dispatch. For MCP tools, discovery and deferred schema loading follow the separate [MCP workflow](/docs/docs/mcp).
