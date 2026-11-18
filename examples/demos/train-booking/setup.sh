#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Prepare a NemoCUA VM for the train booking demo: run the mock Trippza booking
# site inside the VM on http://localhost:3000, put the travellers' details and
# the rail map on the Desktop, and open the site in the browser.
# Run ./fetch-inputs.sh first. Running this again resets the site: all bookings
# are forgotten and ticket availability starts over.
#
#   ./setup.sh <vm-name>

here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=../common/vm.sh
. "$here/../common/vm.sh"

demo_require_vm "$@"
vm="$1"

for f in trippza_site.zip initial_state.json desktop_file.zip; do
  if [ ! -f "$here/inputs/$f" ]; then
    echo "missing inputs/$f; run ./fetch-inputs.sh first" >&2
    exit 1
  fi
done

site="$VM_HOME/.local/share/trippza-demo"

vm_sudo "$vm" "
  set -e
  export DEBIAN_FRONTEND=noninteractive
  if ! command -v node >/dev/null 2>&1 || ! command -v unzip >/dev/null 2>&1; then
    apt-get update -qq
    apt-get install -y --no-install-recommends nodejs unzip
  fi
"

vm_push "$vm" "$here/inputs/trippza_site.zip" "/tmp/trippza_site.zip"
vm_push "$vm" "$here/inputs/initial_state.json" "/tmp/trippza_initial_state.json"
vm_push "$vm" "$here/inputs/desktop_file.zip" "/tmp/trippza_desktop.zip"

# The site archive was made on Windows, so its entries use backslashes. Python
# extracts those as folders; some unzip builds do not.
vm_run "$vm" "
  set -e
  pkill -f '$site/server.js' || true
  rm -rf '$site'
  mkdir -p '$site'
  python3 - '$site' <<'PY'
import sys, zipfile, pathlib
dest = pathlib.Path(sys.argv[1]).resolve()
with zipfile.ZipFile('/tmp/trippza_site.zip') as z:
    for info in z.infolist():
        name = info.filename.replace('\\\\', '/')
        target = (dest / name).resolve()
        if dest not in target.parents and target != dest:
            raise SystemExit('unsafe path in archive: ' + info.filename)
        if name.endswith('/'):
            target.mkdir(parents=True, exist_ok=True)
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(z.read(info))
PY
  cp /tmp/trippza_initial_state.json '$site/initial_state.json'
  unzip -qo /tmp/trippza_desktop.zip -d '$VM_HOME/Desktop/'
  rm -f /tmp/trippza_site.zip /tmp/trippza_initial_state.json /tmp/trippza_desktop.zip
  cd '$site'
  nohup setsid node server.js > '$site/server.log' 2>&1 &
  for i in \$(seq 1 30); do
    curl -fsS -o /dev/null http://localhost:3000/ && exit 0
    sleep 1
  done
  echo 'the booking site did not start; see $site/server.log' >&2
  exit 1
"
vm_open "$vm" "xdg-open http://localhost:3000"

echo "Ready: the Trippza site is running on $vm at http://localhost:3000 and open in the browser."
