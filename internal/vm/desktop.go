// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"text/template"
)

type DesktopInstallOptions struct {
	Username    string
	HomeDir     string
	VNCPassword string
}

type DesktopProvisionResult struct {
	OS              string
	DesktopType     string
	DesktopHost     string
	DesktopPort     int
	DesktopPassword string
	DesktopWebURL   string
}

const desktopInstallTemplate = `set -euo pipefail

if [ ! -r /etc/os-release ]; then
    echo "Unsupported Linux desktop target: /etc/os-release is missing" >&2
    exit 1
fi

. /etc/os-release
desktop_ids="$(printf '%s %s' "${ID:-}" "${ID_LIKE:-}" | tr '[:upper:]' '[:lower:]')"

has_desktop_id() {
    case " $desktop_ids " in
        *" $1 "*) return 0 ;;
        *) return 1 ;;
    esac
}

install_debian_desktop() {
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -o Acquire::Retries=3 -o APT::Update::Error-Mode=any
    apt-get install -y xfce4 xfce4-goodies xfce4-terminal dbus-x11 x11-xserver-utils tigervnc-standalone-server tigervnc-tools novnc python3-websockify build-essential curl git imagemagick lsof maim net-tools python3 python3-pip python3-tk python3-venv scrot xauth xdotool xfce4-screenshooter xterm xdg-utils shared-mime-info desktop-file-utils libglib2.0-bin exo-utils epiphany-browser
    case "$(uname -m)" in
        aarch64|arm64)
            apt-get install -y chromium-browser
            ;;
    esac
}

install_fedora_desktop() {
    pkg=dnf
    if ! command -v dnf >/dev/null 2>&1; then
        pkg=yum
    fi
    "$pkg" install -y @xfce-desktop-environment xfce4-session xfce4-terminal xfce4-settings xfwm4 tigervnc-server novnc websockify xdg-utils shared-mime-info desktop-file-utils glib2 exo epiphany gcc gcc-c++ make curl git ImageMagick lsof net-tools python3 python3-pip python3-tkinter python3-virtualenv xauth xdotool scrot xterm || \
    "$pkg" install -y xfce4-session xfce4-terminal xfce4-settings xfwm4 tigervnc-server novnc websockify xdg-utils shared-mime-info desktop-file-utils glib2 exo epiphany gcc gcc-c++ make curl git ImageMagick lsof net-tools python3 python3-pip python3-tkinter python3-virtualenv xauth xdotool scrot xterm
}

install_arch_desktop() {
    pacman -Sy --noconfirm --needed xfce4 xfce4-goodies tigervnc novnc websockify xdg-utils shared-mime-info desktop-file-utils glib2 exo epiphany base-devel curl git imagemagick lsof net-tools python python-pip tk python-virtualenv xorg-xauth xdotool scrot xterm
}

install_suse_desktop() {
    zypper --non-interactive refresh
    zypper --non-interactive install -t pattern xfce || true
    zypper --non-interactive install patterns-xfce-xfce xfce4-session xfce4-terminal xfce4-settings xfwm4 tigervnc novnc python3-websockify xdg-utils shared-mime-info desktop-file-utils glib2-tools exo epiphany gcc gcc-c++ make curl git ImageMagick lsof net-tools python3 python3-pip python3-tk python3-virtualenv xauth xdotool scrot xterm || \
    zypper --non-interactive install xfce4-session xfce4-terminal xfce4-settings xfwm4 tigervnc novnc websockify xdg-utils shared-mime-info desktop-file-utils glib2-tools exo epiphany gcc gcc-c++ make curl git ImageMagick lsof net-tools python3 python3-pip python3-tk python3-virtualenv xauth xdotool scrot xterm
}

if has_desktop_id debian || has_desktop_id ubuntu; then
    install_debian_desktop
elif has_desktop_id fedora || has_desktop_id rhel || has_desktop_id centos || has_desktop_id rocky || has_desktop_id almalinux; then
    install_fedora_desktop
elif has_desktop_id arch || has_desktop_id manjaro; then
    install_arch_desktop
elif has_desktop_id opensuse || has_desktop_id opensuse-leap || has_desktop_id opensuse-tumbleweed || has_desktop_id sles || has_desktop_id suse; then
    install_suse_desktop
else
    echo "Unsupported Linux desktop target ${ID:-unknown}; supported families: Debian/Ubuntu, Fedora/RHEL, Arch/Manjaro, openSUSE/SLES" >&2
    exit 1
fi

command -v xdg-open >/dev/null 2>&1 || { echo "Desktop provisioning failed: xdg-open was not installed" >&2; exit 1; }
command -v vncserver >/dev/null 2>&1 || { echo "Desktop provisioning failed: vncserver was not installed" >&2; exit 1; }

install -d -o {{.Username}} -g {{.Username}} -m 700 {{.HomeDir}}/.vnc
printf '%s' '{{.VNCPasswordB64}}' | base64 -d | vncpasswd -f > {{.HomeDir}}/.vnc/passwd
chown {{.Username}}:{{.Username}} {{.HomeDir}}/.vnc/passwd
chmod 600 {{.HomeDir}}/.vnc/passwd
user_uid="$(id -u {{.Username}})"
cat >{{.HomeDir}}/.vnc/xstartup <<'EOF'
#!/bin/sh
unset SESSION_MANAGER
unset DBUS_SESSION_BUS_ADDRESS
[ -r "$HOME/.Xresources" ] && xrdb "$HOME/.Xresources"
export DISPLAY=:1
export XAUTHORITY="$HOME/.Xauthority"
export XDG_RUNTIME_DIR="/run/user/$(id -u)"
export XDG_SESSION_DESKTOP=xfce
export XDG_CURRENT_DESKTOP=XFCE
export DESKTOP_SESSION=xfce
if command -v dbus-launch >/dev/null 2>&1; then
    exec dbus-launch --exit-with-session startxfce4
fi
echo "warning: dbus-launch is unavailable; starting Xfce without a session bus" >&2
exec startxfce4
EOF
chown {{.Username}}:{{.Username}} {{.HomeDir}}/.vnc/xstartup
chmod 0755 {{.HomeDir}}/.vnc/xstartup
cat >{{.HomeDir}}/.vnc/config <<'EOF'
session=xfce4-session
geometry=1920x1080
depth=24
localhost=no
alwaysshared
EOF
chown {{.Username}}:{{.Username}} {{.HomeDir}}/.vnc/config
chmod 0644 {{.HomeDir}}/.vnc/config
cat >/etc/tmpfiles.d/nemocua-vnc.conf <<EOF
d /run/user/$user_uid 0700 {{.Username}} {{.Username}} -
EOF
install -d -o {{.Username}} -g {{.Username}} -m 700 "/run/user/$user_uid"
cat >/etc/systemd/system/nemocua-vnc.service <<'EOF'
[Unit]
Description=TigerVNC desktop on :1 for NeMoCUA
After=network.target systemd-user-sessions.service
[Service]
Type=forking
User={{.Username}}
Group={{.Username}}
WorkingDirectory={{.HomeDir}}
Environment=HOME={{.HomeDir}}
Environment=USER={{.Username}}
Environment=DISPLAY=:1
Environment=XAUTHORITY={{.HomeDir}}/.Xauthority
Environment=XDG_RUNTIME_DIR=/run/user/USER_UID_PLACEHOLDER
Environment=XDG_CURRENT_DESKTOP=XFCE
Environment=XDG_SESSION_DESKTOP=xfce
Environment=DESKTOP_SESSION=xfce
PIDFile={{.HomeDir}}/.vnc/%H:1.pid
ExecStartPre=+/usr/bin/systemd-tmpfiles --create /etc/tmpfiles.d/nemocua-vnc.conf
ExecStartPre=-/usr/bin/vncserver -kill :1
ExecStart=/usr/bin/vncserver :1 -geometry 1920x1080 -depth 24 -localhost no
ExecStop=/usr/bin/vncserver -kill :1
Restart=on-failure
RestartSec=5
[Install]
WantedBy=multi-user.target
EOF
sed -i "s|USER_UID_PLACEHOLDER|$user_uid|g" /etc/systemd/system/nemocua-vnc.service
cat >/etc/systemd/system/nemocua-novnc.service <<'EOF'
[Unit]
Description=noVNC web desktop for NeMoCUA
After=network.target nemocua-vnc.service
Requires=nemocua-vnc.service
[Service]
Type=simple
ExecStart=/usr/bin/websockify --web=/usr/share/novnc 0.0.0.0:6080 localhost:5901
Restart=on-failure
RestartSec=5
[Install]
WantedBy=multi-user.target
EOF
cat >/etc/profile.d/nemocua-display.sh <<'EOF'
export DISPLAY=:1
export XAUTHORITY={{.HomeDir}}/.Xauthority
export XDG_CURRENT_DESKTOP=XFCE
export XDG_SESSION_DESKTOP=xfce
export DESKTOP_SESSION=xfce
export XDG_RUNTIME_DIR=/run/user/$(id -u)
EOF
chmod 0644 /etc/profile.d/nemocua-display.sh

browser_desktop=""
for candidate in org.gnome.Epiphany.desktop epiphany.desktop firefox.desktop; do
    if [ -f "/usr/share/applications/$candidate" ]; then
        browser_desktop="$candidate"
        break
    fi
done
if [ -z "$browser_desktop" ]; then
    echo "Desktop provisioning failed: no supported visible browser desktop file found; expected Epiphany or native Firefox" >&2
    exit 1
fi

if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database /usr/share/applications || true
fi
if command -v update-mime-database >/dev/null 2>&1; then
    update-mime-database /usr/share/mime || true
fi

run_as_desktop_user() {
    su -s /bin/sh {{.Username}} -c "HOME='{{.HomeDir}}' XDG_RUNTIME_DIR='/run/user/$user_uid' XDG_CURRENT_DESKTOP=XFCE XDG_SESSION_DESKTOP=xfce DESKTOP_SESSION=xfce $1"
}

run_as_desktop_user "mkdir -p \"{{.HomeDir}}/.config\""
run_as_desktop_user "xdg-mime default '$browser_desktop' x-scheme-handler/http"
run_as_desktop_user "xdg-mime default '$browser_desktop' x-scheme-handler/https"
run_as_desktop_user "xdg-mime default '$browser_desktop' text/html"
if command -v xdg-settings >/dev/null 2>&1; then
    run_as_desktop_user "xdg-settings set default-web-browser '$browser_desktop'" || true
fi
if command -v exo-preferred-applications >/dev/null 2>&1; then
    run_as_desktop_user "xfconf-query -c xfce4-mime-settings -p /last/window-width -n -t int -s 640" || true
fi
if command -v xfconf-query >/dev/null 2>&1; then
    run_as_desktop_user "xfconf-query -c xfce4-mime-settings -p /default-web-browser -n -t string -s '$browser_desktop'" || true
    run_as_desktop_user "xfconf-query -c xfce4-mime-settings -p /helpers/WebBrowser -n -t string -s '$browser_desktop'" || true
fi

http_default="$(run_as_desktop_user "xdg-mime query default x-scheme-handler/http" || true)"
https_default="$(run_as_desktop_user "xdg-mime query default x-scheme-handler/https" || true)"
if [ "$http_default" != "$browser_desktop" ] || [ "$https_default" != "$browser_desktop" ]; then
    echo "Desktop provisioning failed: xdg-mime did not persist browser defaults; http=$http_default https=$https_default expected=$browser_desktop" >&2
    exit 1
fi

systemctl daemon-reload
systemctl enable --now nemocua-vnc.service nemocua-novnc.service
`

