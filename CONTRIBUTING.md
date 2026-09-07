# Contributing to NeMoCUA

Thank you for your interest in NeMoCUA. By participating, you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).

Do not report security vulnerabilities in public issues or pull requests. Follow [SECURITY.md](SECURITY.md) instead.

## Before you start

Open or find a GitHub issue before undertaking a substantial feature, architecture change, new dependency, distribution change, or public artifact. This gives maintainers a chance to confirm scope and open-source review requirements.

Keep pull requests focused. Update tests when behavior changes and update documentation when user-visible behavior, configuration, or prerequisites change.

## Development setup

Prerequisites are Go 1.26.1 or newer, Git, and Node.js 20 or newer when changing `hosted_docs/`. Runtime workflows may also require Docker, OpenShell, Multipass, credentials, and access to external services.

```bash
git clone https://github.com/<your-github-user>/NemoCUA.git
cd NemoCUA
git remote add upstream https://github.com/NVIDIA/NemoCUA.git
git checkout -b <short-branch-name>
```

For a preconfigured environment, open the checkout in the repository's [Dev Container](docs/dev-container.md). It includes the required Go and Node.js toolchains, Docker tooling, GitHub CLI, and `act`.

## Validate your change

Run the checks relevant to your change:

```bash
go test ./...
go vet ./...
go build ./...
```

For documentation-site changes:

```bash
npm --prefix hosted_docs ci
npm --prefix hosted_docs run build
```

You can run the GitHub Actions workflow locally with `act pull_request`; see [docs/local-github-actions.md](docs/local-github-actions.md).

Before submitting, also run:

```bash
git diff --check
```

## Pull requests

- Use a clear title such as `fix(router): handle missing provider config`.
- Explain the problem, the solution, and how you tested it.
- Call out security, compatibility, dependency, and distribution effects.
- Never include secrets, private certificates, credentials, internal logs, or sensitive environment details.
- Ensure every commit carries a Developer Certificate of Origin sign-off by using `git commit -s`.

By signing off a commit, you certify the [Developer Certificate of Origin](https://developercertificate.org/).

## Public-repository writing

Repository content must be understandable and safe for a public audience. Replace internal URLs, project names, ticket identifiers, host names, credentials, and workspace paths with public or generic descriptions unless they are an explicitly reviewed part of the product's public interface.

If a contribution changes dependencies or distributed third-party content, update [THIRD_PARTY_DEPENDENCIES.csv](THIRD_PARTY_DEPENDENCIES.csv) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
