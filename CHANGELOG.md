# Changelog

All notable changes to NeMoCUA will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and releases should use semantic versioning where practical.

## [Unreleased]

### Added

- Initial GitHub repository migration scaffolding, community documentation, GitHub Actions CI, and local `act` configuration.
- A Dev Container for Go, documentation, Docker, and local CI development.

### Changed

- Managed sandbox creation now pulls agent images directly from `ghcr.io/nvidia/nemocua` using Docker's existing credentials.
- VM service packages now resolve and download from `NVIDIA/NemoCUA` GitHub Releases with release-asset SHA-256 verification and optional reuse of the active GitHub CLI login while the repository is private.
- CLI and agent-skill installers now download from the public `NVIDIA/NemoCUA` GitHub repository.

### Removed

- Legacy CI/CD and Sonar pipeline configuration.
