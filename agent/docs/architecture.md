# Native agent architecture

`nemocua_agent` is a Python 3.12 package with a CLI, typed task contracts, Pydantic AI planning/execution, and SQLite persistence. The host CLI invokes it inside OpenShell; it can also run as an installed package with explicitly supplied configuration. The agent does not host target controller APIs.

## Execution loop

A planner converts the task query and available context into a typed plan. Step executors receive a profile-specific tool set for computer, browser, terminal, local computation, or configured MCP capabilities. The planner and executor can use distinct model aliases. The assessor checks task requirements against recorded evidence before final completion.

Execution records outcomes and facts for subsequent steps. A successful tool call alone is not completion: target reads, screenshots, files, and other evidence substantiate the claimed result. Follow-up corrections and human responses become persisted inputs used during replanning or resumption.

## Target tools

Computer tools discover roots and retain screenshots/accessibility snapshots. Input carries the observed `state_id` and a compatible visual or semantic target. Browser tools reuse browser-session IDs and inspect current page indices. Terminal tools operate on target paths and track asynchronous command results. [Controller guides](../../controllers/README.md) define their exact semantics.

Agent-side computation runs in the sandbox and uses a task workspace. It is distinct from the target terminal service. The command supervisor manages descendant processes; the write guard restricts content writes to the allowed task paths. When the trusted OpenShell launcher sets `OPENSHELL=true`, the agent delegates syscall filtering to OpenShell while retaining task-specific write restrictions.

Artifact transfer is a host-mediated capability with scoped paths, staging, hashes, and authorization. MCP discovery uses summaries and deferred schema loading; protected tools execute through the host relay. See [transfers](host-vm-transfer.md) and [MCP](mcp.md).

## Persistence and recovery

SQLite stores task state, plans, steps, events, controls, human requests, effect records, and checkpoints. Artifacts and task logs have filesystem locations associated with the task. Process ownership and leases prevent another runner from silently taking over an active execution.

Pause and stop are cooperative requests. Resume reconciles unfinished work against persisted effects and evidence before continuing. If execution may have occurred but its result is uncertain, the agent must inspect or request resolution rather than assume no effect and replay it.

Tool approval and human clarification are distinct suspended requests. `respond` records a response; resumption continues the task using it. The host CLI translates task commands into the agent CLI and normalizes public task states. See [host task protocol](../../docs/cli-protocol-spec.md).

## Context and resource limits

The step ledger supplies compact context to later steps, while detail tools recover persisted observations on demand. Context compaction reduces repeated tool output and summarizes older messages under configured budgets while preserving tool-call/result relationships. See [context compaction](context-compaction.md) and [step ledger](step-ledger.md).

Prediction budgets, retry policies, tool-loop limits, deadlines, and audit records bound execution and make failures inspectable. A retry policy does not authorize repeating an uncertain mutation. See [budgets and audit](budgets-and-audit.md).

## Lite execution

The same package provides `lite-*` commands for explicit controller requests. Lite records session/request evidence and validates its route allowlist without a model-backed planner or assessor. The external client declares the final session outcome. See [Lite mode](lite.md).

## Configuration and development

`nemocua-agent config` inspects validated configuration; `config --check` additionally requires execution-ready settings. An explicit `--config` selects TOML and `--state-dir` selects persistence. The source of truth for defaults and validation is `src/nemocua_agent/config.py`; the host provisioning code supplies sandbox-specific controller, router, trust, and MCP configuration.

Install and test from `agent/` using the locked environment in the [README](../README.md). The [container guide](container.md) describes the deployable image and [publication guide](container-publishing.md) covers signing and source/notice delivery.
