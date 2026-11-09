# CLI handbook authoring record

## Source and integration

- Implementation: NVIDIA/NemoCUA main at `d0aa9f45d1a60f9feee3283a6e2558e4cbd03354`.
- Fern migration: PR #30, `services-docs-update`, starting at `07328bc05bf3b30a0c380deea466ed66a8dd601e`.
- Handbook source: `docs/cli-handbook` at `11e5d5f04cd74f92a46bc26744566832454a4a83`.
- Integration retains the Fern-only framework, MDX articles, `assets/` media, 11-package lockfile, and PR preview/staging/publishing workflows. The Pages publisher, Docusaurus dependency graph, and its vendor patches remain removed.
- Controller, agent, CLI handler, and VM runtime code follow main. Documentation does not establish the contents of an already deployed image or signed controller package.

## Coverage

The handbook has 33 navigation pages. The CLI guide is under Using NeMoCUA; the generated command catalogue is under Reference. Dedicated Codex and Lite pages retain their routes. The coverage ledger maps all 119 non-root public command entries to an owning MDX guide and the reference. Hidden entrypoints are excluded; exposed unsupported commands are marked explicitly.

The principal behavior sources are:

- `cmd/sandbox.go`, `cmd/gateway_managed.go`, and `internal/managedgateway/`: gateway and sandbox lifecycle, ownership, and removal scope.
- `cmd/vm*.go` and `internal/vm/`: target creation/registration, signed downloads, SSH trust, platform requirements, and controller lifecycle.
- `cmd/task.go`, `internal/harnesscli/`, and `agent/src/nemocua_agent/`: task/session launch, control, request validation, state, and persistence.
- `cmd/inference.go`, `cmd/router_credentials.go`, and `internal/router/`: provider/alias configuration, API behavior, credential lifetime, and router probes.
- `cmd/mcp*.go`, `internal/mcphost/`, `internal/mcpbroker/`, `internal/relay*/`, and `internal/vmtransfer/`: MCP placement, host relay authorization, and native file transfer.
- `cmd/credentials.go` and `internal/credentials/`: Linux protected credentials, references, migration, and retirement.
- `cmd/guardrail.go` and `internal/guardrail/`: optional input-check service and fail-closed behavior.
- `internal/logview/source.go`: managed log-tail reads persisted task events, separate from process stdout/stderr.
- `internal/sandboxpkg/`: image selection, signing verification, registry credentials, and packaged runtime configuration.

## Validation boundaries

The renderer normalizes home-relative defaults to `~`; raw help remains unchanged. A simulated CI home must render the same reference, and a real default-path change must still trigger drift.

Validation covers the clean npm install, audit, Fern configuration/MDX/strict links, compiled CLI reference, Go CI configuration checks, and actual browser rendering/navigation. Local preview uses accessible NVIDIA-color fallback branding because authenticated shared-theme access is unavailable.

Live VM/controller/model qualification, authenticated redirect history, production secret/environment configuration, and hosted deployment are separate. The existing local `TestManagedSSHBaselineParsesWithOpenSSH` failure was reproduced on unmodified main, including outside the sandbox; no SSH runtime or test changes are introduced by this documentation integration.

## Live qualification

On an isolated supported host, follow onboarding with pinned CLI, controller, agent image, and provider versions. Inspect persisted task status, events, result payloads, screenshot evidence, and resource cleanup. Verify Lite session/request history and controller response status separately. Keep the receipts with those exact versions before claiming platform/runtime parity.

## Executed integration checks

- Clean `npm ci`, zero-vulnerability audit, and Fern configuration/33-page MDX/strict-link validation passed.
- All 11 inventory paths and versions match the unchanged Fern lockfile. Five documentation workflows pass actionlint.
- `go build ./...` and `go test ./internal/ciconfig` passed. The generated reference matches 119 public command entries; a simulated CI home is identical, and a changed default is detected.
- Headless Chrome traversed all 33 pages and 17 Mermaid diagrams with no page, asset, image, page-link, or fragment errors. All 33 explicit Latest aliases returned HTTP 200. Five 390px page layouts had no horizontal overflow.
- Referenced media, including the LFS overview video, loaded from the migrated assets paths. The video content hash is unchanged.
- Controller, agent, CLI-handler, and VM runtime trees match main; the merge preserves both the PR and handbook histories.
