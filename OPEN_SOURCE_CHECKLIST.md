# Open source readiness checklist

This checklist applies to the current GitHub migration branch. Completed items describe this branch, not the previous GitHub snapshot. NVIDIA's formal open-source and release reviews remain required.

## Ownership and governance

- [x] Import community policies and GitHub issue and pull-request templates.
- [ ] Confirm named maintainers and GitHub handles in `MAINTAINERS.md`.
- [ ] Add `.github/CODEOWNERS` after teams and ownership paths are confirmed.
- [ ] Configure branch protection, required checks, external pull-request restrictions, and review permissions.
- [ ] Confirm the public repository URL, description, topics, and support policy.

## Licensing and dependencies

- [x] Import the Apache License 2.0 and project notice.
- [ ] Confirm outbound licensing and complete NVIDIA legal review.
- [ ] Add or review SPDX identifiers and sidecars for NVIDIA-authored files.
- [x] Refresh Go and npm dependency inventories from the current source and lock files; include missing separately installed components.
- [x] Collect upstream notices for the configured Go 1.26.7 release toolchain, declared Go modules, and vendored browser code.
- [ ] Resolve and review distribution-specific license entries, OS image packages, and transitive Python dependencies for each shipped image.
- [x] Include legal files, dependency inventories, and the collected license tree in GitHub release packaging; validate the generated archives before publication.
- [ ] Review binary assets, video, Git LFS use, development images, and container features for redistribution.
- [ ] Run source, secret, credential, personal-data, binary, and license scans on the final tree and history.

## Internal dependencies and public usability

- [x] Use GHCR for the default native agent image and GitHub Releases for VM service packages.
- [x] Select the official GHCR Codex image tag `v0.0.2-codex`.
- [ ] Replace or clearly document internal model endpoint defaults and environment-specific parser deployments.
- [ ] Publish or mirror agent images and signatures while preserving mandatory image verification.
- [x] Resolve VM service packages from GitHub Releases while preserving required archive/manifest verification.
- [ ] Publish service archives with their original signed manifests and validate a live GitHub deployment.
- [x] Update installer download paths and release packaging for GitHub assets; verify publication and live installation before release.
- [ ] Review historical docs, fixtures, help text, and logs for internal URLs and environment-specific assumptions.
- [ ] Document and test a fully public setup using available images, signed services, and model providers.

## GitHub delivery

- [x] Import GitHub Actions CI and release workflow templates.
- [x] Retain the cognitive-complexity limit of 15 and documentation dependency checks.
- [x] Import Dev Container configuration and local `act` instructions.
- [ ] Validate GitHub-hosted CI on the current codebase.
- [ ] Configure the release workflow's self-hosted runner labels and permissions.
- [x] Import and refresh the inventories and license tree required by release packaging.
- [ ] Validate the four Linux/macOS x86-64/ARM64 release archives and checksums.
- [ ] Configure release provenance and signing.
- [ ] Decide whether and how to publish the documentation site on GitHub Pages.
- [x] Remove GitLab CI configuration and CI-only Sonar jobs; retain GitHub Actions workflows.

## Validation

Run the current Go tests, vet, build, lint, complexity checks, documentation audit, dependency regression checks, and documentation build before publication. Exercise the public signed-image and service-package paths separately. Importing these templates does not establish release readiness or complete a security assessment.

For local CLI archive and installer qualification, run `go run ./tools/releasecheck -mode all` with the release workflow's Go toolchain. See [Local release qualification](README.md#local-release-qualification) for coverage and JSON evidence. Hosted-runner and published-download validation remain separate checks.
