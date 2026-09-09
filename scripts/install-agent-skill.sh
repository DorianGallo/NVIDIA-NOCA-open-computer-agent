#!/bin/sh

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -eu

base_url="${NEMOCUA_AGENT_SKILL_BASE_URL:-https://api.github.com/repos/NVIDIA/NemoCUA/tarball}"
source_ref="${NEMOCUA_AGENT_SKILL_REF:-main}"
skill_name="${NEMOCUA_AGENT_SKILL_NAME:-nemocua-cli}"
agent="${NEMOCUA_AGENT_SKILL_AGENT:-all}"
mode="install"

case "$skill_name" in
	""|.|..|*..*|/*|*/*)
		echo "Invalid skill name: $skill_name" >&2
		exit 1
		;;
esac

usage() {
	echo "Usage: install-agent-skill.sh [--agent all|codex|claude|agents] [--uninstall]"
}

while [ "$#" -gt 0 ]; do
	case "$1" in
		--agent)
			shift
			if [ "$#" -eq 0 ]; then
				usage >&2
				exit 1
			fi
			agent="$1"
			;;
		--uninstall)
			mode="uninstall"
			;;
		-h|--help)
			usage
			exit 0
			;;
		*)
			usage >&2
			exit 1
			;;
	esac
	shift
done

targets() {
	case "$agent" in
		all)
			printf '%s\n' "$HOME/.codex/skills/$skill_name"
			printf '%s\n' "$HOME/.claude/skills/$skill_name"
			printf '%s\n' "$HOME/.agents/skills/$skill_name"
			;;
		codex)
			printf '%s\n' "$HOME/.codex/skills/$skill_name"
			;;
		claude)
			printf '%s\n' "$HOME/.claude/skills/$skill_name"
			;;
		agents)
			printf '%s\n' "$HOME/.agents/skills/$skill_name"
			;;
		*)
			echo "Unknown agent: $agent. Expected all, codex, claude, or agents." >&2
			exit 1
			;;
	esac
}

if ! target_list="$(targets)"; then
	exit 1
fi

if [ "$mode" = "uninstall" ]; then
	while IFS= read -r target; do
		rm -rf "$target"
		echo "Uninstalled Skill at $target"
	done <<EOF
$target_list
EOF
	exit 0
fi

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

archive="$tmp_dir/nemocua-source.tar.gz"
source_dir="$tmp_dir/source"
mkdir -p "$source_dir"
download "${base_url%/}/${source_ref}" "$archive"
tar -xzf "$archive" -C "$source_dir"

skill_source="$(find "$source_dir" -type d -path "*/agent_skills/$skill_name" -print | sed -n '1p')"
if [ -z "$skill_source" ]; then
	echo "Skill $skill_name was not found in NVIDIA/NemoCUA ref $source_ref." >&2
	exit 1
fi

while IFS= read -r target; do
	parent="$(dirname "$target")"
	mkdir -p "$parent"
	rm -rf "$target"
	mkdir -p "$target"
	cp -R "$skill_source/." "$target/"
	echo "Installed Skill at $target"
done <<EOF
$target_list
EOF
