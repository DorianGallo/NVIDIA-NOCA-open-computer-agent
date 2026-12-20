#!/usr/bin/env python3
"""
Linux SSH Setup Script
=====================

This script connects to a Linux machine via SSH and performs the following setup:
1. Install Git using package manager
2. Install Python 3.11+ using package manager
3. Setup TigerVNC server for remote desktop access (required for computer_controller service)
4. Clone the NVIDIA/NOCA repository
5. Run setup.sh with sudo (for system packages) and start.sh WITHOUT sudo (for X11 access)
6. Check listening ports

VNC Configuration:
    The script sets up TigerVNC server with:
    - Password authentication
    - Configurable display resolution
    - Firewall rules for remote access
    - Desktop environment (XFCE by default)

Configuration:
    Edit config.env file to customize:
    - GIT_TOKEN: GitHub personal access token
    - REPO_URL: Repository URL to clone
    - TARGET_DIR: Directory where to clone the repository
    - SERVICE_PORTS: Comma-separated list of ports to check
    - VNC_PORT: VNC port number (default: 5901)
    - VNC_RESOLUTION: Screen resolution (default: 1920x1080)
    - VNC_PASSWORD: VNC password for authentication

Usage:
    python linux_ssh_setup.py <ip> <username>

Note:
    The services run as the regular user (not root) to ensure proper X11 authentication
    for browser_controller. If services don't start properly, SSH into the machine and run:
    cd /opt/noca-services/controllers && ./start.sh
"""

import argparse
from getpass import getpass
import logging
import os
import re
import shlex
import sys
import textwrap
import time
from typing import Optional, Tuple
from urllib.parse import urlsplit

import paramiko
from paramiko.ssh_exception import AuthenticationException, SSHException

NO_XAUTHORITY = "__NOCA_NO_XAUTHORITY__"


def load_env_config() -> tuple:
    """Load configuration from config.env file."""
    config = {
        "GIT_TOKEN": "sample_token",
        "REPO_URL": "github.com/NVIDIA/NOCA.git",
        "TARGET_DIR": "/opt/noca-services",
        "SERVICE_PORTS": "8000,8001,8002",
        "VNC_MODE": "managed",
        "VNC_PORT": "5901",
        "VNC_DISPLAY": "",
        "VNC_RESOLUTION": "1920x1080",
        "VNC_PASSWORD": "your_secure_vnc_password_here",
    }
    config_file = "config.env"

    # Try to load from config.env first, then config.env.linux, then config.env.example
    for try_file in ["config.env", "config.env.linux", "config.env.example"]:
        if os.path.exists(try_file):
            config_file = try_file
            try:
                with open(config_file, "r") as f:
                    for line in f:
                        line = line.strip()
                        if line and not line.startswith("#") and "=" in line:
                            key, value = line.split("=", 1)
                            # Clean up comments in values
                            value = value.split("#")[0].strip()
                            config[key.strip()] = value.strip()
                logging.info(f"Using configuration from {config_file}")
                break
            except Exception as e:
                logging.warning(f"Could not load config file {config_file}: {e}")

    return config, config_file


