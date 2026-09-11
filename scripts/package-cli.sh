#!/usr/bin/env bash

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

if [[ "$#" != 4 ]]; then
  echo "Usage: bash scripts/package-cli.sh <version> <linux|darwin> <amd64|arm64> <output-directory>" >&2
  exit 1
fi

build_version="$1"
target_os="$2"
target_arch="$3"
output_directory="$4"
if [[ ! "$build_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-dev-v[0-9]+)?$ ]]; then
  echo "Unsupported CLI version: $build_version" >&2
  exit 1
fi
case "$target_os/$target_arch" in
  linux/amd64|linux/arm64|darwin/amd64|darwin/arm64) ;;
  *) echo "Unsupported CLI platform: $target_os/$target_arch" >&2; exit 1 ;;
esac

mkdir -p "$output_directory"
output_directory="$(cd "$output_directory" && pwd)"
repository_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repository_root"
build_commit="$(git rev-parse HEAD)"
build_date="${NEMOCUA_BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
archive_name="nemocua_${build_version}_${target_os}_${target_arch}.tar.gz"
package_directory="$(mktemp -d)"
trap 'rm -rf "$package_directory"' EXIT

build_flags="-s -w -X github.com/nvidia/nemocua-cli/internal/buildinfo.Version=${build_version} -X github.com/nvidia/nemocua-cli/internal/buildinfo.Commit=${build_commit} -X github.com/nvidia/nemocua-cli/internal/buildinfo.Date=${build_date}"
CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" \
  go build -trimpath -ldflags "$build_flags" -o "$package_directory/nemocua" .
chmod 0755 "$package_directory/nemocua"
cp LICENSE NOTICE THIRD_PARTY_NOTICES.md THIRD_PARTY_DEPENDENCIES.csv \
  THIRD_PARTY_NPM_DEPENDENCIES.csv "$package_directory/"
cp -R third_party "$package_directory/"
tar -C "$package_directory" -czf "$output_directory/$archive_name" \
  nemocua LICENSE NOTICE THIRD_PARTY_NOTICES.md THIRD_PARTY_DEPENDENCIES.csv \
  THIRD_PARTY_NPM_DEPENDENCIES.csv third_party
printf '%s\n' "$output_directory/$archive_name"
