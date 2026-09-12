# NeMoCUA platform verification plan

Working proposal, 2026-09-11. Source inspected at CLI commit `dafd8a612813d568cca34321ae660de975f371d7`. This document proposes coverage and release policy; it does not report successful platform runs. Runner availability, minimum supported OS versions, and the sandbox image/service package combination still need qualification.

Implementation update: the [first verification slice](../live_tests/verification/README.md) now declares all five profiles and the OpenAI/Anthropic/local provider axis, generates four native CI jobs, shares CLI packaging with release builds, and records artifact/native/provider-contract results as JSON and JUnit. WSL runner provisioning and all live qualification layers remain future work. The source observations below describe the planning baseline before those CI changes.

Keep the five requested host families visible from the beginning. Qualify named configurations in stages, and record support separately for each capability. A downloadable CLI archive is one piece of evidence toward a working desktop workflow.

Agreed release policy: qualify platforms in phases and show all five families from day one. Every release must state the capabilities and configurations it has qualified. The macOS Intel OpenShell gap blocks that host's managed workflows; it does not block a release that explicitly limits Intel support to independently verified CLI capabilities.

First, separate the three places where platform differences matter.

```text
OPERATOR HOST                  LINUX CONTAINER ENGINE       DESKTOP TARGET
---------------------------    ------------------------    --------------------
Linux amd64 / arm64             Docker daemon               Linux amd64 / arm64
macOS arm64 / amd64             +---------------------+     Windows desktop
Windows with WSL2              | Agent sandbox       |     +------------------+
                               |                     |     | Computer service |
nemocua CLI                    | Full task harness   |---->| Browser service  |
  |                            | or Lite runtime     |     | Terminal service |
  +--> managed host gateway -->|                     |     +------------------+
  |                            +----------+----------+              ^
  +--> SSH provisioning -------------------------------------------+
                                          |
                              OpenShell inference.local
                                          |
                                  host inference router
                                          |
                          OpenAI / Anthropic / local provider
```

The Docker daemon architecture must be recorded independently from the CLI architecture. The current supervisor resolver already chooses a Linux binary using the Docker architecture. On macOS, running a Linux container does not exercise the host's launchd integration. A Windows desktop target also does not verify running the CLI inside WSL2.

Current evidence explains why this work is needed:

- [CI](../.github/workflows/ci.yml) runs Go tests on `ubuntu-latest`; it has no native macOS or WSL job.
- [Release packaging](../.github/workflows/release.yml) builds four OS/architecture archives, using Linux runners for both macOS builds.
- [OpenShell compatibility](../internal/openshell/compatibility.json) contains Linux amd64, Linux arm64, and macOS arm64 host assets. [Host resolution](../internal/openshell/runtime.go) rejects macOS amd64 for sandbox management.
- [The live suite](../live_tests/README.md) covers gateway/sandbox/router lifecycle but explicitly excludes VM linking, persisted tasks, and Lite execution. The separate persistence canary checks survival beyond OpenShell's 300-second orphan grace period.
- [Gateway startup](../internal/managedgateway/gateway.go) includes launchd, systemd user services, and a standalone Linux process path. These are separate behaviors to cover.
- [Current Lite commands](../cmd/task.go) call `/app/run_lite.py` through [the harness client](../internal/harnesscli/client.go), while some hosted docs still label Lite upcoming. Confirm the pinned image's actual capabilities and reconcile those docs during qualification.

Next, define a small set of reproducible host profiles.

```text
Host family       Proposed first configuration
----------------  ---------------------------------------------------------
Linux amd64       Ubuntu 24.04 + native Docker Engine + systemd user service
Linux arm64       Ubuntu 24.04 + native Docker Engine + systemd user service
macOS arm64       Named macOS version + native Colima + launchd user session
macOS amd64       Named macOS version; CLI qualification first;
                  managed gateway/sandbox qualification blocked on assets
WSL2 amd64        Windows 11 + Ubuntu 24.04 + Docker Desktop WSL integration;
                  Linux filesystem workspace; record network/service mode
```

These configurations are proposed baselines, not minimum-version support claims. Capture exact OS/build, kernel, WSL, Go, Docker, Colima, Multipass, OpenShell, CLI artifact hash, agent image platform/digest, services version/digest, and model route in every run. Resolve mutable image tags before execution and reject unexpected digest changes. Check that both Linux image architectures and compatible service archives actually exist before enabling their live jobs.