class LinuxSSHSetup:
    """Handles SSH connection and Linux setup commands."""

    def __init__(self, hostname: str, username: str, password: str, port: int = 22):
        self.hostname = hostname
        self.username = username
        self.password = password
        self.port = port
        self.ssh_client: Optional[paramiko.SSHClient] = None
        self.logger = self._setup_logging()

        # Load configuration from environment file
        self.config, self.config_file = load_env_config()
        self.logger.info(f"Loaded configuration from {self.config_file}")

        # Set defaults with fallbacks
        self.git_token = self.config.get("GIT_TOKEN", "sample_token")
        self.repo_url = self.config.get(
            "REPO_URL",
            "github.com/NVIDIA/NOCA.git",
        )
        self.checkout_dir = self.config.get("TARGET_DIR", "/opt/noca-services")
        subdir = self.config.get("REPO_SUBDIR", "controllers").strip("/")
        if subdir.startswith("/") or ".." in subdir.split("/"):
            raise ValueError("REPO_SUBDIR must stay inside the repository")
        self.target_dir = self.checkout_dir.rstrip("/") + ("/" + subdir if subdir else "")
        self.service_ports = self.config.get("SERVICE_PORTS", "8000,8001,8002").split(
            ","
        )

    def _setup_logging(self) -> logging.Logger:
        """Setup logging configuration."""
        logging.basicConfig(
            level=logging.INFO,
            format="%(asctime)s - %(levelname)s - %(message)s",
            handlers=[
                logging.StreamHandler(sys.stdout),
                logging.FileHandler("linux_setup.log"),
            ],
        )
        return logging.getLogger(__name__)

    def connect(self) -> bool:
        """Establish SSH connection to the Linux machine."""
        try:
            self.ssh_client = paramiko.SSHClient()
            self.ssh_client.load_system_host_keys()

            self.logger.info(
                f"Connecting to {self.hostname}:{self.port} as {self.username}"
            )
            self.ssh_client.connect(
                hostname=self.hostname,
                port=self.port,
                username=self.username,
                password=self.password,
                timeout=30,
            )
            self.logger.info("SSH connection established successfully")
            return True

        except AuthenticationException:
            self.logger.error("Authentication failed - check username/password")
            return False
        except SSHException as e:
            self.logger.error(f"SSH connection failed: {self._redact_command_for_log(str(e))}")
            return False
        except Exception as e:
            self.logger.error(f"Unexpected error during connection: {self._redact_command_for_log(str(e))}")
            return False

    def disconnect(self):
        """Close SSH connection."""
        if self.ssh_client:
            self.ssh_client.close()
            self.logger.info("SSH connection closed")

    def execute(
        self, command: str, timeout: int = 300, use_sudo: Optional[bool] = None,
        *, input_data: Optional[str] = None,
    ) -> Tuple[bool, str, str]:
        """
        Execute a command on the remote Linux machine.

        Args:
            command: Command to execute
            timeout: Command timeout in seconds
            input_data: Private stdin for a command run without sudo

        Returns:
            Tuple of (success, stdout, stderr)
        """
        if not self.ssh_client:
            return False, "", "No SSH connection established"

        try:
            self.logger.info(f"Executing: {self._redact_command_for_log(command)}")

            # List of commands that need sudo
            if use_sudo is None:
                needs_sudo = any(
                    [
                        "apt" in command,
                        "yum" in command,
                        "dnf" in command,
                        "systemctl" in command,
                        "firewall-cmd" in command,
                        "iptables" in command,
                        "/usr/" in command,
                        "/opt/" in command
                        and "start.sh" not in command,  # Don't sudo for start.sh
                        "/etc/" in command,
                        "vncserver" in command,
                        "Xvnc" in command,
                        "mkdir -p /opt" in command,
                        "rm -rf /opt" in command,
                        "chown" in command,
                        "chmod" in command and "/usr/" in command,
                        "ln -sf" in command
                        and ("/usr/" in command or "/opt/" in command),
                        "mv" in command and ("/usr/" in command or "/opt/" in command),
                    ]
                )
            else:
                needs_sudo = use_sudo

            explicit_sudo = command.startswith("sudo ")
            if input_data is not None and (use_sudo is not False or explicit_sudo):
                return False, "", "Private command input requires an unprivileged command"

            sudo_input = False
            if explicit_sudo and use_sudo is not False:
                command = "sudo -S -p '' " + command.removeprefix("sudo ")
                sudo_input = True
            elif needs_sudo and not explicit_sudo:
                with self.ssh_client.exec_command("id -u", timeout=10)[1] as identity:
                    if identity.read().decode().strip() != "0":
                        command = "sudo -S -p '' -- " + command
                        sudo_input = True

            stdin, stdout, stderr = self.ssh_client.exec_command(
                command, timeout=timeout, get_pty=input_data is None and not sudo_input
            )
            if sudo_input or input_data is not None:
                # Keep one output stream when there is no terminal to merge it.
                stdout.channel.set_combine_stderr(True)
                stdin.write(self.password + "\n" if sudo_input else input_data)
                stdin.flush()
                stdin.channel.shutdown_write()

            stdout_output = stdout.read().decode("utf-8", errors="ignore")
            stderr_output = stderr.read().decode("utf-8", errors="ignore")
            exit_code = stdout.channel.recv_exit_status()

            success = exit_code == 0
            if input_data is not None:
                # A subprocess can echo its input even without an SSH terminal.
                return success, "", "" if success else f"Private command failed with exit code {exit_code}"

            stdout_output = self._redact_command_for_log(stdout_output)
            stderr_output = self._redact_command_for_log(stderr_output)
            if stdout_output.strip():
                self.logger.info(f"STDOUT:\n{stdout_output}")
            if stderr_output.strip():
                self.logger.warning(f"STDERR:\n{stderr_output}")
            if not success:
                self.logger.error(f"Command failed with exit code: {exit_code}")

            return success, stdout_output, stderr_output

        except Exception as e:
            detail = type(e).__name__ if input_data is not None else self._redact_command_for_log(str(e))
            error_msg = f"Error executing command: {detail}"
            self.logger.error(error_msg)
            return False, "", error_msg

    def execute_interactive(
        self, commands: list, timeout: int = 300
    ) -> Tuple[bool, str, str]:
        """
        Execute commands in an interactive shell session.
        This better mimics a manual SSH session.
        """
        if not self.ssh_client:
            return False, "", "No SSH connection established"

        try:
            self.logger.info("Opening interactive shell session...")

            # Open an interactive shell
            shell = self.ssh_client.invoke_shell()
            shell.settimeout(timeout)

            # Wait for prompt
            time.sleep(1)
            output = ""

            # Execute each command
            for cmd in commands:
                self.logger.info(f"Executing in shell: {self._redact_command_for_log(cmd)}")
                shell.send(cmd + "\n")
                time.sleep(5)  # Give command time to execute

                # Read any available output
                while shell.recv_ready():
                    output += shell.recv(4096).decode("utf-8", errors="ignore")

            # Close shell
            shell.close()

            return True, self._redact_command_for_log(output), ""

        except Exception as e:
            error_msg = f"Error in interactive session: {self._redact_command_for_log(str(e))}"
            self.logger.error(error_msg)
            return False, "", error_msg

    def _redact_command_for_log(self, command: str) -> str:
        """Hide known credentials and passwords in URLs before reporting output."""
        values = {
            self.password,
            getattr(self, "git_token", ""),
            self.config.get("NVCF_API_KEY", ""),
            self.config.get("VNC_PASSWORD", ""),
            os.environ.get("NVCF_API_KEY", ""),
        }
        for value in sorted(filter(None, values), key=len, reverse=True):
            command = command.replace(value, "<redacted>")
        return re.sub(r"(https?://[^:\s/]+:)[^@\s]+@", r"\1<redacted>@", command)

    def install_git(self) -> bool:
        """Install Git using system package manager."""
        self.logger.info("=== Installing Git ===")

        # Check if Git is already installed
        success, stdout, _ = self.execute("git --version")

        if success and "git version" in stdout.lower():
            self.logger.info(f"Git is already installed: {stdout.strip()}")
            return True

        self.logger.info("Git not detected, installing...")

        # Detect package manager and install Git
        package_managers = {
            "apt-get": ["apt-get update", "apt-get install -y git"],
            "yum": ["yum install -y git"],
            "dnf": ["dnf install -y git"],
            "apk": ["apk update", "apk add git"],
            "zypper": ["zypper install -y git"],
            "pacman": ["pacman -Sy --noconfirm git"],
        }

        for pkg_mgr, commands in package_managers.items():
            # Check if this package manager exists
            success, _, _ = self.execute(f"which {pkg_mgr}")
            if success:
                self.logger.info(f"Using {pkg_mgr} to install Git")
                for cmd in commands:
                    success, _, err = self.execute(cmd, timeout=300)
                    if not success:
                        self.logger.warning(f"Command failed: {cmd} - {err}")

                # Verify Git installation
                success, stdout, _ = self.execute("git --version")
                if success and "git version" in stdout.lower():
                    self.logger.info(f"✅ Git installed successfully: {stdout.strip()}")
                    return True
                else:
                    self.logger.error("Git installation verification failed")
                    return False

        self.logger.error("No supported package manager found")
        return False

    def install_python311(self) -> bool:
        """Install Python 3.11+ using system package manager."""
        self.logger.info("=== Installing Python 3.11+ ===")

        # Check if Python 3.11+ is already installed
        success, stdout, _ = self.execute("python3.11 --version || python3 --version")

        if success and ("Python 3.11" in stdout or "Python 3.12" in stdout):
            self.logger.info(f"Python 3.11+ is already installed: {stdout.strip()}")
            return self._ensure_python_venv_support()

        self.logger.info("Python 3.11+ not detected, installing...")

        # Detect distribution
        dist_info = {}
        success, output, _ = self.execute("cat /etc/os-release")
        if success:
            for line in output.split("\n"):
                if "=" in line:
                    key, value = line.split("=", 1)
                    dist_info[key] = value.strip('"')

        dist_id = dist_info.get("ID", "").lower()
        self.logger.info(f"Detected distribution: {dist_id}")

        # Distribution-specific installation
        if dist_id in ["ubuntu", "debian"]:
            commands = [
                "apt-get update",
                "apt-get install -y software-properties-common",
                "add-apt-repository -y ppa:deadsnakes/ppa",
                "apt-get update",
                "apt-get install -y python3.11 python3.11-venv python3.11-dev",
            ]
        elif dist_id in ["rhel", "centos", "rocky", "almalinux", "ol"]:
            commands = [
                "yum install -y epel-release",
                "yum install -y python3.11 python3.11-devel",
            ]
        elif dist_id == "fedora":
            commands = ["dnf install -y python3.11 python3.11-devel"]
        else:
            self.logger.warning(
                f"Unknown distribution: {dist_id}, trying generic approach"
            )
            commands = [
                "apt-get update && apt-get install -y python3.11 || true",
                "yum install -y python3.11 || true",
                "dnf install -y python3.11 || true",
            ]

        # Execute installation commands
        for cmd in commands:
            success, _, err = self.execute(cmd, timeout=600)
            if not success:
                self.logger.warning(f"Command failed: {cmd} - {err}")

        # Verify Python installation
        success, stdout, _ = self.execute("python3.11 --version || python3 --version")
        if success and ("Python 3.11" in stdout or "Python 3.12" in stdout):
            self.logger.info(
                f"✅ Python 3.11+ installed successfully: {stdout.strip()}"
            )
            return self._ensure_python_venv_support()
        else:
            self.logger.error("Python 3.11+ installation verification failed")
            return False

    def _ensure_python_venv_support(self) -> bool:
        """Ensure the selected Python can create virtual environments."""
        venv_check_cmd = (
            "tmp_venv=$(mktemp -d) && "
            "(python3.11 -m venv \"$tmp_venv\" >/dev/null 2>&1 || "
            "python3 -m venv \"$tmp_venv\" >/dev/null 2>&1); "
            "status=$?; rm -rf \"$tmp_venv\"; exit $status"
        )
        success, _, _ = self.execute(venv_check_cmd)
        if success:
            self.logger.info("Python venv support is available")
            return True

        self.logger.info("Python venv support is missing, installing venv package...")

        success, version_output, _ = self.execute(
            "python3.11 -c 'import sys; print(f\"{sys.version_info.major}.{sys.version_info.minor}\")' 2>/dev/null || python3 -c 'import sys; print(f\"{sys.version_info.major}.{sys.version_info.minor}\")'"
        )
        if not success or not version_output.strip():
            self.logger.error("Could not determine Python version for venv package")
            return False

        python_version = version_output.strip().splitlines()[-1]

        dist_info = {}
        success, output, _ = self.execute("cat /etc/os-release")
        if success:
            for line in output.split("\n"):
                if "=" in line:
                    key, value = line.split("=", 1)
                    dist_info[key] = value.strip('"')

        dist_id = dist_info.get("ID", "").lower()
        dist_id_like = dist_info.get("ID_LIKE", "").lower()

        if dist_id in ["ubuntu", "debian"] or "debian" in dist_id_like:
            success, _, err = self.execute("apt-get update", timeout=600)
            if not success:
                self.logger.error(f"Failed to update package lists: {err}")
                return False

            success, _, err = self.execute(
                f"apt-get install -y python{python_version}-venv", timeout=600
            )
            if not success:
                self.logger.warning(
                    f"Failed to install python{python_version}-venv: {err}"
                )
                success, _, err = self.execute(
                    "apt-get install -y python3-venv", timeout=600
                )
                if not success:
                    self.logger.error(f"Failed to install Python venv package: {err}")
                    return False
        else:
            self.logger.warning(
                f"Unsupported distribution for automatic venv package install: {dist_id}"
            )
            return False

        success, _, err = self.execute(venv_check_cmd)
        if success:
            self.logger.info("✅ Python venv support is available")
            return True

        self.logger.error(f"Python venv support is still unavailable: {err}")
        return False

    def setup_repository(self) -> bool:
        """Clone repository and run setup scripts."""
        self.logger.info("=== Setting up Repository ===")

        target = shlex.quote(self.target_dir)
        _, output, _ = self.execute(f"test -d {target} && echo EXISTS", use_sudo=False)
        if output.strip() == "EXISTS":
            self.logger.info("Reusing the existing controller checkout")
            return self._run_setup_scripts()

        success, _, error = self.execute(
            f"sudo install -d -o {shlex.quote(self.username)} -- {shlex.quote(self.checkout_dir)}"
        )
        if not success:
            self.logger.error(f"Failed to prepare the checkout directory: {error}")
            return False

        if not self._clone_repository():
            return False
        return self._run_setup_scripts()

    def _clone_repository(self) -> bool:
        remote = self.repo_url if "://" in self.repo_url else f"https://{self.repo_url}"
        try:
            parsed = urlsplit(remote)
        except ValueError:
            self.logger.error("Invalid REPO_URL")
            return False
        if (parsed.scheme != "https" or not parsed.hostname or parsed.username is not None
                or parsed.query or parsed.fragment):
            self.logger.error("REPO_URL must be an HTTPS URL without embedded credentials")
            return False
        clone = f"clone -- {shlex.quote(remote)} {shlex.quote(self.checkout_dir)}"
        if self.git_token not in ("", "sample_token", "your_github_token_here", "project_access_token"):
            # Git reads the token from a private askpass helper. The remote URL and
            # process arguments contain no credential, including in .git/config.
            command = """set -eu
umask 077
auth_dir=$(mktemp -d)
trap 'rm -rf -- "$auth_dir"' EXIT
trap 'exit 1' HUP INT TERM
cat > "$auth_dir/token"
cat > "$auth_dir/askpass" <<'EOF'
#!/bin/sh
cat -- "${0%/*}/token"
EOF
chmod 700 "$auth_dir/askpass"
export GIT_ASKPASS="$auth_dir/askpass" GIT_TERMINAL_PROMPT=0
""" + f"git -c credential.helper= -c credential.username=x-access-token {clone}"
            success, _, error = self.execute(
                command, timeout=300, use_sudo=False, input_data=self.git_token + "\n"
            )
        else:
            success, _, error = self.execute(
                f"GIT_TERMINAL_PROMPT=0 git {clone}", timeout=300, use_sudo=False
            )
        if not success:
            self.logger.error(f"Failed to clone repository: {error}")
        return success

    def setup_environment_variables(self) -> bool:
        """Write private controller configuration without setup credentials."""
        setup_only = {"REPO_URL", "REPO_SUBDIR", "TARGET_DIR", "GIT_TOKEN", "VNC_PASSWORD", "NVCF_API_KEY"}
        exports = []
        for key, value in self.config.items():
            if not value or key.upper() in setup_only:
                continue
            if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", key):
                self.logger.error("Invalid variable name in controller configuration")
                return False
            # Controller auth and TLS use file paths, not inline secret values.
            if not key.upper().endswith("_FILE") and re.search(
                r"PASSWORD|(?:^|_)(?:TOKEN|SECRET|CREDENTIALS?|AUTHORIZATION|COOKIE)(?:_|$)|(?:API|PRIVATE)_KEY",
                key.upper(),
            ):
                continue
            exports.append(f"export {key}={shlex.quote(value)}")
        target = shlex.quote(self.target_dir)
        command = f"""set -eu
umask 077
cd -- {target}
tmp=$(mktemp .env.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
cat > "$tmp"
mv -fT -- "$tmp" .env
"""
        success, _, error = self.execute(
            command, use_sudo=False, input_data="\n".join(exports) + "\n"
        )
        if not success:
            self.logger.error(f"Failed to write private controller configuration: {error}")
        return success

    def check_listening_ports(self) -> bool:
        """Check listening ports and verify if services are running."""
        self.logger.info("=== Checking Listening Ports ===")

        # Maximum number of retries
        max_retries = 3
        retry_delay = 5  # seconds

        for attempt in range(max_retries):
            if attempt > 0:
                self.logger.info(f"Retry attempt {attempt + 1}/{max_retries}...")
                time.sleep(retry_delay)

            # First check if processes are running
            self.logger.info("Checking service processes...")
            success, ps_output, _ = self.execute(
                "ps aux | grep -v grep | grep -E 'computer_controller|browser_controller|terminal_controller'"
            )
            if success and ps_output:
                self.logger.info("Service processes found:")
                for line in ps_output.split("\n"):
                    if line.strip():
                        self.logger.info(f"  {line.strip()}")

            # Get all network connections
            success, stdout, stderr = self.execute(
                "netstat -tulpn 2>/dev/null || ss -tulpn"
            )

            if success:
                running_services = []
                all_listening = []

                for line in stdout.split("\n"):
                    if "LISTEN" in line:
                        all_listening.append(line.strip())
                        # Check for our specific ports
                        for port in self.service_ports:
                            if f":{port}" in line:
                                running_services.append(
                                    f"✅ Service on port {port} is running"
                                )

                self.logger.info("Listening ports check completed")

                # Show service status
                print("\n=== Service Status ===")
                if running_services:
                    for service in running_services:
                        print(service)
                        self.logger.info(service)
                else:
                    ports_list = ", ".join(self.service_ports)
                    print(f"❌ No noca services detected on ports {ports_list}")
                    self.logger.warning(
                        f"No noca services detected on ports {ports_list}"
                    )

                # Show some listening ports
                print("\n=== Sample Listening Ports ===")
                for line in all_listening[:10]:
                    print(line)
                if len(all_listening) > 10:
                    print(f"... and {len(all_listening) - 10} more ports")

                # Check if all expected services are running
                expected_ports = set(self.service_ports)
                running_ports = set()
                for line in stdout.split("\n"):
                    for port in expected_ports:
                        if f":{port}" in line and "LISTEN" in line:
                            running_ports.add(port)

                missing_ports = expected_ports - running_ports
                if missing_ports:
                    self.logger.warning(
                        f"Missing services on ports: {', '.join(missing_ports)}"
                    )

                    # Check logs for missing services
                    self.logger.info("Checking service logs for missing ports...")
                    for port in missing_ports:
                        # Try to find the corresponding service name
                        service_name = None
                        if port == "8000":
                            service_name = "computer_controller"
                        elif port == "8001":
                            service_name = "browser_controller"
                        elif port == "8002":
                            service_name = "terminal_controller"

                        if service_name:
                            # Check process
                            self.execute(f"ps aux | grep -v grep | grep {service_name}")
                            # Check logs
                            self.execute(
                                f"tail -n 50 {self.target_dir}/logs/{service_name}.log 2>/dev/null || true"
                            )

                    # If this isn't our last attempt, continue to retry
                    if attempt < max_retries - 1:
                        continue

                return len(running_services) == len(self.service_ports)
            else:
                self.logger.error("Failed to check listening ports")
                if attempt < max_retries - 1:
                    continue
                return False

        return False

    def _run_setup_scripts(self) -> bool:
        """Helper method to run setup and start scripts."""
        self.logger.info(f"Running scripts in: {self.target_dir}")
        display = self._vnc_display()

        # Verify directory exists and show contents
        self.logger.info("Current directory contents:")
        self.execute(f"ls -la {self.target_dir}")

        # Make scripts executable (needs sudo since files are owned by root)
        self.logger.info("Making scripts executable...")
        self.execute(
            f"sudo chmod +x {self.target_dir}/setup.sh {self.target_dir}/start.sh {self.target_dir}/stop.sh"
        )

        # Verify scripts are executable
        self.logger.info("Verifying script permissions:")
        self.execute(
            f"ls -l {self.target_dir}/setup.sh {self.target_dir}/start.sh {self.target_dir}/stop.sh"
        )

        # Run setup script with sudo, preserving environment
        self.logger.info("Running setup script...")
        setup_cmd = f"sudo -E {self.target_dir}/setup.sh"
        success, stdout, stderr = self.execute(setup_cmd, timeout=600)

        if not success:
            self.logger.error("Setup script execution failed")
            self.logger.error("Current directory contents:")
            self.execute(f"ls -la {self.target_dir}")
            self.logger.error("Script permissions:")
            self.execute(f"ls -l {self.target_dir}/setup.sh")
            self.logger.warning(f"Setup script failed: {stderr}")
            return False

        # The interactive controllers run as the SSH user.
        self.logger.info("Changing ownership of the target directory to regular user...")
        success, _, error = self.execute(
            f"sudo chown -R -- {shlex.quote(self.username)} {shlex.quote(self.target_dir)}"
        )
        if not success:
            self.logger.error(f"Failed to set controller directory ownership: {error}")
            return False
        if not self.setup_environment_variables():
            return False

        if self._use_existing_vnc():
            self.logger.info("Using existing VNC; leaving .Xauthority unchanged")
            xauthority = self._resolve_existing_vnc_xauthority(display)
            if xauthority is None:
                self.logger.error(
                    f"Cannot start computer_controller on DISPLAY={display} without a valid Xauthority file"
                )
                self.logger.error(
                    "Set VNC_XAUTHORITY in config.env.linux to the Xauthority file for the existing VNC session, or run xhost for this user inside the VNC desktop"
                )
                return False
        else:
            # Fix any .Xauthority corruption before starting services
            self.logger.info("Checking and fixing .Xauthority if needed...")
            self._fix_xauthority_corruption()
            xauthority = "$HOME/.Xauthority"

        # Use interactive shell session to start services
        self.logger.info("Starting services in interactive shell session...")

        commands = [
            f"cd -- {shlex.quote(self.target_dir)} || exit 1",
            "pkill -f 'computer_controller' || true",
            "pkill -f 'browser_controller' || true",
            "pkill -f 'terminal_controller' || true",
            "sleep 2",
            "./stop.sh 2>/dev/null || true",
        ]

        if self._use_existing_vnc():
            commands.extend(
                [
                    f"export DISPLAY={display}",
                ]
            )
            if xauthority:
                if xauthority == NO_XAUTHORITY:
                    commands.append("unset XAUTHORITY")
                else:
                    commands.append(f"export XAUTHORITY={xauthority}")
            else:
                commands.append(
                    "test -f ~/.Xauthority && export XAUTHORITY=$HOME/.Xauthority || true"
                )
        else:
            success, _, error = self.execute("sudo rm -rf -- ~/.Xauthority")
            if not success:
                self.logger.error(f"Failed to reset the managed Xauthority file: {error}")
                return False
            commands.extend(
                [
                    "touch ~/.Xauthority",
                    "chmod 600 ~/.Xauthority",
                    f"env -u XAUTHORITY xauth add {display} . $(mcookie)",
                    "export XAUTHORITY=$HOME/.Xauthority",
                    f"export DISPLAY={display}",
                ]
            )

        commands.append("export NOCA_START_MODE=background")
        commands.append("export TERMINAL_USE_RELOAD=0")
        commands.append("export BROWSER_USE_RELOAD=0")
        commands.append("export COMPUTER_INTERACTION_RELOAD=0")
        commands.extend(
            [
                "set -a; . ./.env || exit 1; set +a",
                "mkdir -p logs",
                "export COMPUTER_INTERACTION_PORT=8000",
                "nohup bash -lc 'cd browser_controller && exec ../venv/bin/python launcher.py' > logs/browser_controller.log 2>&1 & echo $! > logs/browser_controller.pid",
                "nohup bash -lc 'exec venv/bin/python -m computer_controller.run_server' > logs/computer_controller.log 2>&1 & echo $! > logs/computer_controller.pid",
                "nohup bash -lc 'cd terminal_controller && exec ../venv/bin/python run_server.py' > logs/terminal_controller.log 2>&1 & echo $! > logs/terminal_controller.pid",
            ]
        )

        success, output, error = self.execute_interactive(commands, timeout=60)

        if not success:
            self.logger.warning(f"Interactive start failed: {error}")
            self.logger.info("====================================")
            self.logger.info("Automated service start failed.")
            self.logger.info("Please SSH into the machine and run:")
            self.logger.info(f"  cd {self.target_dir}")
            self.logger.info("  ./start.sh")
            self.logger.info("====================================")
        else:
            self.logger.info("Successfully started services via interactive shell")

        # Give services time to initialize
        self.logger.info("Waiting for services to initialize...")
        time.sleep(5)

        # Check services
        if not self.check_listening_ports():
            self.logger.warning("Not all services are running, checking logs...")
            # Check all service logs
            for service in ["computer_controller", "browser_controller", "terminal_controller"]:
                self.logger.info(f"=== {service} logs ===")
                self.execute(
                    f"tail -n 50 {self.target_dir}/logs/{service}.log 2>/dev/null || true"
                )
            return False

        return True

    def _resolve_existing_vnc_xauthority(self, display: str) -> Optional[str]:
        """Find an Xauthority file that can authenticate to the existing display."""
        self.logger.info(f"Resolving Xauthority for existing VNC display {display}...")
        python_cmd = f"{self.target_dir}/venv/bin/python"
        configured_xauthority = self.config.get("VNC_XAUTHORITY", "")
        xauthority_find_expr = self._xauthority_find_expression()
        probe = shlex.quote(self._xauthority_probe_code())
        quoted_python = shlex.quote(python_cmd)
        quoted_display = shlex.quote(display)
        no_xauthority_cmd = f"""probe_error=$(mktemp)
if DISPLAY={quoted_display} env -u XAUTHORITY {quoted_python} -c {probe} >/dev/null 2>"$probe_error"; then
  rm -f "$probe_error"
  printf '{NO_XAUTHORITY}\\n'
else
  reason=$(tr '\\n' ' ' < "$probe_error" | cut -c1-900)
  rm -f "$probe_error"
  printf 'noca-xauth: no-XAUTHORITY probe failed%s%s\\n' "${{reason:+: }}" "$reason" >&2
fi
exit 0"""
        _, no_xauthority_output, _ = self.execute(
            no_xauthority_cmd, timeout=30, use_sudo=False
        )
        if NO_XAUTHORITY in no_xauthority_output:
            self.logger.info(
                f"DISPLAY={display} is accessible without Xauthority for {self.username}"
            )
            return NO_XAUTHORITY

        cmd = f"""checked=0
for candidate in "{configured_xauthority}" "${{VNC_XAUTHORITY:-}}" "$HOME/.Xauthority" /run/user/$(id -u)/gdm/Xauthority /run/user/$(id -u)/.mutter-Xwaylandauth.* $(find /run/user/$(id -u) "$HOME" /localhome /tmp -maxdepth 4 -type f {xauthority_find_expr} -readable 2>/dev/null); do
  [ -n "$candidate" ] || continue
  [ -r "$candidate" ] || continue
  checked=$((checked + 1))
  probe_error=$(mktemp)
  if DISPLAY={quoted_display} XAUTHORITY="$candidate" {quoted_python} -c {probe} >/dev/null 2>"$probe_error"; then
    rm -f "$probe_error"
    printf '%s\\n' "$candidate"
    exit 0
  fi
  reason=$(tr '\\n' ' ' < "$probe_error" | cut -c1-900)
  rm -f "$probe_error"
  printf 'noca-xauth: candidate failed: %s%s%s\\n' "$candidate" "${{reason:+: }}" "$reason" >&2
done
printf 'noca-xauth: no valid Xauthority found for DISPLAY={display}; checked %s readable candidates\\n' "$checked" >&2
exit 1"""
        success, output, err = self.execute(cmd, timeout=60, use_sudo=False)
        if success and output.strip():
            xauthority = output.strip().splitlines()[-1]
            self.logger.info(f"Using Xauthority file for existing VNC: {xauthority}")
            return xauthority

        self.logger.warning(
            f"Could not verify an Xauthority file for DISPLAY={display}: {err}"
        )
        copied_xauthority = self._copy_valid_xauthority_for_existing_vnc(display)
        if copied_xauthority:
            return copied_xauthority

        self.logger.warning(
            "computer_controller may fail until VNC_XAUTHORITY points at a readable, valid Xauthority file"
        )
        return None

    def _copy_valid_xauthority_for_existing_vnc(self, display: str) -> Optional[str]:
        """Use sudo to copy a valid Xauthority cookie into the service user's home."""
        self.logger.info(
            "Trying sudo-assisted Xauthority discovery for existing VNC display..."
        )
        python_cmd = f"{self.target_dir}/venv/bin/python"
        configured_xauthority = self.config.get("VNC_XAUTHORITY", "")
        xauthority_find_expr = self._xauthority_find_expression()
        quoted_configured = shlex.quote(configured_xauthority)
        quoted_display = shlex.quote(display)
        quoted_python = shlex.quote(python_cmd)
        quoted_probe = shlex.quote(self._xauthority_probe_code())
        quoted_username = shlex.quote(self.username)

        script = f"""
set -u
NOCA_USER={quoted_username}
NOCA_HOME=$(getent passwd "$NOCA_USER" | cut -d: -f6)
[ -n "$NOCA_HOME" ] || exit 1
NOCA_XAUTH_OUT="$NOCA_HOME/.noca-xauthority"
NOCA_PROBE={quoted_probe}
NOCA_CANDIDATES=$(mktemp)
NOCA_SORTED_CANDIDATES=$(mktemp)
trap 'rm -f "$NOCA_CANDIDATES" "$NOCA_SORTED_CANDIDATES"' EXIT
add_candidate() {{
  [ -n "${{1:-}}" ] || return 0
  printf '%s\\n' "$1" >> "$NOCA_CANDIDATES"
}}
add_candidate {quoted_configured}
add_candidate "${{VNC_XAUTHORITY:-}}"
add_candidate "$NOCA_HOME/.Xauthority"
for candidate in /run/user/*/gdm/Xauthority /run/user/*/.mutter-Xwaylandauth.*; do
  add_candidate "$candidate"
done
for envfile in /proc/[0-9]*/environ; do
  [ -r "$envfile" ] || continue
  env_text=$({{ tr '\\0' '\\n' < "$envfile"; }} 2>/dev/null || true)
  printf '%s\\n' "$env_text" | grep -Eq '^DISPLAY=(:0|:0\\.0)$' || continue
  add_candidate "$(printf '%s\\n' "$env_text" | sed -n 's/^XAUTHORITY=//p' | tail -n 1)"
  env_home="$(printf '%s\\n' "$env_text" | sed -n 's/^HOME=//p' | tail -n 1)"
  env_runtime="$(printf '%s\\n' "$env_text" | sed -n 's/^XDG_RUNTIME_DIR=//p' | tail -n 1)"
  [ -n "$env_home" ] && add_candidate "$env_home/.Xauthority"
  if [ -n "$env_runtime" ]; then
    for candidate in "$env_runtime"/gdm/Xauthority "$env_runtime"/.mutter-Xwaylandauth.*; do
      add_candidate "$candidate"
    done
  fi
done
find /run/user /home /localhome /tmp /var/run -maxdepth 5 -type f {xauthority_find_expr} 2>/dev/null >> "$NOCA_CANDIDATES" || true
sort -u "$NOCA_CANDIDATES" > "$NOCA_SORTED_CANDIDATES"
checked=0
while IFS= read -r candidate; do
  [ -n "$candidate" ] || continue
  [ -r "$candidate" ] || continue
  checked=$((checked + 1))
  probe_error=$(mktemp)
  if ! DISPLAY={quoted_display} XAUTHORITY="$candidate" {quoted_python} -c "$NOCA_PROBE" >/dev/null 2>"$probe_error"; then
    reason=$(tr '\\n' ' ' < "$probe_error" | cut -c1-900)
    rm -f "$probe_error"
    printf 'noca-xauth: candidate failed: %s%s%s\\n' "$candidate" "${{reason:+: }}" "$reason" >&2
    continue
  fi
  rm -f "$probe_error"
  cp "$candidate" "$NOCA_XAUTH_OUT" || exit 1
  chown "$NOCA_USER:$(id -gn "$NOCA_USER")" "$NOCA_XAUTH_OUT" || exit 1
  chmod 600 "$NOCA_XAUTH_OUT" || exit 1
  printf '%s\\n' "$NOCA_XAUTH_OUT"
  exit 0
done < "$NOCA_SORTED_CANDIDATES"
printf 'noca-xauth: no valid Xauthority found for DISPLAY=%s; checked %s readable candidates\\n' {quoted_display} "$checked" >&2
exit 1
"""
        command = f"bash -lc {shlex.quote(script)}"
        success, output, err = self.execute(command, timeout=60, use_sudo=True)
        if success and output.strip():
            copied_path = output.strip().splitlines()[-1]
            self.logger.info(f"Copied valid Xauthority for services: {copied_path}")
            return copied_path

        self.logger.warning(f"Sudo-assisted Xauthority discovery failed: {err}")
        return None

    def _xauthority_probe_code(self) -> str:
        """Python snippet that reports concise X display auth errors."""
        return textwrap.dedent(
            """
            import os
            import sys
            from Xlib import display as xdisplay

            try:
                conn = xdisplay.Display(os.environ["DISPLAY"])
                conn.close()
            except Exception as exc:
                print(f"{exc.__class__.__module__}.{exc.__class__.__name__}: {exc}", file=sys.stderr)
                sys.exit(1)
            """
        ).strip()

    def _xauthority_find_expression(self) -> str:
        """Return a find expression for common X11 and GNOME/Xwayland auth files."""
        return (
            "\\( -name '*Xauthority*' "
            "-o -name '.Xauthority' "
            "-o -name '.mutter-Xwaylandauth.*' "
            "-o -iname '*xauth*' "
            "-o -iname '*waylandauth*' \\)"
        )

    def _fix_xauthority_corruption(self) -> None:
        """Fix corrupted .Xauthority file that has become a directory."""
        self.logger.info("Checking for .Xauthority corruption...")

        # Check if .Xauthority exists and is a directory
        success, output, _ = self.execute(
            "test -d ~/.Xauthority && echo 'IS_DIR' || echo 'NOT_DIR'"
        )

        if success and "IS_DIR" in output:
            self.logger.info("Found .Xauthority as directory, fixing...")

            # Look for actual .Xauthority files inside the directory
            success, files_output, _ = self.execute(
                "ls -la ~/.Xauthority/ 2>/dev/null || true"
            )
            if files_output:
                self.logger.info(f"Contents of .Xauthority directory:\n{files_output}")

            # Try to extract a valid .Xauthority file
            possible_files = [".Xauthority", ".Xauthority.1", ".Xauthority.bak"]
            extracted = False

            for filename in possible_files:
                file_path = f"~/.Xauthority/{filename}"
                success, exists, _ = self.execute(
                    f"test -f {file_path} && echo 'EXISTS'"
                )

                if success and "EXISTS" in exists:
                    self.logger.info(f"Found {file_path}, extracting...")
                    # Move the file to a temp location
                    self.execute(
                        f"cp {file_path} ~/.Xauthority.tmp 2>/dev/null || true"
                    )
                    # Check if the temp file was created
                    success, temp_exists, _ = self.execute(
                        "test -f ~/.Xauthority.tmp && echo 'EXISTS'"
                    )

                    if success and "EXISTS" in temp_exists:
                        # Remove the corrupted directory
                        self.execute("sudo rm -rf ~/.Xauthority")
                        # Move the file back
                        self.execute("mv ~/.Xauthority.tmp ~/.Xauthority")
                        # Set proper permissions
                        self.execute("chmod 600 ~/.Xauthority")
                        extracted = True
                        self.logger.info("Successfully extracted .Xauthority file")
                        break

            if not extracted:
                # No valid file found, remove directory and create new file
                self.logger.info("No valid .Xauthority file found, creating new...")
                success, _, err = self.execute("sudo rm -rf ~/.Xauthority")
                self.execute("touch ~/.Xauthority")
                self.execute("chmod 600 ~/.Xauthority")

                # Generate new xauth cookie using mcookie (more reliable)
                self.logger.info("Generating new xauth cookie...")
                self.execute(
                    "env -u XAUTHORITY xauth add :1 . $(mcookie) 2>/dev/null || true"
                )
                self.execute(
                    "env -u XAUTHORITY xauth add :0 . $(mcookie) 2>/dev/null || true"
                )

        # Ensure proper permissions on .Xauthority
        self.execute("test -f ~/.Xauthority && chmod 600 ~/.Xauthority || true")

        # Also check for the user that will run the services
        self.logger.info("Ensuring .Xauthority is accessible...")
        success, xauth_info, _ = self.execute(
            "ls -la ~/.Xauthority 2>/dev/null || echo 'NO_XAUTH'"
        )
        if success and "NO_XAUTH" not in xauth_info:
            self.logger.info(f".Xauthority info: {xauth_info.strip()}")

    def setup_vnc(self) -> bool:
        """Setup TigerVNC server based on configuration."""
        self.logger.info("=== Setting up TigerVNC Server ===")

        # Get VNC configuration
        vnc_port = int(self.config.get("VNC_PORT", "5901"))
        vnc_password = self.config.get("VNC_PASSWORD", "sample_vnc")

        if self._use_existing_vnc():
            return self._verify_existing_vnc(self._vnc_display(), vnc_port)

        display_num = vnc_port - 5900

        # Install TigerVNC
        if not self._install_vnc_packages("xfce4"):
            return False

        # Configure VNC password
        if not self._configure_vnc(vnc_password):
            return False

        # Start VNC server
        if not self._start_vnc_server(display_num):
            return False

        self.logger.info(f"✅ TigerVNC server setup completed on port {vnc_port}")
        return True

    def _use_existing_vnc(self) -> bool:
        """Return True when setup should reuse a pre-existing VNC server."""
        vnc_mode = self.config.get("VNC_MODE", "managed").strip().lower()
        if vnc_mode in {"existing", "external", "reuse"}:
            return True

        vnc_setup = self.config.get("VNC_SETUP")
        return vnc_setup is not None and vnc_setup.strip().lower() in {
            "0",
            "false",
            "no",
            "off",
        }

    def _vnc_display_num(self) -> int:
        """Calculate X display number from the configured VNC port."""
        return self._display_num_from_display(self._vnc_display())

    def _vnc_display(self) -> str:
        configured_display = self.config.get("VNC_DISPLAY", "").strip()
        if configured_display:
            if configured_display.startswith(":"):
                return configured_display
            return f":{configured_display}"

        vnc_port = int(self.config.get("VNC_PORT", "5901"))
        return f":{vnc_port - 5900}"

    def _display_num_from_display(self, display: str) -> int:
        """Extract numeric display value from strings like :0 or :1.0."""
        return int(display.lstrip(":").split(".", 1)[0])

    def _verify_existing_vnc(self, display: str, port: int) -> bool:
        """Verify that an external VNC server is listening before using it."""
        display_num = self._display_num_from_display(display)
        self.logger.info(
            f"Using existing VNC server on port {port} for display {display}"
        )

        success, output, err = self.execute(
            "(ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null || true) "
            f"| grep -E 'LISTEN.*(:|\\.){port}([[:space:]]|$)' || true"
        )
        if not success:
            self.logger.error(f"Failed to check listening ports for VNC: {err}")
            return False

        if not self._port_is_listening(output, port):
            self.logger.error(
                f"VNC_MODE=existing requested, but no listener was found on port {port}"
            )
            self.logger.error(
                f"Start the existing VNC server on port {port} or update VNC_PORT"
            )
            return False

        self.logger.info(f"✅ Existing VNC listener found on port {port}")
        success, output, _ = self.execute(
            f"test -S /tmp/.X11-unix/X{display_num} && echo FOUND || true"
        )
        if "FOUND" not in output:
            self.logger.warning(
                f"VNC port {port} is listening, but /tmp/.X11-unix/X{display_num} was not found"
            )
            self.logger.warning(
                "Service startup may fail if DISPLAY/Xauthority is not available to the SSH user"
            )
        return True

    def _port_is_listening(self, output: str, port: int) -> bool:
        """Parse ss/netstat output for a listening TCP port."""
        suffixes = (f":{port}", f".{port}")
        for line in output.splitlines():
            if "LISTEN" not in line:
                continue
            for field in line.split():
                if field.endswith(suffixes):
                    return True
        return False

    def _execute_package_command_with_apt_retry(
        self, command: str, timeout: int = 600
    ) -> Tuple[bool, str, str]:
        """Retry failed APT installs once after refreshing package metadata."""
        result = self.execute(command, timeout=timeout)
        if result[0] or not command.startswith("apt-get install "):
            return result

        self.logger.warning(
            "APT package install failed; refreshing package metadata and retrying once"
        )
        refresh_result = self.execute("apt-get update", timeout=timeout)
        if not refresh_result[0]:
            return refresh_result

        retry_command = command.replace(
            "apt-get install ",
            "apt-get install --fix-missing ",
            1,
        )
        return self.execute(retry_command, timeout=timeout)

    def _install_vnc_packages(self, desktop: str) -> bool:
        """Install VNC server and desktop environment packages across different distributions."""
        self.logger.info("Installing VNC server and desktop environment...")

        # Detect distribution
        dist_info = {}
        success, output, _ = self.execute("cat /etc/os-release")
        if success:
            for line in output.split("\n"):
                if "=" in line:
                    key, value = line.split("=", 1)
                    dist_info[key] = value.strip('"')

        dist_id = dist_info.get("ID", "").lower()
        dist_id_like = dist_info.get("ID_LIKE", "").lower()
        self.logger.info(f"Detected distribution: {dist_id} (like: {dist_id_like})")

        # Distribution-specific VNC and desktop package mappings
        vnc_commands = []
        desktop_commands = []
        package_check_cmd = None

        if dist_id in ["ubuntu", "debian"] or "debian" in dist_id_like:
            # Debian/Ubuntu
            vnc_commands = [
                "apt-get update",
                "apt-get install -y tigervnc-standalone-server tigervnc-common tigervnc-tools",
            ]
            desktop_commands = ["apt-get install -y xfce4 xfce4-goodies"]
            package_check_cmd = "dpkg -l tigervnc-standalone-server"

        elif (
            dist_id in ["rhel", "centos", "rocky", "almalinux", "ol", "fedora"]
            or "rhel" in dist_id_like
            or "fedora" in dist_id_like
        ):
            # Red Hat family
            vnc_commands = [
                "yum install -y tigervnc-server --allowerasing || dnf install -y tigervnc-server --allowerasing"
            ]
            desktop_commands = [
                "yum groupinstall -y 'Xfce' || dnf groupinstall -y 'Xfce' || yum install -y @xfce-desktop || dnf install -y @xfce-desktop"
            ]
            package_check_cmd = "rpm -q tigervnc-server"

        elif (
            dist_id in ["opensuse", "sles", "opensuse-leap", "opensuse-tumbleweed"]
            or "suse" in dist_id_like
        ):
            # openSUSE/SUSE
            vnc_commands = ["zypper install -y tigervnc xorg-x11-Xvnc"]
            desktop_commands = ["zypper install -y -t pattern xfce"]
            package_check_cmd = "rpm -q tigervnc"

        elif dist_id == "arch" or "arch" in dist_id_like:
            # Arch Linux
            vnc_commands = ["pacman -Sy --noconfirm tigervnc"]
            desktop_commands = ["pacman -Sy --noconfirm xfce4 xfce4-goodies"]
            package_check_cmd = "pacman -Q tigervnc"

        elif dist_id == "alpine":
            # Alpine Linux
            vnc_commands = ["apk update", "apk add tigervnc"]
            desktop_commands = ["apk add xfce4 xfce4-terminal"]
            package_check_cmd = "apk info -e tigervnc"

        else:
            # Generic fallback - try multiple approaches
            self.logger.warning(
                f"Unknown distribution: {dist_id}, trying generic approach"
            )
            vnc_commands = [
                "apt-get update && apt-get install -y tigervnc-standalone-server tigervnc-common || true",
                "yum install -y tigervnc-server || true",
                "dnf install -y tigervnc-server || true",
                "zypper install -y tigervnc || true",
                "apk add tigervnc || true",
                "pacman -Sy --noconfirm tigervnc || true",
            ]
            desktop_commands = [
                "apt-get install -y xfce4 || true",
                "yum groupinstall -y 'Xfce' || true",
                "dnf groupinstall -y 'Xfce' || true",
                "zypper install -y -t pattern xfce || true",
                "apk add xfce4 || true",
                "pacman -Sy --noconfirm xfce4 || true",
            ]

        # Install VNC server
        self.logger.info("Installing VNC server packages...")
        vnc_installed = False
        for cmd in vnc_commands:
            success, _, err = self._execute_package_command_with_apt_retry(cmd)
            if success:
                vnc_installed = True
            else:
                self.logger.warning(f"Command failed: {cmd} - {err}")

        if not vnc_installed and package_check_cmd:
            # Check if it was already installed
            success, _, _ = self.execute(package_check_cmd)
            vnc_installed = success

        if not vnc_installed:
            self.logger.error("Failed to install VNC server")
            return False

        # Install desktop environment
        self.logger.info(f"Installing {desktop} desktop environment...")
        desktop_installed = False
        for cmd in desktop_commands:
            success, _, err = self._execute_package_command_with_apt_retry(cmd)
            if success:
                desktop_installed = True
            else:
                self.logger.warning(f"Command failed: {cmd} - {err}")

        if not desktop_installed:
            self.logger.warning(
                "Desktop environment installation may have failed, continuing anyway..."
            )

        # Verify TigerVNC installation
        # First try to refresh PATH and find vncserver
        self.logger.info("Verifying TigerVNC installation...")

        # Try multiple methods to find vncserver
        # Method 1: Direct path check (common locations)
        vnc_paths = [
            "/usr/bin/vncserver",
            "/usr/local/bin/vncserver",
            "/opt/tigervnc/bin/vncserver",
            "/usr/sbin/vncserver",
        ]

        for vnc_path in vnc_paths:
            success, output, _ = self.execute(
                f"test -x {vnc_path} && echo 'FOUND: {vnc_path}'"
            )
            if success and "FOUND" in output:
                self.logger.info(f"✅ TigerVNC installed: {vnc_path}")
                return True

        # Method 2: Try to find it with locate/find
        success, output, _ = self.execute(
            "find /usr -name vncserver -type f 2>/dev/null | head -1"
        )
        if success and output.strip():
            self.logger.info(f"✅ TigerVNC installed: {output.strip()}")
            return True

        # Method 3: Check if the package was installed using package manager
        # Try different package managers
        package_checks = [
            ("rpm -q tigervnc-server", "tigervnc-server"),  # Red Hat family
            (
                "dpkg -l tigervnc-standalone-server",
                "tigervnc-standalone-server",
            ),  # Debian/Ubuntu
            ("rpm -q tigervnc", "tigervnc"),  # openSUSE
            ("pacman -Q tigervnc", "tigervnc"),  # Arch
            ("apk info -e tigervnc", "tigervnc"),  # Alpine
        ]

        for check_cmd, package_name in package_checks:
            success, output, _ = self.execute(check_cmd)
            if success and package_name in output:
                self.logger.info(f"✅ VNC package installed: {output.strip()}")
                # Even if we can't find the binary yet, the package is installed
                self.logger.warning("Binary not in PATH yet, but package is installed")
                return True

        self.logger.error("TigerVNC installation verification failed")
        return False

    def _configure_vnc(self, password: str) -> bool:
        """Configure TigerVNC server password."""
        self.logger.info("Configuring TigerVNC password...")

        # Create VNC directory
        vncpasswd_cmd = "vncpasswd"
        for vnc_path in (
            "/usr/bin/vncpasswd",
            "/usr/local/bin/vncpasswd",
            "/opt/tigervnc/bin/vncpasswd",
            "/usr/sbin/vncpasswd",
        ):
            success, output, _ = self.execute(
                f"test -x {vnc_path} && echo FOUND", use_sudo=False
            )
            if success and output.strip() == "FOUND":
                vncpasswd_cmd = vnc_path
                break

        command = f"""set -eu
umask 077
mkdir -p "$HOME/.vnc"
tmp=$(mktemp "$HOME/.vnc/passwd.XXXXXXXX")
trap 'rm -f -- "$tmp"' EXIT
{vncpasswd_cmd} -f > "$tmp"
test -s "$tmp"
mv -fT -- "$tmp" "$HOME/.vnc/passwd"
"""
        success, _, error = self.execute(
            command, use_sudo=False, input_data=password + "\n"
        )
        if not success:
            self.logger.error(f"Failed to set the VNC password: {error}")
        return success

    def _start_vnc_server(self, display_num: int) -> bool:
        """Start TigerVNC server using modern systemd approach."""
        self.logger.info(f"Starting TigerVNC server on display :{display_num}...")

        # Get resolution from config
        vnc_resolution = self.config.get("VNC_RESOLUTION", "1920x1080")

        # Step 1: Configure the vncserver.users file
        # Try different config locations
        vnc_config_dirs = [
            "/etc/tigervnc",
            "/etc/vnc",
            "/etc/systemd/system",
        ]

        vnc_users_file = None
        for config_dir in vnc_config_dirs:
            # Check if directory exists or can be created
            success, _, _ = self.execute(f"sudo mkdir -p {config_dir}")
            if success:
                vnc_users_file = f"{config_dir}/vncserver.users"
                self.logger.info(f"Configuring {vnc_users_file}...")
                break

        if vnc_users_file:
            # Clear any existing entry for this display
            self.execute(
                f"sudo sed -i '/^:{display_num}=/d' {vnc_users_file} 2>/dev/null || true"
            )
            # Add new entry
            users_config = f":{display_num}={self.username}"
            self.execute(
                "sudo sh -c 'printf \"%s\\n\" \"$1\" >> \"$2\"' sh "
                f"{shlex.quote(users_config)} {shlex.quote(vnc_users_file)}"
            )

        # Step 2: Create the user's VNC config directory and files
        self.logger.info("Setting up user VNC configuration...")
        self.execute("mkdir -p ~/.vnc")

        # Create the config file with session and geometry settings
        config_content = f"""session=xfce4-session
geometry={vnc_resolution}
alwaysshared"""
        self.execute(f"cat > ~/.vnc/config << 'EOF'\n{config_content}\nEOF")

        # Step 3: Copy the systemd service template
        self.logger.info("Setting up systemd service...")
        service_name = f"vncserver@:{display_num}.service"

        # Check if template exists (try multiple locations)
        template_locations = [
            "/lib/systemd/system/vncserver@.service",
            "/usr/lib/systemd/system/vncserver@.service",
            "/etc/systemd/system/vncserver@.service",
            "/lib/systemd/system/tigervncserver@.service",
            "/usr/lib/systemd/system/tigervncserver@.service",
        ]

        template_path = None
        for location in template_locations:
            success, output, _ = self.execute(
                f"test -f {location} && echo '{location}'"
            )
            if success and location in output:
                template_path = location
                break

        if template_path:
            self.logger.info(f"Found systemd template at: {template_path}")

            # Copy the template
            self.execute(f"sudo cp {template_path} /etc/systemd/system/{service_name}")

            # Modify the service file to add restart options
            # First, check if the file already has a [Service] section
            self.execute(
                f"sudo sed -i '/^\\[Install\\]/i Restart=on-success\\nRestartSec=15\\n' /etc/systemd/system/{service_name}"
            )

            # Reload systemd daemon
            self.execute("sudo systemctl daemon-reload")

            # Step 4: Start the VNC service
            self.logger.info(f"Starting VNC service {service_name}...")
            success, output, err = self.execute(f"sudo systemctl start {service_name}")

            if not success:
                self.logger.error(f"Failed to start VNC service: {err}")
                # Try to get more information
                self.execute(f"sudo systemctl status {service_name}")
                self.execute("sudo journalctl -xe --no-pager | tail -50")

            # Give service time to start
            time.sleep(5)

            # Step 5: Check if service is running
            success, status_output, _ = self.execute(
                f"sudo systemctl is-active {service_name}"
            )

            if success and "active" in status_output:
                self.logger.info("✅ VNC service is active")

                # Enable the service to start on boot
                self.execute(f"sudo systemctl enable {service_name}")

                # Verify VNC server process is running
                success, ps_output, _ = self.execute(
                    f"ps aux | grep -E 'Xvnc.*:{display_num}' | grep -v grep"
                )

                if ps_output and ps_output.strip():
                    self.logger.info(
                        f"✅ VNC server process found: {ps_output.strip()}"
                    )

                    port = 5900 + display_num
                    self._configure_firewall_for_vnc(port)

                    self.logger.info(
                        f"✅ VNC server started successfully on display :{display_num}"
                    )
                    self.logger.info(f"VNC server listening on port {port}")
                    self.logger.info(
                        f"Connect with: vncviewer {self.hostname}:{display_num}"
                    )
                    self.logger.info(
                        f"Or via SSH tunnel: ssh -L {port}:localhost:{port} {self.username}@{self.hostname}"
                    )

                    # Setup basic X11 access
                    self.logger.info("Setting up X11 access...")
                    self.execute(
                        f"DISPLAY=:{display_num} xhost +local: 2>/dev/null || true"
                    )

                    return True
            else:
                self.logger.error("VNC service is not active")
                self.execute(f"sudo systemctl status {service_name}")

        # If systemd approach fails, try the legacy method with proper password path
        self.logger.warning("Systemd approach failed, trying legacy vncserver...")

        # Reuse the password file already installed by setup_vnc.
        success, _, _ = self.execute('test -s "$HOME/.vnc/passwd"', use_sudo=False)
        if not success:
            self.logger.error("The VNC password file is missing")
            return False

        # Find Xvnc binary
        xvnc_cmd = "Xvnc"
        for xvnc_path in [
            "/usr/bin/Xvnc",
            "/usr/local/bin/Xvnc",
            "/opt/tigervnc/bin/Xvnc",
            "/usr/sbin/Xvnc",
        ]:
            success, output, _ = self.execute(f"test -x {xvnc_path} && echo 'FOUND'")
            if success and "FOUND" in output:
                xvnc_cmd = xvnc_path
                self.logger.info(f"Found Xvnc at: {xvnc_path}")
                break

        # Try starting with Xvnc directly
        cmd = f"{xvnc_cmd} :{display_num} -geometry {vnc_resolution} -depth 24 -rfbauth ~/.vnc/passwd -rfbport {5900 + display_num} &"
        success, output, err = self.execute(cmd)

        time.sleep(5)

        # Check if Xvnc started
        success, ps_output, _ = self.execute(
            f"ps aux | grep -E 'Xvnc.*:{display_num}' | grep -v grep"
        )

        if ps_output and ps_output.strip():
            self.logger.info("✅ Started VNC using direct Xvnc command")
            port = 5900 + display_num
            self._configure_firewall_for_vnc(port)

            # Setup basic X11 access
            self.logger.info("Setting up X11 access...")
            self.execute(f"DISPLAY=:{display_num} xhost +local: 2>/dev/null || true")

            return True

        self.logger.error("Failed to start VNC server using any method")
        self._diagnose_vnc_failure(display_num)
        return False

    def _diagnose_vnc_failure(self, display_num: int) -> None:
        """Diagnose why VNC server failed to start."""
        self.logger.info("=== VNC Diagnostics ===")

        # Check for any VNC processes
        self.logger.info("Checking for any VNC processes...")
        self.execute("ps aux | grep -i vnc | grep -v grep")

        # Check VNC logs
        self.logger.info("Checking VNC logs...")
        self.execute("ls -la ~/.vnc/ 2>/dev/null || true")
        self.execute(
            "find ~/.vnc -name '*.log' -exec tail -20 {} \\; 2>/dev/null || true"
        )

        # Check systemd logs
        self.logger.info("Checking systemd logs...")
        self.execute(
            f"sudo journalctl -u vncserver@:{display_num} --no-pager | tail -50"
        )

        # Check for lock files
        self.execute(
            f"ls -la /tmp/.X{display_num}-lock /tmp/.X11-unix/X{display_num} 2>/dev/null || true"
        )

        # Check VNC configuration files
        self.logger.info("Checking VNC configuration...")
        # Check vncserver.users in multiple locations
        self.execute(
            "cat /etc/tigervnc/vncserver.users 2>/dev/null || cat /etc/vnc/vncserver.users 2>/dev/null || cat /etc/systemd/system/vncserver.users 2>/dev/null || true"
        )
        self.execute("cat ~/.vnc/config 2>/dev/null || true")
        self.execute("ls -la /etc/systemd/system/vncserver@* 2>/dev/null || true")
        self.execute("ls -la /lib/systemd/system/*vnc* 2>/dev/null || true")
        self.execute("ls -la /usr/lib/systemd/system/*vnc* 2>/dev/null || true")

    def _configure_firewall_for_vnc(self, port: int) -> None:
        """Configure firewall to allow VNC connections across different distributions."""
        self.logger.info(f"Opening firewall port {port} for VNC...")

        # Try different firewall management systems
        firewall_configured = False

        # Method 1: firewalld (Red Hat family, newer systems)
        success, _, _ = self.execute("which firewall-cmd")
        if success:
            self.logger.info("Using firewalld...")
            # Check if firewalld is running
            success, _, _ = self.execute("sudo systemctl is-active firewalld")
            if success:
                # Add VNC service and port
                cmds = [
                    "sudo firewall-cmd --add-service=vnc-server --permanent",
                    f"sudo firewall-cmd --add-port={port}/tcp --permanent",
                    "sudo firewall-cmd --reload",
                ]
                for cmd in cmds:
                    self.execute(cmd)
                firewall_configured = True

        # Method 2: ufw (Ubuntu/Debian)
        if not firewall_configured:
            success, _, _ = self.execute("which ufw")
            if success:
                self.logger.info("Using ufw...")
                # Check if ufw is active
                success, output, _ = self.execute("sudo ufw status")
                if success and "Status: active" in output:
                    self.execute(f"sudo ufw allow {port}/tcp")
                    firewall_configured = True

        # Method 3: iptables (older systems, fallback)
        if not firewall_configured:
            success, _, _ = self.execute("which iptables")
            if success:
                self.logger.info("Using iptables...")
                # Add iptables rule
                self.execute(f"sudo iptables -I INPUT -p tcp --dport {port} -j ACCEPT")
                # Try to save rules (different commands for different distros)
                self.execute(
                    "sudo service iptables save 2>/dev/null || sudo iptables-save > /etc/iptables/rules.v4 2>/dev/null || true"
                )
                firewall_configured = True

        # Method 4: nftables (newer alternative to iptables)
        if not firewall_configured:
            success, _, _ = self.execute("which nft")
            if success:
                self.logger.info("Using nftables...")
                self.execute(
                    f"sudo nft add rule inet filter input tcp dport {port} accept"
                )
                firewall_configured = True

        if firewall_configured:
            self.logger.info("✅ Firewall configured for VNC access")
        else:
            self.logger.warning("⚠️  No firewall system found or firewall is disabled")
            self.logger.info(f"Please manually open port {port} if needed")

    def run_full_setup(self) -> bool:
        """Run the complete setup process."""
        self.logger.info("Starting Linux machine setup process")

        try:
            # Connect to the machine
            if not self.connect():
                return False

            # Install Git
            if not self.install_git():
                self.logger.error("Git installation failed")
                return False

            # Install Python 3.11+
            if not self.install_python311():
                self.logger.error("Python 3.11+ installation failed")
                return False

            # Setup VNC (required for computer_controller service - needs X11 auth)
            if not self.setup_vnc():
                self.logger.error("VNC setup failed")
                return False

            # Setup repository and run scripts
            if not self.setup_repository():
                self.logger.error("Repository setup failed")
                return False

            # Final check of listening ports
            self.check_listening_ports()

            self.logger.info("Setup process completed successfully!")
            self.logger.info("\n=== Connection Information ===")
            self.logger.info(f"SSH: ssh {self.username}@{self.hostname}")
            vnc_port = self.config.get("VNC_PORT", "5901")
            self.logger.info(f"VNC: {self.hostname}:{vnc_port}")
            self.logger.info(f"Computer service: https://{self.hostname}:8000")
            self.logger.info(
                f"Browser and terminal services: https://{self.hostname}:8001, :8002"
            )
            self.logger.info("==============================")
            return True

        except Exception as e:
            self.logger.error(f"Setup process failed with error: {e}")
            return False
        finally:
            self.disconnect()


def main():
    """Main function to parse arguments and run setup."""
    parser = argparse.ArgumentParser(
        description="SSH into Linux machine and run setup commands"
    )
    parser.add_argument("hostname", help="IP address or hostname of the Linux machine")
    parser.add_argument("username", help="Username for SSH connection")
    parser.add_argument("--password-stdin", action="store_true", help="Read the SSH password from stdin")
    parser.add_argument("--port", type=int, default=22, help="SSH port (default: 22)")

    args = parser.parse_args()

    if args.password_stdin:
        password = sys.stdin.readline().rstrip("\r\n")
    elif sys.stdin.isatty():
        password = getpass("SSH password: ")
    else:
        parser.error("Use --password-stdin when running without a terminal")
    if not password:
        parser.error("SSH password must not be empty")

    setup = LinuxSSHSetup(args.hostname, args.username, password, args.port)
    success = setup.run_full_setup()

    if success:
        print("\n✅ Setup completed successfully!")
        sys.exit(0)
    else:
        print("\n❌ Setup failed!")
        sys.exit(1)


if __name__ == "__main__":
    main()
