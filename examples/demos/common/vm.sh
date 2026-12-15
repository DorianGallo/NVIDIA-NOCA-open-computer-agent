#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Helpers shared by the demo setup scripts. Source this file; do not run it.
#
# The demos target a VM made by `noca vm create`: a local Multipass instance
# running Ubuntu 24.04 with an Xfce desktop on display :1, owned by the user
# `ubuntu`. The VM name NOCA prints (vm-<number>) is also the Multipass
# instance name, so these helpers reach the VM with the `multipass` command.

set -euo pipefail

VM_USER="${VM_USER:-ubuntu}"
# Used by the setup scripts that source this file.
# shellcheck disable=SC2034
VM_HOME="/home/${VM_USER}"
VM_DISPLAY="${VM_DISPLAY:-:1}"

demo_require_vm() {
  if [ "$#" -lt 1 ] || [ -z "${1:-}" ]; then
    echo "usage: $(basename "$0") <vm-name>   (see: noca vm list)" >&2
    exit 2
  fi
  if ! command -v multipass >/dev/null 2>&1; then
    echo "multipass is not installed; these scripts only support VMs from 'noca vm create'" >&2
    exit 1
  fi
  if ! multipass info "$1" >/dev/null 2>&1; then
    echo "no Multipass instance named '$1' (see: noca vm list)" >&2
    exit 1
  fi
}

# vm_run <vm> <shell command>: run a command in the VM as the desktop user.
vm_run() {
  local vm="$1"
  shift
  multipass exec "$vm" -- sudo -u "$VM_USER" -H bash -lc "$*"
}

# vm_sudo <vm> <shell command>: run a command in the VM as root.
vm_sudo() {
  local vm="$1"
  shift
  multipass exec "$vm" -- sudo bash -lc "$*"
}

# vm_push <vm> <local file> <absolute path in the VM>: copy a file into the VM,
# owned by the desktop user.
vm_push() {
  local vm="$1" src="$2" dest="$3" tmp
  tmp="/tmp/demo-upload-$$-$(basename "$dest")"
  multipass transfer "$src" "$vm:$tmp"
  vm_sudo "$vm" "install -D -o '$VM_USER' -g '$VM_USER' -m 0644 '$tmp' '$dest' && rm -f '$tmp'"
}

# vm_open <vm> <command>: start a desktop program on the VM's screen and leave
# it running.
vm_open() {
  local vm="$1"
  shift
  vm_run "$vm" "DISPLAY=$VM_DISPLAY nohup setsid $* >/dev/null 2>&1 &"
}

# vm_start_site <vm> <local script>: stage the server script and its helper.
vm_start_site() {
  local vm="$1" script="$2" remote helper
  remote="/tmp/demo-script-$$-$(basename "$script")"
  helper="/tmp/demo-site-$$.sh"
  vm_push "$vm" "$(dirname "${BASH_SOURCE[0]}")/site.sh" "$helper"
  vm_push "$vm" "$script" "$remote"
  multipass exec "$vm" -- sudo -u "$VM_USER" -H bash "$remote" "$helper"
}
