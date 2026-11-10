# Agent license and attestation audit

Reviewed on 2026-11-03 against source commit
`bdde46e2e40d584b3f801f0d81a712529c1112f4`.

## Source files and copyright headers

LICENSE, NOTICE, the public Cosign key, security assessments, and retained
license sidecars preserve their source attribution and evidence.
Production Python files and tests retain their original SPDX headers.

The source had 33 documentation, diagram, fixture, and public-key files without
SPDX headers or sidecars. Matching `.license` sidecars now identify NVIDIA's
copyright and Apache-2.0 terms. The corresponding file contents are unchanged.
Sidecars preserve fixture behavior, rendered diagrams, and public-key bytes.

`scripts/check-licenses.py` checks first-party headers and sidecars, retained
upstream notice hashes, and wheel metadata. Agent CI runs this check before tests
and after building the wheel. Upstream license texts are preserved verbatim and
are not given NVIDIA copyright headers.

## Wheel and container notices

The application package explicitly declares `Apache-2.0` through PEP 639 metadata.
Its wheel includes LICENSE, NOTICE, THIRD_PARTY_NOTICES.md, and supplemental
upstream license files with their source records. The container installs that
same wheel.

The first inspected Debian-based image had 66 installed Python distributions. Two
packages omitted license text files from both their wheels and source archives:
`fastmcp-slim` 4.1.6 and `logfire-api` 5.4.0. Their exact release-commit license
texts are now retained under `third_party/licenses/` and included in the agent
wheel. The Logfire MIT copyright and permission notice is retained. Immutable
commit URLs and SHA-256 hashes are recorded in `third_party/LICENSE_SOURCES.json`.
Other installed Python distributions already contained license or notice files.
Their presence is not a separate legal review of every incorporated component.

The repository-level agent collection now records only additions and updates
above the exact Ubuntu 24.04 base in the inspected AMD64 and ARM64 builds.
Unchanged approved-base packages are excluded from our added-software
source-delivery scope. Each platform adds 36 Ubuntu packages and 64 runtime
Python distributions. The final Dockerfile now collects matching sources, distribution patches,
native wheel libraries and Rust source closure inside the container. A validator
checks license expressions, source hashes, attribution, and base source coverage.
See [publishing evidence](container-publishing.md). Regenerate the record for
each released build.

## Signatures and attestations

The source repository contains a public Cosign key, retained without changes.
The source contains no tracked signed build attestations or image signatures.
Registry signatures are separate artifacts; copying a repository does not copy
them.

The GitHub agent workflow uses an NVCR read credential for the managed base
and builds local test images without signing keys, a publishing job, or signed
provenance. It explicitly disables BuildKit provenance. Local Docker
builds can produce unsigned BuildKit provenance by default; that is not a
verified release signature or a signed GitHub build attestation.

The [release workflow](../../.github/workflows/release.yml) signs and verifies
native platform manifests and their multi-platform index with Cosign before
publication. Those image signatures do not establish signed build provenance.
See [publishing evidence](container-publishing.md) for source delivery, signing,
and the records retained for each build.
