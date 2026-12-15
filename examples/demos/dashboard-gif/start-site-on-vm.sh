#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Runs inside the VM (setup.sh copies it there). Unpacks the sample dashboard
# from /tmp and serves it on http://localhost:4000.

set -euo pipefail
# shellcheck source=../common/site.sh
. "$1"

site="$HOME/website"

server=(python3 -m http.server 4000 --bind 127.0.0.1 --directory "$site")
stop_demo_site 4000 "${server[@]}"
mkdir -p "$site" "$HOME/Desktop"
unzip -qo /tmp/website.zip -d "$site"
rm -f /tmp/website.zip "$HOME/Desktop/promo.gif"

start_demo_site 4000 "$HOME/dashboard-server.log" "${server[@]}"
