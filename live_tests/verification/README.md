# Platform verification

This is the first implementation slice of the [platform verification plan](../../docs/platform-verification-plan.md). It verifies packaged CLI installation, native CLI behavior, and credential-free inference-provider contracts. Gateway, live inference, linked services, agent tasks, and recovery remain separate live qualification work.

`profiles.json` declares all five qualification profiles, the OpenAI/Anthropic/local provider axis, proposed baselines, runner assignments, and capability blockers. All support statuses start as `planned`; a test run never changes support policy. The OS family and CPU must match the profile, while the actual OS/kernel version is captured in evidence. A local macOS 26 run under `macos-arm64` is evidence for that observed host, not for the macOS 15 CI baseline.

```text
DECLARED QUALIFICATION MATRIX -- five profiles

Linux amd64       --> GitHub-hosted native job: ubuntu-24.04
Linux arm64       --> GitHub-hosted native job: ubuntu-24.04-arm
macOS arm64       --> GitHub-hosted native job: macos-15
macOS Intel       --> GitHub-hosted native job: macos-15-intel
WSL2 amd64        --> declared profile; manual until a WSL2 runner is registered
```

The automated GitHub-hosted native matrix therefore has four jobs today, while the qualification matrix and aggregate report contain all five profiles. The WSL2 row uses the qualified Linux amd64 artifact inside an actual Windows 11/WSL2 environment; a normal Linux runner cannot substitute for it. Until a self-hosted WSL2 runner is configured, the summary reports that row as blocked verification. GitHub-hosted labels were checked against the [GitHub runner reference](https://docs.github.com/en/actions/reference/runners/github-hosted-runners). Intel CLI checks run, while its managed workflows remain blocked by missing pinned OpenShell host assets.

Requirements: Python 3.9+, the Go version in `go.mod`, Git, Bash, tar, the installer prerequisites (`curl` or `wget` and a SHA-256 tool), network access for Go dependencies, and permission to bind a loopback HTTP server. No Docker daemon, desktop target, provider key, or registry credential is used by this suite.

Run from the repository root, choosing the actual host profile and a new output directory for each attempt:

```bash
python3 live_tests/verification/verify.py matrix
python3 live_tests/verification/verify.py providers

python3 live_tests/verification/verify.py run \
  --profile macos-arm64 \
  --output test-results/verification/macos-arm64

python3 -m unittest discover -s live_tests/verification -p 'test_*.py' -v
```

Available profiles: `linux-amd64`, `linux-arm64`, `macos-arm64`, `macos-amd64`, and `wsl2-amd64`. Run the WSL2 profile inside an actual WSL2 distribution. Normal Linux, WSL1, wrong-architecture Go toolchains, and detected Rosetta execution are rejected as native qualification hosts. CI runner architecture is also checked when available. Other transparent emulation cannot be fully detected by these probes; runner provisioning is part of native qualification.

The verifier:

1. Checks host and toolchain identity.
2. Runs the existing Go suite with `-count=1` and a package timeout.
3. Runs the router contract suite as an explicit `provider_contracts` check. It covers OpenAI-compatible routing, Anthropic Messages translation, local endpoints, credentials, model selection, tools, streaming, and error paths with mock upstreams.
4. Builds a `0.0.0-dev-v1` candidate archive through `scripts/package-cli.sh`, the same packaging helper used by the release workflow.
5. Inspects archive members, required legal files, executable permissions, and binary GOOS/GOARCH metadata.
6. Serves that archive on loopback and runs the real installer into a path containing spaces.
7. Verifies installed bytes, version, commit, and CLI help.
8. Substitutes a bad checksum and verifies installation fails without writing a binary.

Child processes use a temporary home for CLI state while retaining the explicitly resolved Go caches. Packaging/install scratch directories and the loopback server are removed after execution. The suite saves evidence as each step completes and keeps failed attempts in their original output directories.

```text
test-results/verification/<profile>/
  environment.json     Observed host, declared profile, Go version, commit,
                       whether the worktree contained uncommitted changes,
                       archive SHA-256 and binary build metadata
  results.json         Suite outcome, capability outcomes, individual checks
  junit.xml            Failures and unexecuted/blocked checks for CI consumers
  commands.log         Commands, output and exit codes for this bounded suite
```

For `results.json` schema version 1, each test has `id`, `capability`, `status`, `duration_seconds`, and `reason`. Outcomes are `passed`, `failed`, `blocked`, or `not_run`. A failed check takes precedence over a blocked or unexecuted one. A capability passes only when its scheduled checks all pass. `provider_contracts` uses local mock upstreams and does not qualify a real provider, credential, model, network path, rate limit, or service availability. Those outcomes belong to `live_inference`, which this suite reports as `not_run` or with the declared blocker. `support_status` remains the manifest's policy value.

`junit.xml` represents blocked/not-run checks as skipped, but the verifier still returns nonzero unless every scheduled artifact, native, and provider-contract check passed. CI therefore cannot turn a prerequisite failure into a green job merely because JUnit marks it skipped.

To aggregate evidence, place each run under its exact profile ID:

```bash
python3 live_tests/verification/verify.py summary \
  --evidence test-results/verification
```

The summary includes every declared profile and fails when a configured native CI profile has missing or unsuccessful evidence. It checks that result identities, individual test outcomes, and capability outcomes agree. WSL's absent runner and Intel's live-workflow blockers remain visible without blocking the first-stage native CI gate. All four native jobs must produce successful evidence to pass that gate.

Live inference qualification is a separate provider matrix. The [trusted live-inference guide](../../docs/live-inference-ci.md) defines credential provisioning, protected GitHub Environments, workflow triggers, runner isolation, request assertions, redaction, evidence, and failure classification. OpenAI and Anthropic use credentials supplied only through their declared environment variables. Local inference requires an explicit loopback or fixture-network base URL and no credential. Run all three providers on the reference Linux host, then run the release's selected provider through `inference.local` on each qualified platform. A synthetic `router probe` response checks connectivity but does not count as a live provider pass; the live check must retain a real response, router telemetry, sandbox request evidence, resolved endpoint/model metadata, and secret-free logs.

CI uploads evidence even after a failed verification step. If setup fails before the verifier starts, the aggregate report identifies missing evidence. The summary is stage-specific, not a release qualification gate. It does not certify other commits, OS versions, Docker backends, desktop targets, or image combinations.

The release workflow still triggers on publication. This slice shares its packaging implementation with verification; candidate promotion before publication and qualification of the exact final release archives remain later phases.
