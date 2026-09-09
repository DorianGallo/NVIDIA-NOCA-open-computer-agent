# Open-source readiness checklist

This checklist records work that must be completed or explicitly accepted before the repository is made public. It is not a substitute for NVIDIA's formal open-source review.

## Ownership and governance

- [ ] Replace the placeholder in `MAINTAINERS.md` with approved names and GitHub handles.
- [ ] Add `.github/CODEOWNERS` after repository teams and ownership paths are confirmed.
- [ ] Confirm repository description, topics, Discussions policy, and issue permissions.
- [ ] Configure branch protection, required CI checks, external pull-request restrictions, and review requirements.

## Licensing and dependencies

- [x] Record Apache-2.0 as the approved outbound license for NVIDIA-authored source in the imported snapshot.
- [x] Add SPDX copyright/license identifiers to NVIDIA-authored source and sidecars for strict JSON files.
- [x] Include license and notice files for the Go runtime and standard library, compiled Go dependencies, and vendored browser code under `third_party/licenses/`.
- [x] Include project and third-party legal files in every CLI release archive.
- [x] Record NVIDIA OpenShell v0.0.106 consistently in runtime documentation and the dependency inventory.
- [ ] Review the hosted video and all other large or binary assets for redistribution rights and Git LFS availability.
- [ ] Review the Dev Container base image, maintained features, and pinned `act` tool as development-only dependencies.
- [ ] Run source, secret, credential, personal-data, binary, and license scans on the final commit history and tree.

## Internal dependencies and public usability

- [x] Pull sandbox images directly from `ghcr.io/nvidia/nemocua` using the user's existing Docker credentials.
- [x] Download VM service packages from `NVIDIA/NemoCUA` GitHub Releases without internal credential endpoints.
- [x] Replace the internal installer URLs with GitHub Releases and repository source archives.
- [ ] Review historical design documents, fixtures, tests, help text, and logs for internal URLs, identifiers, credentials, and environment-specific assumptions.
- [ ] Document a fully public end-to-end setup with public images, packages, model providers, and example configuration.

## GitHub delivery

- [x] Replace the legacy CI/CD validation with a GitHub Actions workflow.
- [x] Add native-architecture local CI instructions for `act`.
- [x] Add GitHub release automation for Linux and macOS amd64/arm64 archives and checksums.
- [ ] Add release provenance and signing.
- [ ] Decide whether and how to publish the Docusaurus site with GitHub Pages.
- [x] Update installation and agent-skill scripts for the public GitHub URL and GoReleaser asset layout.

## Validation notes

- `go test ./...`, `go vet ./...`, `go build ./...`, the documentation build, and `act pull_request` should pass before publication.
- Review and remediate the documentation dependency audit findings reported during this migration: 42 total (1 low, 13 moderate, 27 high, and 1 critical).
- Sandbox image distribution now uses GHCR. VM service-package distribution and other remaining internal defaults are still tracked above.
