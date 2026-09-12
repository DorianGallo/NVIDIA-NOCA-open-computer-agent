# Trusted live-inference verification

This guide defines how NeMoCUA should verify real OpenAI, Anthropic, and local inference without exposing provider credentials to ordinary pull-request jobs. It is the implementation contract for the `live_inference` capability in the [platform verification plan](platform-verification-plan.md).

The current [CI workflow](../.github/workflows/ci.yml) runs credential-free router contracts. It does not contact provider endpoints, and [the native verifier](../live_tests/verification/README.md) must continue to report `live_inference` as `not_run` or `blocked`. A future trusted workflow and live verifier will implement the steps below. Do not treat this guide as evidence that those live checks already exist or pass.

## Verification boundaries

Keep deterministic contract coverage and real-provider coverage as separate gates.

```text
UNTRUSTED OR ROUTINE CHANGE                         TRUSTED LIVE EXECUTION

pull request / push                                manual / nightly / candidate
          |                                                    |
          v                                                    v
credential-free CI                                 protected GitHub Environment
          |                                                    |
          +--> mock OpenAI upstream                            approval
          +--> mock Anthropic upstream                          |
          +--> mock local upstream                              v
          |                                          provider-specific job
          v                                                    |
protocol and error contracts                         real endpoint and model

Result: provider_contracts                          Result: live_inference
```

Both results matter. Contract tests cover translation, streaming, tools, error handling, and negative cases deterministically. Live checks cover actual credentials, model availability, provider behavior, network reachability, and the complete routing path. Removing either layer creates a gap.

Real verification has two distinct request paths:

```text
PATH A -- provider and host-router check

live verifier --> 127.0.0.1:8090/v1 --> NeMoCUA router --> provider API


PATH B -- managed inference path

live verifier --> OpenShell sandbox --> inference.local --> host router
                                                        |
                                                        v
                                                   provider API
```

Path A is the minimum provider check. Path B is required before claiming that a platform supports managed live inference. The router's synthetic `nemocua/_probe` response is only a reachability prerequisite; it never counts as a provider response.

## Provision provider identities

Use identities created for CI. Do not use a maintainer's personal API key.

### OpenAI

1. Create a dedicated OpenAI API project for NeMoCUA verification.
2. Create a project service account and save its key when it is first displayed.
3. Restrict the key to the endpoints needed by the live test.
4. Allow only the chosen verification model where project controls permit it.
5. Configure project rate and spending limits appropriate for bounded smoke tests.

