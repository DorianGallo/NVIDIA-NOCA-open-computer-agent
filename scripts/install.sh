#!/bin/sh

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -eu

base_url="${NEMOCUA_INSTALL_BASE_URL:-https://github.com/NVIDIA/NemoCUA}"
version="${NEMOCUA_INSTALL_VERSION:-latest}"
install_dir="${NEMOCUA_INSTALL_DIR:-"$HOME/.local/bin"}"

case "$(uname -s)" in
	Linux) os="linux" ;;
	Darwin) os="darwin" ;;
	*) echo "Unsupported OS: $(uname -s). NeMoCUA install artifacts currently support Linux and macOS only." >&2; exit 1 ;;
esac

case "${os}/$(uname -m)" in
	linux/x86_64|linux/amd64) arch="amd64" ;;
	linux/aarch64|linux/arm64) arch="arm64" ;;
	darwin/x86_64|darwin/amd64) arch="amd64" ;;
	darwin/aarch64|darwin/arm64) arch="arm64" ;;
	*) echo "Unsupported platform: ${os}/$(uname -m)" >&2; exit 1 ;;
esac

case "$version" in
	latest) release_url="${base_url%/}/releases/latest/download" ;;
	v*) release_url="${base_url%/}/releases/download/${version}" ;;
	*) release_url="${base_url%/}/releases/download/v${version}" ;;
esac
tmp_dir="$(mktemp -d)"

cleanup() {
	rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

download() {
	url="$1"
	output="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$url" -o "$output"
	elif command -v wget >/dev/null 2>&1; then
		wget -q "$url" -O "$output"
	else
		echo "Neither curl nor wget is available." >&2
		exit 1
	fi
}

echo "Resolving NeMoCUA ${version} for ${os}/${arch}..."
download "${release_url}/checksums.txt" "${tmp_dir}/checksums.txt"

archive="$(awk -v pattern="_${os}_${arch}\\.tar\\.gz$" '$2 ~ pattern { print $2; exit }' "${tmp_dir}/checksums.txt")"
case "$archive" in
	nemocua_*_"${os}"_"${arch}".tar.gz) ;;
	*) echo "No NeMoCUA ${os}/${arch} archive was found in ${release_url}/checksums.txt." >&2; exit 1 ;;
esac

echo "Downloading ${archive}..."
download "${release_url}/${archive}" "${tmp_dir}/${archive}"

(
	cd "$tmp_dir"
	if command -v sha256sum >/dev/null 2>&1; then
		awk -v archive="$archive" '$2 == archive { print; found=1 } END { if (!found) exit 1 }' checksums.txt | sha256sum -c -
	elif command -v shasum >/dev/null 2>&1; then
		awk -v archive="$archive" '$2 == archive { print; found=1 } END { if (!found) exit 1 }' checksums.txt | shasum -a 256 -c -
	else
		echo "Neither sha256sum nor shasum is available for checksum verification." >&2
		exit 1
	fi
)

tar -xzf "${tmp_dir}/${archive}" -C "$tmp_dir" nemocua
mkdir -p "$install_dir"
cp "${tmp_dir}/nemocua" "${install_dir}/nemocua"
chmod 0755 "${install_dir}/nemocua"

echo "Installed nemocua to ${install_dir}/nemocua"
case ":$PATH:" in
	*":${install_dir}:"*) ;;
	*) echo "Add ${install_dir} to PATH before running nemocua." ;;
esac
