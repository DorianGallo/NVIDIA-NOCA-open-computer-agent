// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"strings"
	"testing"
)

func TestBuildDesktopInstallScriptIncludesXFCEAndTigerVNC(t *testing.T) {
	script, err := BuildDesktopInstallScript(DesktopInstallOptions{
		Username:    "ubuntu",
		HomeDir:     "/home/ubuntu",
		VNCPassword: "vnc-secret",
	})
	if err != nil {
		t.Fatalf("BuildDesktopInstallScript() error = %v", err)
	}

	for _, fragment := range []string{
		"apt-get update -o Acquire::Retries=3 -o APT::Update::Error-Mode=any",
		"apt-get install -y xfce4 xfce4-goodies xfce4-terminal dbus-x11 x11-xserver-utils tigervnc-standalone-server tigervnc-tools novnc python3-websockify",
		"xdg-utils shared-mime-info desktop-file-utils libglib2.0-bin exo-utils epiphany-browser",
		`case "$(uname -m)" in`,
		"apt-get install -y chromium-browser",
		"vncpasswd -f > /home/ubuntu/.vnc/passwd",
		"systemctl enable --now nemocua-vnc.service nemocua-novnc.service",
		"ExecStart=/usr/bin/vncserver :1 -geometry 1920x1080 -depth 24 -localhost no",
		"Environment=XDG_RUNTIME_DIR=/run/user/USER_UID_PLACEHOLDER",
		"ExecStartPre=+/usr/bin/systemd-tmpfiles --create /etc/tmpfiles.d/nemocua-vnc.conf",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("script missing %q\n%s", fragment, script)
		}
	}
}

func TestBuildDesktopInstallScriptIncludesLinuxPackageFamilies(t *testing.T) {
	script, err := BuildDesktopInstallScript(DesktopInstallOptions{
		Username:    "ubuntu",
		HomeDir:     "/home/ubuntu",
		VNCPassword: "vnc-secret",
	})
	if err != nil {
		t.Fatalf("BuildDesktopInstallScript() error = %v", err)
	}

	for _, fragment := range []string{
		"install_debian_desktop()",
		"install_fedora_desktop()",
		"install_arch_desktop()",
		"install_suse_desktop()",
		"dnf",
		"yum",
		"pacman -Sy --noconfirm --needed",
		"zypper --non-interactive install",
		"Unsupported Linux desktop target",
		"supported families: Debian/Ubuntu, Fedora/RHEL, Arch/Manjaro, openSUSE/SLES",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("script missing %q\n%s", fragment, script)
		}
	}
}

func TestBuildDesktopInstallScriptIncludesNoVNC(t *testing.T) {
	script, err := BuildDesktopInstallScript(DesktopInstallOptions{
		Username:    "ubuntu",
		HomeDir:     "/home/ubuntu",
		VNCPassword: "vnc-secret",
	})
	if err != nil {
		t.Fatalf("BuildDesktopInstallScript() error = %v", err)
	}

	for _, fragment := range []string{
		"novnc python3-websockify",
		"cat >/etc/systemd/system/nemocua-novnc.service <<'EOF'",
		"ExecStart=/usr/bin/websockify --web=/usr/share/novnc 0.0.0.0:6080 localhost:5901",
		"Requires=nemocua-vnc.service",
		"systemctl enable --now nemocua-vnc.service nemocua-novnc.service",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("script missing %q\n%s", fragment, script)
		}
	}
}

func TestBuildDesktopInstallScriptConfiguresDBusXDGAndVisibleBrowser(t *testing.T) {
	script, err := BuildDesktopInstallScript(DesktopInstallOptions{
		Username:    "ubuntu",
		HomeDir:     "/home/ubuntu",
		VNCPassword: "vnc-secret",
	})
	if err != nil {
		t.Fatalf("BuildDesktopInstallScript() error = %v", err)
	}

	for _, fragment := range []string{
		"command -v xdg-open",
		"exec dbus-launch --exit-with-session startxfce4",
		"org.gnome.Epiphany.desktop epiphany.desktop firefox.desktop",
		"xdg-mime default '$browser_desktop' x-scheme-handler/http",
		"xdg-mime default '$browser_desktop' x-scheme-handler/https",
		"xdg-mime default '$browser_desktop' text/html",
		"xdg-settings set default-web-browser '$browser_desktop'",
		"update-desktop-database /usr/share/applications",
		"update-mime-database /usr/share/mime",
		"xdg-mime query default x-scheme-handler/http",
		"xdg-mime query default x-scheme-handler/https",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("script missing %q\n%s", fragment, script)
		}
	}
	if strings.Contains(script, "xdg-mime default chromium-browser.desktop") || strings.Contains(script, "xdg-settings set default-web-browser chromium-browser.desktop") {
		t.Fatalf("script configures Chromium as visible browser default:\n%s", script)
	}
}

func TestBuildDesktopInstallScriptUsesDetectedHomeDir(t *testing.T) {
	script, err := BuildDesktopInstallScript(DesktopInstallOptions{
		Username:    "ubuntu",
		HomeDir:     "/srv/users/ubuntu",
		VNCPassword: "vnc-secret",
	})
	if err != nil {
		t.Fatalf("BuildDesktopInstallScript() error = %v", err)
	}

	for _, fragment := range []string{
		"install -d -o ubuntu -g ubuntu -m 700 /srv/users/ubuntu/.vnc",
		"vncpasswd -f > /srv/users/ubuntu/.vnc/passwd",
		"cat >/srv/users/ubuntu/.vnc/xstartup <<'EOF'",
		"WorkingDirectory=/srv/users/ubuntu",
		"Environment=HOME=/srv/users/ubuntu",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("script missing %q\n%s", fragment, script)
		}
	}
}

func TestGuestVNCPasswordSetupCommandRotatesClonedDesktopPassword(t *testing.T) {
	command := guestVNCPasswordSetupCommand("ubuntu", "/home/ubuntu", "fresh-vnc-secret")
	for _, want := range []string{
		"sudo install -d -o ubuntu -g ubuntu -m 700 /home/ubuntu/.vnc",
		"vncpasswd -f",
		"sudo tee /home/ubuntu/.vnc/passwd",
		"sudo chown ubuntu:ubuntu /home/ubuntu/.vnc/passwd",
		"sudo chmod 600 /home/ubuntu/.vnc/passwd",
		"sudo systemctl restart nemocua-vnc.service",
		"sudo systemctl is-active --quiet nemocua-vnc.service",
	} {
		if !strings.Contains(command, want) {
			t.Fatalf("command missing %q: %s", want, command)
		}
	}
	if strings.Contains(command, "fresh-vnc-secret") {
		t.Fatalf("command contains plaintext VNC password: %s", command)
	}
	passwordWrite := strings.Index(command, "sudo tee /home/ubuntu/.vnc/passwd")
	restart := strings.Index(command, "sudo systemctl restart nemocua-vnc.service")
	healthCheck := strings.Index(command, "sudo systemctl is-active --quiet nemocua-vnc.service")
	if passwordWrite < 0 || restart <= passwordWrite || healthCheck <= restart {
		t.Fatalf("command does not write password before VNC restart and health check: %s", command)
	}
}