OpenAI documents project service accounts, restricted project keys, model limits, and spending controls in [Managing projects in the API platform](https://help.openai.com/en/articles/9186755).

### Anthropic

1. Create or select a dedicated Anthropic Console workspace for verification.
2. Create an API key for that workspace.
3. Fund or limit the workspace for the expected nightly and release-candidate traffic.
4. Select an active model and keep the model ID in GitHub configuration rather than workflow source.

See Anthropic's [API and Console guidance](https://support.anthropic.com/en/collections/9811457-using-the-api-api-console).

### Local inference

Local inference needs no provider key. Provision a dedicated runner with a pinned OpenAI-compatible server and model. Record the server name, server version or image digest, model name, model digest when available, hardware, and base URL.

```text
DEDICATED LOCAL RUNNER

GitHub runner service
        |
        +--> NeMoCUA router --> 127.0.0.1:<port>/v1
        |                              |
        |                              v
        |                     pinned local server
        |                              |
        |                              v
        +---------------------- pinned local model
```

A Multipass VM can host this runner. Give it the custom label `nemocua-live`, keep the model outside the repository, and prevent unrelated repository workflows from selecting it. Prefer an ephemeral runner or reset the VM after each credentialed run. If the local server is shared, serialize jobs with a workflow concurrency group.

## Configure GitHub Environments

Create two GitHub Environments under **Settings > Environments**:

- `live-inference-cloud` protects OpenAI and Anthropic credentials.
- `live-inference-local` protects access to the dedicated local runner and stores non-secret endpoint configuration.

For `live-inference-cloud`:

1. Add required maintainers or a maintainer team as reviewers.
2. Enable **Prevent self-review** where the repository policy permits it.
3. Restrict deployment branches to `main` and approved release tags for automatic runs.
4. Require explicit review before any optional pull-request run can access the environment.
5. Add `OPENAI_API_KEY` and `ANTHROPIC_API_KEY` as environment secrets.
6. Add `OPENAI_MODEL` and `ANTHROPIC_MODEL` as environment variables.

For `live-inference-local`:

1. Apply the same reviewer and branch restrictions.
2. Add `LOCAL_INFERENCE_BASE_URL` and `LOCAL_MODEL` as environment variables.
3. Do not add a placeholder local API key.

GitHub environment secrets become available only to jobs that reference the environment and pass its protection rules. See [Managing environments](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments) and [Using secrets in GitHub Actions](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets).

Required reviewers also gate scheduled jobs, so a nightly run using `live-inference-cloud` will wait for approval. If the project later needs unattended nightly checks, create a separate `live-inference-nightly` environment restricted to `main`, omit pull-request merge refs from its deployment policy, and rely on protected-branch review for changes to the workflow and every script it executes. Keep `live-inference-cloud` as the approval-gated environment for manual or candidate runs.

The GitHub CLI prompts for each secret value when `--body` is omitted. Run these commands from an authenticated maintainer shell. Do not paste keys into command arguments, shell history, issues, pull requests, or chat.

```bash
gh auth status

gh secret set OPENAI_API_KEY \
  --env live-inference-cloud \
  --repo NVIDIA/NemoCUA

gh secret set ANTHROPIC_API_KEY \
  --env live-inference-cloud \
  --repo NVIDIA/NemoCUA
```

Set model IDs and the local base URL as variables because they are operational configuration rather than credentials:

```bash
gh variable set OPENAI_MODEL \
  --env live-inference-cloud \
  --repo NVIDIA/NemoCUA \
  --body '<approved-openai-model>'

gh variable set ANTHROPIC_MODEL \
  --env live-inference-cloud \
  --repo NVIDIA/NemoCUA \
  --body '<approved-anthropic-model>'

gh variable set LOCAL_INFERENCE_BASE_URL \
  --env live-inference-local \
  --repo NVIDIA/NemoCUA \
  --body 'http://127.0.0.1:<port>'

gh variable set LOCAL_MODEL \
  --env live-inference-local \
  --repo NVIDIA/NemoCUA \
  --body '<pinned-local-model>'
```

Confirm names and update timestamps without reading secret values:

```bash
gh secret list --env live-inference-cloud --repo NVIDIA/NemoCUA
gh variable list --env live-inference-cloud --repo NVIDIA/NemoCUA
gh variable list --env live-inference-local --repo NVIDIA/NemoCUA
```

## Trusted workflow design

Implement live verification in a separate `.github/workflows/live-inference.yml`. Do not add cloud keys to the ordinary native matrix in `ci.yml`.

```text
EVENT                         PROVIDERS                 EXPECTED SCOPE

pull_request             --> none                      contracts only
workflow_dispatch        --> selected or all           explicit reviewed run
nightly schedule         --> OpenAI + Anthropic + local reference Linux
release candidate        --> selected provider on every claimed platform
```

Use separate jobs for OpenAI and Anthropic so each job receives only the key it uses. The local job should receive no cloud secret.

```yaml
name: Live inference

on:
  workflow_dispatch:
  schedule:
    - cron: "30 2 * * *"

permissions:
  contents: read

concurrency:
  group: live-inference
  cancel-in-progress: false

jobs:
  openai:
    runs-on: ubuntu-24.04
    environment: live-inference-cloud
    timeout-minutes: 20
    env:
      OPENAI_API_KEY: ${{ secrets.OPENAI_API_KEY }}
      LIVE_MODEL: ${{ vars.OPENAI_MODEL }}
    steps:
      - uses: actions/checkout@v5
      - uses: actions/setup-go@v6
        with:
          go-version: "1.26.7"
      - run: >
          python3 live_tests/verification/live_inference.py
          --provider openai
          --model "$LIVE_MODEL"
          --output test-results/live/openai

  anthropic:
    runs-on: ubuntu-24.04
    environment: live-inference-cloud
    timeout-minutes: 20
    env:
      ANTHROPIC_API_KEY: ${{ secrets.ANTHROPIC_API_KEY }}
      LIVE_MODEL: ${{ vars.ANTHROPIC_MODEL }}
    steps:
      - uses: actions/checkout@v5
      - uses: actions/setup-go@v6
        with:
          go-version: "1.26.7"
      - run: >
          python3 live_tests/verification/live_inference.py
          --provider anthropic
          --model "$LIVE_MODEL"
          --output test-results/live/anthropic

  local:
    runs-on: [self-hosted, linux, nemocua-live]
    environment: live-inference-local
    timeout-minutes: 20
    env:
      LOCAL_INFERENCE_BASE_URL: ${{ vars.LOCAL_INFERENCE_BASE_URL }}
      LIVE_MODEL: ${{ vars.LOCAL_MODEL }}
    steps:
      - uses: actions/checkout@v5
      - run: >
          python3 live_tests/verification/live_inference.py
          --provider local
          --base-url "$LOCAL_INFERENCE_BASE_URL"
          --model "$LIVE_MODEL"
          --output test-results/live/local
```

This YAML is a design template. `live_tests/verification/live_inference.py` must be reviewed and committed before enabling the workflow. The implementation should create temporary NeMoCUA state, configure exactly one provider and route, start the router, execute the required requests, save redacted evidence, stop owned processes, and leave unrelated state untouched.

Never use `pull_request_target` to check out and execute pull-request code with these secrets. GitHub does not pass Actions secrets to workflows triggered from forks, but same-repository pull requests can still change scripts that a secret-bearing job executes. Keep automatic pull-request jobs keyless; if maintainers later enable live PR checks, require environment approval after reviewing the complete executable diff. See GitHub's [secret-type restrictions](https://docs.github.com/en/code-security/reference/secret-security/secret-types) and [secure-use reference](https://docs.github.com/en/actions/reference/security/secure-use).

## Live verifier steps

The live verifier should use a unique, non-secret marker such as `NEMOCUA_LIVE_<run-id>_<provider>`. Bound every request by timeout, output tokens, retries, and cost.

```text
Generate unique marker
          |
          v
Validate provider inputs without printing them
          |
          v
Create isolated NeMoCUA home and router config
          |
          v
Start router and wait for health
          |
          +--> direct routed request ------------+
          |                                      |
          +--> inference.local routed request ---+  when platform supports it
                                                 |
                                                 v
                              response contains expected marker
                                                 |
                         +-----------------------+-----------------------+
                         |                       |                       |
                   router telemetry       provider/model ID       request status
                         |                       |                       |
                         +-----------------------+-----------------------+
                                                 |
                                      redact and save evidence
                                                 |
                                      stop owned resources
                                                 |
                                      cleanup assertion passes
```

For each provider, require:

- The expected provider type, model, base-URL origin, and request path.
- A successful upstream status and a non-empty model response.
- The unique marker in the parsed response, not only in request logs.
- A matching router telemetry entry with status and latency.
- For managed qualification, evidence that the request entered through `inference.local`.
- No raw authorization header, API key, provider response headers, or complete environment dump in evidence.

OpenAI should exercise `/v1/chat/completions` and `/v1/responses` when the configured model supports both. Anthropic should enter through NeMoCUA's OpenAI-compatible route and prove translation to `/v1/messages`. Local inference should use the same OpenAI-compatible route and record the pinned server and model versions.

## Outcomes and evidence

Classify the stage and cause rather than reducing every problem to a failed model call.

```text
CONDITION                                      OUTCOME

secret or required runner unavailable      -> blocked: provisioning
401 / 403 from provider                    -> failed: provider authentication
unknown or retired model                   -> failed: provider configuration
429 or provider outage                     -> blocked: external provider
router request malformed or wrong path     -> failed: router integration
direct route passes, inference.local fails -> failed: managed inference path
response lacks marker                      -> failed: response assertion
cleanup leaves owned resources             -> failed: cleanup
all required assertions agree              -> passed
```

Retain the original failed attempt when a retry later passes. A green retry must not erase whether the earlier cause was the product, infrastructure, credentials, or the external provider.

```text
test-results/live/<run-id>/<provider>/
  environment.json     runner, OS/CPU, commit, workflow event
  provider.json        provider type, redacted origin, model, protocol
  results.json         request-path outcomes and failure classification
  telemetry.json       matching sanitized router metrics
  commands.log         bounded commands with credentials redacted
  junit.xml            CI result integration
  cleanup.json         owned resources created, removed, and remaining
```

Upload evidence with short retention and `if: always()`. Treat GitHub's automatic masking as a fallback; transformed credentials may not always be masked. The verifier must perform its own redaction and must never enable shell tracing around credentialed commands.

## Rotation and incident response

Rotate both cloud keys on a regular schedule and immediately after unexpected exposure or unexplained usage. Update one environment secret, run the provider-specific live job, then revoke the old key. Review provider usage by the dedicated project or workspace and GitHub environment deployment history. Remove unused secrets and runner access instead of leaving disabled workflow code with active credentials.

The rollout is ready when all of the following are true:

```text
[ ] dedicated OpenAI project/service account and restricted key
[ ] dedicated Anthropic workspace/key
[ ] protected cloud and local GitHub Environments
[ ] pinned local server/model on a dedicated runner
[ ] reviewed live_inference.py with redaction and cleanup tests
[ ] separate trusted live workflow
[ ] one successful reference-Linux run for all three providers
[ ] one successful inference.local run on each claimed platform
[ ] evidence reviewed before support status changes
```
