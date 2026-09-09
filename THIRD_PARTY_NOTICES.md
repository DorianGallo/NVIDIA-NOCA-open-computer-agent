# Third-party notices

NeMoCUA includes and uses third-party open-source software. Each third-party component remains subject to its own license terms; nothing in the NeMoCUA Apache License changes those terms.

## Content distributed with the CLI

The NeMoCUA executable statically incorporates the Go 1.26.7 runtime and standard library. The Go license, patent grant, and applicable notices retained from standard-library source used by the Linux and macOS release targets are distributed under [third_party/licenses/go-stdlib/go1.26.7](third_party/licenses/go-stdlib/go1.26.7/).

The executable also statically incorporates Go modules. The complete component/version inventory for the Linux and macOS release targets is in [THIRD_PARTY_DEPENDENCIES.csv](THIRD_PARTY_DEPENDENCIES.csv). Verbatim upstream license, notice, and patent files for those modules are distributed under [third_party/licenses/go](third_party/licenses/go/).

The VM dashboard contains vendored browser code under `internal/vmdashboard/assets/vendor/novnc/`:

- noVNC core code is licensed under MPL-2.0; some incorporated DES code carries BSD-style terms.
- pako code is licensed under the MIT License.
- generated bundles contain regenerator-runtime and Babel helper code licensed under the MIT License.

The embedded noVNC code is based on [`@novnc/novnc` 1.6.0](https://www.npmjs.com/package/@novnc/novnc/v/1.6.0), upstream commit [`a8dfd6a3ea3c74244f5ebdaa5a7f1023007a7820`](https://github.com/novnc/noVNC/tree/a8dfd6a3ea3c74244f5ebdaa5a7f1023007a7820). NeMoCUA modifies `lib/util/browser.js` to replace top-level `await` with asynchronous promise handling and generates `core/rfb.js` from the vendored `lib/` tree. Binary recipients can obtain the corresponding Source Code Form from the source archive for the matching NeMoCUA release tag on [NVIDIA/NemoCUA Releases](https://github.com/NVIDIA/NemoCUA/releases); within that source archive, see `internal/vmdashboard/assets/vendor/novnc/`.

The upstream copyright and license headers in those files are retained. The corresponding license and attribution files are distributed under [third_party/licenses/vendor](third_party/licenses/vendor/).

## Development, documentation, and runtime dependencies

The documentation site resolves its npm dependency graph from `hosted_docs/package-lock.json`. [THIRD_PARTY_NPM_DEPENDENCIES.csv](THIRD_PARTY_NPM_DEPENDENCIES.csv) records the package paths, pinned versions, and license metadata from that lock file. npm packages are downloaded from their upstream distributions and are not included in NeMoCUA CLI release archives.

System tools, container features, runtime prerequisites, and other separately installed software are inventoried in [THIRD_PARTY_DEPENDENCIES.csv](THIRD_PARTY_DEPENDENCIES.csv). They are not redistributed in NeMoCUA CLI release archives and remain subject to the license files supplied by their respective distributors.

## Release contents

Every NeMoCUA CLI release archive contains the executable together with `LICENSE`, `NOTICE`, this notice, the dependency inventories, and the complete `third_party/licenses/` tree.
