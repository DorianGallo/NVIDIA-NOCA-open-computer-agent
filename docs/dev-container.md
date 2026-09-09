# Develop in a container

The repository includes a Dev Container with Go 1.26.7, Node.js 20, GitHub CLI, Docker CLI, Docker Compose, and `act` 0.2.89. The image supports both amd64 and arm64 hosts.

## Open with VS Code

Install Docker and the VS Code Dev Containers extension, open the repository, and run **Dev Containers: Reopen in Container** from the command palette.

The first build downloads the development image and features. After the container starts, the setup command downloads Go modules and installs the locked Docusaurus dependencies.

## Open from the command line

With the Dev Container CLI installed:

```bash
devcontainer up --workspace-folder .
devcontainer exec --workspace-folder . bash
```

## Validate the environment

Run these commands inside the container:

```bash
go version
node --version
docker version
act --version

go test ./...
npm --prefix hosted_docs run build
act pull_request
```

The Docker-outside-of-Docker feature forwards the host Docker socket. Consequently, `act` uses the host daemon and the host's native container architecture. The host must have a running Docker-compatible daemon and allocate at least 4 CPUs and 4 GB of memory.

## Documentation development

Start the documentation server inside the container:

```bash
npm --prefix hosted_docs run start -- --host 0.0.0.0
```

Port 3000 is forwarded automatically.

## Runtime limitation

The Dev Container is intended for source editing, unit tests, linting, documentation, and local GitHub Actions validation. Workflows that pass workspace paths through to host-side Docker containers can behave differently because the path inside the Dev Container may not exist on the Docker host. Run VM, OpenShell, and full sandbox integration workflows directly on a supported host when they depend on host paths, system services, Multipass, or local credentials.
