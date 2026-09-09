# Third-party license files

This directory contains license, notice, attribution, and patent files for third-party software distributed as part of NeMoCUA CLI release artifacts.

| Path | Content |
| --- | --- |
| [`go-stdlib/go1.26.7/`](go-stdlib/go1.26.7/) | Go 1.26.7 runtime and standard-library license, patent grant, and applicable third-party notices for the Linux and macOS release targets. |
| [`go/`](go/) | Verbatim files from the module roots of every Go dependency compiled into the Linux and macOS CLI binaries. Paths include the module name and pinned version. |
| [`vendor/noVNC/`](vendor/noVNC/) | noVNC attribution plus MPL-2.0 and applicable BSD and pako MIT license texts. |
| [`vendor/regenerator-runtime/`](vendor/regenerator-runtime/) | MIT license for regenerator-runtime code present in generated noVNC bundles. |
| [`vendor/babel/`](vendor/babel/) | MIT license for Babel helper code present in generated noVNC bundles. |

The component and version inventory is maintained in [`THIRD_PARTY_DEPENDENCIES.csv`](../../THIRD_PARTY_DEPENDENCIES.csv). Documentation-site npm dependencies are separately inventoried in [`THIRD_PARTY_NPM_DEPENDENCIES.csv`](../../THIRD_PARTY_NPM_DEPENDENCIES.csv); those packages are not included in CLI release archives.
