# Third-party notices

NeMoCUA uses third-party open-source software. Direct Go modules, runtime tools, system packages, and selected Python packages are inventoried in [THIRD_PARTY_DEPENDENCIES.csv](THIRD_PARTY_DEPENDENCIES.csv).

Each dependency remains subject to its own license terms. The inventory is provided for attribution and open-source review readiness; it is not a replacement for the license and notice files distributed by those projects or included with their binary packages.

The repository also contains vendored browser assets under `internal/vmdashboard/assets/vendor/`. Their upstream license files and headers must be retained when those assets are redistributed. A final release review must verify that all transitive and vendored dependencies, generated bundles, container images, and runtime-installed packages are covered by the published notices.

The development environment uses the Microsoft Dev Containers Go image and maintained Dev Containers features for Node.js, Docker-outside-of-Docker, and GitHub CLI. These components are distributed under the MIT License together with the licenses of software installed into the image. The image installs `nektos/act` under its MIT License for local GitHub Actions execution.
