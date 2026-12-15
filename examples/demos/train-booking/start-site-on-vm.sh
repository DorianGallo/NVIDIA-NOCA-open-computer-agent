#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Runs inside the VM (setup.sh copies it there). Unpacks the booking site and
# the Desktop files from /tmp, then starts the site on http://localhost:3000.

set -euo pipefail

site="$HOME/.local/share/trippza-demo"

pkill -f "$site/server.js" || true
mkdir -p "$HOME/.local/share" "$HOME/Desktop"
if [ -d "$site" ]; then
  mv "$site" "$site.old.$$"
  rm -r "$HOME/.local/share/trippza-demo.old.$$"
fi
mkdir -p "$site"

# The site archive was made on Windows, so its entries use backslashes. Python
# turns those into folders; some unzip builds do not.
python3 - "$site" /tmp/trippza_site.zip <<'PY'
import pathlib
import sys
import zipfile

dest = pathlib.Path(sys.argv[1]).resolve()
with zipfile.ZipFile(sys.argv[2]) as archive:
    for info in archive.infolist():
        name = info.filename.replace("\\", "/")
        target = (dest / name).resolve()
        if target != dest and dest not in target.parents:
            raise SystemExit("unsafe path in archive: " + info.filename)
        if name.endswith("/"):
            target.mkdir(parents=True, exist_ok=True)
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(archive.read(info))
PY

cp /tmp/trippza_initial_state.json "$site/initial_state.json"
unzip -qo /tmp/trippza_desktop.zip -d "$HOME/Desktop/"
rm -f /tmp/trippza_site.zip /tmp/trippza_initial_state.json /tmp/trippza_desktop.zip

cd "$site"
nohup setsid node "$site/server.js" > "$site/server.log" 2>&1 &

for _ in $(seq 1 30); do
  if curl -fsS -o /dev/null http://localhost:3000/ 2>/dev/null; then
    exit 0
  fi
  sleep 1
done
echo "the booking site did not start; see $site/server.log" >&2
exit 1
