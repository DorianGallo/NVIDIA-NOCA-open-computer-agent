# Third-party license files

This directory contains license, notice, attribution, and patent files for third-party software in NeMoCUA CLI release artifacts. It also includes reference collections for the separate NeMoCUA services and agent image builds.

| Path | Content |
| --- | --- |
| [`go-stdlib/go1.26.10/`](go-stdlib/go1.26.10/) | Go 1.26.10 runtime and standard-library license, patent grant, and applicable third-party notices for the Linux and macOS release targets. |
| [`go/`](go/) | Verbatim license, notice, and patent files for modules declared in the current `go.mod`. Paths include the module name and pinned version. The Windows-only `go-localereader` module declares MIT in its retained README rather than a separate license file. |
| [`vendor/noVNC/`](vendor/noVNC/) | noVNC attribution plus MPL-2.0 and applicable BSD and pako MIT license texts. |
| [`vendor/regenerator-runtime/`](vendor/regenerator-runtime/) | MIT license for regenerator-runtime code present in generated noVNC bundles. |
| [`vendor/babel/`](vendor/babel/) | MIT license for Babel helper code present in generated noVNC bundles. |
| [`npm/`](npm/README.md) | Upstream license files and bundled notices for documentation dependencies, with a coverage table for all 11 current lockfile entries. BAML’s wrapper license conflict and the native packages’ missing license texts are documented explicitly. |
| [`services/`](services/FULL_RELEASE_REVIEW.md) | Python, native-library, Rust, runtime, and data notices identified in all three services v0.1.0 archives, with artifact coverage, source provenance, and separate Rust source-reference records. The original ten-finding review is retained. Version/license gaps, approvals, source delivery, and service archive packaging remain open. |
| [`agent_image/`](agent_image/README.md) | Current Ubuntu 24.04 agent layer additions for Linux AMD64 and ARM64: 36 added OS packages and 64 runtime Python distributions per platform, their notices, SPDX definitions, and in-container source references, plus native component evidence. Unchanged base packages are excluded from the additions inventory. See `agent/docs/container-publishing.md` for the NVIDIA-hosted base sources. |

The component and version inventory is maintained in [`THIRD_PARTY_DEPENDENCIES.csv`](../../THIRD_PARTY_DEPENDENCIES.csv). Documentation-site npm dependencies are separately inventoried in [`THIRD_PARTY_NPM_DEPENDENCIES.csv`](../../THIRD_PARTY_NPM_DEPENDENCIES.csv); their executables are not included in CLI release archives, but the collected notice records are. See [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md) for the inventory scope, separate installations, and distribution-specific license records.
