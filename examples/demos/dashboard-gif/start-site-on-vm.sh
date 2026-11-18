#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Runs inside the VM (setup.sh copies it there). Unpacks the sample dashboard
# from /tmp and serves it on http://localhost:4000.

set -euo pipefail

site="$HOME/website"

pkill -f "http.server 4000" || true
mkdir -p "$site" "$HOME/Desktop"
unzip -qo /tmp/website.zip -d "$site"
rm -f /tmp/website.zip "$HOME/Desktop/promo.gif"

nohup setsid python3 -m http.server 4000 --directory "$site" >/dev/null 2>&1 &

for _ in $(seq 1 20); do
  if curl -fsS -o /dev/null http://localhost:4000/ 2>/dev/null; then
    exit 0
  fi
  sleep 1
done
echo "the dashboard site did not start" >&2
exit 1