Start WSL coverage on amd64. Add Windows-on-Arm/WSL2 arm64 as a separate profile when that becomes a support commitment. Qualify WSL NAT and mirrored networking as distinct variants because host reachability differs; pin one baseline first and add the other without crediting it automatically. See [Microsoft's WSL networking guidance](https://learn.microsoft.com/en-us/windows/wsl/networking) and [Docker's WSL integration documentation](https://docs.docker.com/desktop/features/wsl/).

For macOS Intel, the proposed immediate support boundary is CLI-only, contingent on native verification of the advertised commands. Keep its gateway, linked-service, and agent cells explicitly blocked. Full support needs a compatible OpenShell dependency solution and native evidence. Emulating an arm64 host or testing an Intel Mac's Linux VM would produce evidence for a different configuration.

Then make each row contain independent capability results.

```text
PROPOSED QUALIFICATION SCOPE -- these are requirements, not test results

                     Artifact  Native  Provider  Gateway  Live       Link/  Full    Recovery
                               CLI     contracts          inference  Lite   agent
Linux amd64              R       R        R         R        R        R      R        R
Linux arm64              R       R        R         R        R        R      R        R
macOS arm64              R       R        R         R        R        R      R        R
macOS amd64              R       R        R         B        B        B      B        B
WSL2 amd64               L       R        R         R        R        R      R        R

R = required before claiming that capability on this profile
B = currently blocked by missing host OpenShell assets
L = install and execute the same qualified Linux amd64 artifact inside WSL2
```

Provider coverage is a second axis. Do not multiply every provider test across every platform. Run protocol contracts in ordinary CI, qualify all three real backends on one Linux reference host, and use the selected release provider as the per-platform smoke test.

The [trusted live-inference guide](live-inference-ci.md) turns this policy into concrete credential, GitHub Environment, runner, workflow, assertion, evidence, and rotation steps. It remains an implementation guide until its live verifier and workflow are committed and produce successful evidence.

```text
PROVIDER QUALIFICATION AXIS

Backend      Credential-free contract             Trusted live check
-----------  -----------------------------------  ------------------------------------------
OpenAI       OpenAI request/response/stream paths  Real endpoint, credential, model response
Anthropic    OpenAI-to-Messages translation        Real Messages endpoint and translated reply
Local        Explicit base URL, no key required    Pinned local server/model and exact response

Reference Linux host -- runs all three live checks
Every qualified host -- runs its selected provider through inference.local
```

For each live provider check, send a unique nonce through both the host router and a sandbox's `inference.local` route. Require the expected nonce in the model response and capture the router telemetry record, resolved provider type, base URL origin, model ID, request path, status, and latency. Redact credentials and response headers before uploading evidence. The OpenAI check covers `/v1/chat/completions` and `/v1/responses` when the selected model supports both. The Anthropic check enters through the OpenAI-compatible agent surface and verifies translation to `/v1/messages`. The local check uses a pinned OpenAI-compatible fixture such as vLLM, Ollama, or LM Studio and records its server and model versions.

The existing `nemocua/_probe` response is deliberately synthetic. It proves `sandbox -> inference.local -> router` reachability without contacting an upstream. Keep that as a prerequisite, then make a real routed request; never report the probe alone as OpenAI, Anthropic, or local inference success. Contract tests use mock upstreams and establish translation behavior, not provider availability.

Use `passed`, `failed`, `blocked`, and `not_run` as execution outcomes. An excluded capability is `not_applicable` only with a documented scope reason. Track `planned`, `candidate`, `qualified`, or `limited` separately as the support policy. A runner outage means blocked verification; it neither establishes a product defect nor satisfies a release gate. Preserve the stage and cause of failure.

The test layers should answer progressively stronger questions.

```text
L0  Artifact and install
    Correct OS/CPU, archive contents, checksum, executable mode, version
                         |
L1  Native CLI and provider contracts
    Unit tests, config/state paths, OpenAI/Anthropic/local mock upstreams
                         |
L2  Gateway and sandbox
    Install/start/status/stop/restart, Docker discovery, ownership, cleanup
                         |
L3  Live inference
    Real OpenAI, Anthropic, local requests; sandbox path; telemetry; redaction
                         |
L4  Linked services through Lite
    SSH registration, service deployment, link, CA/auth/policy, real responses
                         |
L5  Full agent workflow
    Real model route, actual desktop action, persisted result and artifact
                         |
L6  Recovery and upgrade
    Pause/resume/stop, interrupted operations, preserved state, leak checks
```

Reuse existing unit tests and live scripts. Add a thin runner and shared evidence format before inventing another framework. The existing gateway script builds from source and uses the caller's home; adapt it to accept the candidate CLI executable and run in a dedicated test account/state environment. Source-build tests alone do not qualify the packaged release.

For L4, use `sandbox create --lite`, register a disposable target, link it, and exercise `task view`, `task send`, and Lite sessions. Verify a decodable screenshot, a browser response from a fixture page, and exact terminal output/file content. Discover or pin endpoint contracts from the service package. If the image lacks the required runtime or endpoint, report the preflight blocker.

For L5, use the current `task start <sandbox> --task-id <id> --query "..."` command. A small fixture site on the target can contain a text field, a submit button, and a predictable download. The agent enters a unique run marker, submits, and downloads the file. Use a verifier independent of the agent's narrative to check the resulting state and contents. Pin provider/model settings, bound steps/time/cost, and retain failures. L4 gives deterministic service coverage; L5 separately evaluates model-driven execution.

```text
Create fixture with unique marker
              |
         Start task
              |
        Wait for outcome
              |
    +---------+-----------+----------------+
    |                     |                |
Persisted task       Actual UI/file    Tool events/logs
state/result         postcondition     and screenshots
    |                     |                |
    +---------------------+----------------+
                          |
              All required checks agree?
                    /           \
                  yes            no
                   |              |
                  PASS      FAIL with evidence
```

A task marked completed with a missing download fails. An HTTP response or zero process exit alone does not establish workflow success. Add negative cases for unavailable targets, bad service credentials, provider errors, task stop, and a paused/resumed task. Use a deliberately long fixture for cooperative control assertions and verify that no new tool effects occur after stop acknowledgement; an already running action needs a separately defined contract.

Keep target coverage economical through an explicit coverage list.

```text
Every qualified full-workflow host ---> selected provider + same Linux amd64 target

Linux amd64 reference host ----------> OpenAI + Anthropic + local inference

Linux amd64 host --------------------> Linux arm64 target
Linux amd64 host --------------------> Windows desktop target
WSL2 amd64 host ---------------------> Windows desktop target

Selected Linux/macOS hosts ----------> local Multipass lifecycle
Each claimed container architecture -> default runtime, Lite, Codex checks
```

This checks every host against a common reference, then expands the target and runtime boundaries. Add host/target combinations when a distinct network path or a defect justifies them. The macOS Intel row joins full-workflow coverage only after its dependency blocker is resolved. Start WSL target provisioning with BYOVM/SSH; qualify local Multipass separately before advertising it there. Windows targets need a prepared interactive desktop and reliable reset between runs.

Codex is a separate runtime capability because the CLI exposes a separate image choice. Schedule a bounded task and expected-output check on each container architecture where it is claimed supported. Do not infer that a default-runtime task proves the Codex image. Parser-enabled workflows, alternate Docker backends, `/mnt/c` workspaces, standalone gateway mode, and additional OS versions are explicit variants; add them according to support scope and observed defects.

Schedule cheap and expensive checks differently.

```text
PULL REQUEST                  NIGHTLY / TARGETED          RELEASE CANDIDATE
---------------------------   -------------------------  ---------------------
Build all four artifacts      Qualified host lifecycle   Freeze commit + inputs
Native CLI tests where        Real provider matrix        Build/package once
  runners are provisioned     Target/runtime variants    Install those archives
Provider contract fixtures    Lite and full tasks         Selected-provider smoke
Lint/vet/dependency checks     Recovery/persistence       Required capabilities
Installer/packaging checks     Clean install + upgrade    Evidence + cleanup gate
Contract/negative tests        Actual WSL environment     Publish tested artifacts
```

Run shared lint/docs checks once; native runtime checks run on their actual OS/CPU. Add a Linux race-test lane for concurrency-sensitive packages with the required cgo/toolchain configuration; the current Go job sets `CGO_ENABLED=0`. A Linux job under `act` is useful for Linux coverage but does not qualify macOS or WSL behavior. Provision macOS jobs with the required launchd GUI user domain, and WSL jobs inside an actual Windows/WSL installation. Match test resource size to the intended user setup rather than relying only on unusually large runners.

Use dedicated test accounts and scoped resources. Serialize jobs sharing a Docker daemon, service-manager user, Multipass host, or desktop target unless isolation is proven. Giving jobs different filesystem directories alone does not isolate all these resources. A Mac needs host paths shared into Colima for bind mounts. Credentials remain outside artifacts; redact state/logs before publishing evidence. If external PRs become supported, keep their code out of persistent credentialed runners.

The current release workflow starts on `release.published`. To enforce a gate before publication, change the later implementation to candidate creation followed by verification and promotion:

```text
Selected commit + resolved dependencies
                  |
         Package candidate archives
                  |
         Verify exact archive hashes
                  |
   +--------------+----------------------+
   |                                     |
Required capabilities passed      Failed / blocked / not run
Evidence and cleanup complete            |
   |                                 Hold candidate
Promote the same artifacts
   |
Publish with precise support scope
```

Changing an artifact or dependency invalidates the affected evidence. A successful rerun must preserve the original failure and its classification; do not automatically retry product failures until green. Pin the supported profile list for each candidate. Staged qualification permits a release with narrower, explicit support; a promise of full support on all five requires every full-workflow row to pass.

Every run should produce a compact evidence bundle.

```text
<run-id>/
  environment.json       OS/CPU, service manager, Docker, versions and digests
  results.json           profile, test ID, stage, outcome, reason, timings
  junit.xml              CI integration
  commands.log           commands, timestamps and exits; secrets redacted
  gateway/               sanitized identity, lifecycle and process evidence
  task/                  status, result, events and logs
  artifacts/             screenshots, downloads and verifier results
  cleanup.json           resource IDs created, removed and still present
```

Capture evidence before cleanup. Cleanup failure remains visible even when assertions pass, and blocks qualification of the cleanup capability. A watchdog may clean abandoned resources only after matching recorded ownership; it must not destroy unrelated developer resources. Keep model/provider failure separate from infrastructure failure while treating either as incomplete required verification.

Implement this in small steps with concrete completion criteria.

```text
1. Support contract and runner inventory
   Five families visible; exact profiles; Intel scope; dependency inventory
                            |
2. Artifact, native CLI, and provider-contract coverage
   Four archives; installer; native tests; OpenAI/Anthropic/local mock upstreams
                            |
3. Live inference provider qualification
   Real OpenAI, Anthropic, and pinned local endpoint through router and sandbox
                            |
4. Linux amd64 reference workflow
   Existing lifecycle suite + real link/Lite + full task + cleanup evidence
                            |
5. Linux arm64, macOS arm64, WSL2 qualification
   Same fixtures/assertions; explicit OS/backend variants; archived outcomes
                            |
6. Broader target/runtime/recovery coverage
   Windows/arm64 targets; Codex; Multipass; restart and upgrade scenarios
                            |
7. Release promotion gate and published support status
   Test exact candidate artifacts before publication; retain evidence
```

Give each phase an owner and estimate only after runner access and baseline duration are measured. Intel dependency resolution can proceed alongside the other phases; its blocked capabilities stay visible. Bootstrap with one verified run per profile, then establish repeatability before claiming support; choose the repeat count and timeout from measured runs rather than treating an arbitrary number as reliability proof.

The current implementation declares platform and provider dimensions under `live_tests/verification/`, runs credential-free provider contracts in the native jobs, and keeps live inference separate. The [trusted live-inference guide](live-inference-ci.md) defines the required setup and execution contract. Remaining implementation belongs in suite entrypoints alongside `live_tests/managed_gateway_e2e.sh`, a dedicated trusted live workflow, and candidate/promotion changes in `.github/workflows/release.yml`. Keep the support page derived from the declared profile scope and verified run metadata.

The release policy is agreed. The decisions to settle next are available physical/virtual runners, the first macOS versions and Docker backends, and whether the next public release promises Codex and all three desktop target families. My proposed starting configurations are Ubuntu 24.04/Docker Engine, macOS Apple Silicon/Colima, WSL2/Docker Desktop, a common Linux target, and explicit limited support for Intel until its dependency gap is resolved.
