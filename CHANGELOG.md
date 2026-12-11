# Changelog

Record notable NOCA changes here. Release entries should correspond to published versions.

## Unreleased

### Added

- GitHub issue and pull-request templates and community policies from the previous repository.
- Apache License 2.0, a project notice, refreshed Go/npm dependency inventories, and upstream third-party license files.
- GitHub Actions CI and release workflow templates.
- A Dev Container and local `act` configuration and instructions.
- A readiness checklist for the current GitHub migration.

### Changed

- Publish native/Lite agent images to `ghcr.io/nvidia/noca` and signatures to `ghcr.io/nvidia/noca/signatures`. Update native CLI defaults and document access for both packages. The separately published pinned Codex image keeps its existing location.

- Require Go 1.26.12 and update `golang.org/x/net` to v0.64.0 (with `golang.org/x/crypto` v0.60.0) to address GO-2026-7049, GO-2026-7051, and GO-2026-7052. Refresh the matching distribution notices and inventories.

- Use NVIDIA Open Computer Agent (NOCA) as the public project name.
- Rename the CLI commands to `noca` and `noca-agent`, CLI release archives to `noca_<version>_<os>_<arch>.tar.gz`, and the local agent skill to `noca-cli`. Update installers, help, and command examples. Existing configuration paths, environment variables, Python package names, and container registry locations stay the same.

- Added SPDX headers to NVIDIA-authored source files while preserving third-party licenses.
- Moved VM service-package discovery and downloads to GitHub Releases, including optional GitHub authentication and prerelease selection.
- Retained mandatory signed-package verification, all service target platforms, cache locking, and the AWS/S3 path.
- Removed obsolete service-package endpoint documentation and the signature verifier's dependency on a specific CI build provider.
- Removed GitLab CI jobs and their CI-only Sonar configuration and historical plans; GitHub Actions provides CI and CLI release packaging.

### Migration status

Public agent-image access, installers, distribution-specific and image dependency reviews, and live release validation are still pending. VM service packages resolve from GitHub and require signed manifests. GitHub Actions provides CI and release packaging; the existing installer URLs and legacy image registries remain separate migration work.