func BuildDesktopInstallScript(opts DesktopInstallOptions) (string, error) {
	if opts.Username == "" || opts.HomeDir == "" || opts.VNCPassword == "" {
		return "", fmt.Errorf("desktop install username, home directory, and VNC password are required")
	}

	data := struct {
		Username       string
		HomeDir        string
		VNCPasswordB64 string
	}{
		Username:       opts.Username,
		HomeDir:        opts.HomeDir,
		VNCPasswordB64: base64.StdEncoding.EncodeToString([]byte(opts.VNCPassword)),
	}

	var buf bytes.Buffer
	if err := template.Must(template.New("desktop-install").Parse(desktopInstallTemplate)).Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func guestVNCPasswordSetupCommand(username, homeDir, password string) string {
	passwordB64 := base64.StdEncoding.EncodeToString([]byte(password))
	return fmt.Sprintf(
		"sudo install -d -o %s -g %s -m 700 %s/.vnc && printf '%%s' '%s' | base64 -d | vncpasswd -f | sudo tee %s/.vnc/passwd >/dev/null && sudo chown %s:%s %s/.vnc/passwd && sudo chmod 600 %s/.vnc/passwd && sudo systemctl restart nemocua-vnc.service && sudo systemctl is-active --quiet nemocua-vnc.service",
		username,
		username,
		homeDir,
		passwordB64,
		homeDir,
		username,
		username,
		homeDir,
		homeDir,
	)
}
