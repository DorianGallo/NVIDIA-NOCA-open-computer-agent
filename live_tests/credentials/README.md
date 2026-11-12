# Linux credential qualification

Use isolated synthetic credentials. These tests do not migrate a developer's real home, replace an existing service deployment, or contact a paid inference provider.

From the CLI checkout, with Go 1.26.11 and Docker available:

```sh
bash live_tests/credentials/run.sh "$PWD/agent" "$PWD/controllers" /absolute/evidence
```

The script compiles for the Docker host architecture and runs:

1. Real Secret Service binary round trips, immutable generations, deletion, locked noninteractive failure, and plaintext-marker checks.
2. Real `systemd-creds` root host-key encryption/decryption. Unprivileged user mode is qualified separately on a compatible OS; failure is not replaced by plaintext storage.
3. Cross-language CLI/Python resolution, explicit VM/Guardrails/MCP/agent migration, repeatability, and a persisted-file marker scan.
4. Agent configuration, OAuth login/refresh/logout, and MCP authorization tests against the real keyring adapter, including separate-process behavior. A real Go CLI/stdio-MCP catalog check verifies direct saved-reference resolution without a host agent or credential bridge on PATH. The Go host OAuth and authorization-ledger key integration has separate regression coverage in `internal/mcphost` and `internal/relay`.
5. A real terminal service over TLS: the production agent resolves a vault reference, executes a command, rejects a wrong token, and repeats after service/key restoration.
6. A real router against a synthetic authenticated inference provider: initial admission, credential generation reload, failed-reload retention, and process restart.
7. The production native sandbox delivery script, private tmpfs file consumption by the installed agent, literal-source removal, and unlink cleanup.
8. Pinned upstream OpenShell certificate generation and registration, protected TLS/JWT persistence, runtime deletion/restoration with unchanged identity, an actual upstream-client mutual-TLS handshake, and key retirement. Private-key scans exclude intended runtime symlinks.

Evidence includes `backend-results.json`, `linux-integration-results.json`, `live-consumer-results.json`, `linux-agent-tests.log`, `live-sandboxcfg.log`, and `live-gateway.log`. Keep logs separate from secret-revealing commands. Test caches are dependencies and are not a production runtime image.

## Linux host checks

These require a disposable or explicitly selected Linux host with systemd as PID 1, noninteractive sudo, Python, Docker, and `lsof`. Run as the intended non-root desktop/service user. The installer test skips if ports 8000–8002 or an active deployment are already present. It creates a unique synthetic stage and unit, and cleans up only its own deployment.

```sh
NEMOCUA_CREDENTIAL_RUNTIME_LIVE=1 \
NEMOCUA_CREDENTIAL_SERVICE_FIXTURE=/absolute/evidence/service-fixture \
/absolute/evidence/vm-linux.test \
  -test.run '^TestLiveSecureCredentialDeployment$' -test.v -test.timeout=4m
```

This validates the real installer and signature verifier using a synthetic service package and a test-only signing trust root. It proves encrypted TLS delivery, verifier-only token persistence, valid/invalid HTTPS requests, ownership-aware status/stop/start, rotation grace, and explicit retirement. It does **not** qualify a production signed service release or an entire GUI workload.

Build the normal Guardrails image, then run the protected delivery check on the same Linux Docker host:

```sh
docker build -t nemocua/guardrails:0.24.1-py3.12 examples/guardrails
NEMOCUA_GUARDRAIL_CREDENTIAL_LIVE=1 \
/absolute/evidence/guardrail-linux.test \
  -test.run '^TestLiveGuardrailRuntimeCredential$' -test.v -test.timeout=4m
```

It refuses to replace an existing Guardrails container. It exercises the real Guardrails server against a synthetic authenticated model endpoint, checks Docker metadata for the test secret, verifies runtime-file cleanup, and restarts. It does not evaluate a model's safety decisions.

For the OpenShell stdin boundary, the pinned `sandbox exec --no-tty` command must transmit a synthetic stdin marker to a read-only process in a test sandbox. The credential-delivery script check and stdin transport check are separate evidence; a full sandbox/VM desktop task remains a broader product E2E test.

## Regression coverage

Run `go test ./...` on Linux and macOS; the ordinary suite skips opt-in live checks. Run the agent's full unittest suite and the service suites with their declared dependencies. The computer controller admission tests cover literal bearer-token files and scope enforcement. The synthetic secure-deployment fixture exercises SHA-256 verifiers; it does not establish that the current controller packages implement that contract. See [controller package compatibility](../../controllers/docs/deployment.md#secure-linux-package-compatibility). macOS browser tests require permission to initialize the display framework, even though browser actions are mocked.

Qualification does not imply cleanup of old remote installation stages, arbitrary external credential files, backups, or remote Windows credential persistence. Inspect and retire those under their existing ownership/lifecycle contracts.
