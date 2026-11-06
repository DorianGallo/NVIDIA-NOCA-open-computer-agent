#!/usr/bin/env python3
"""
Windows SSH Setup Script
========================

This script connects to a Windows machine via SSH and performs the following setup:
1. Install WinGet PowerShell module
2. Install Git using WinGet
3. Install PsTools for interactive sessions
4. Clone the nemocua-services repository
5. Run setup and start scripts
6. Check listening ports

Configuration:
    Edit config.env file to customize:
    - GIT_TOKEN: GitHub personal access token
    - REPO_URL: Repository URL to clone
    - TARGET_DIR: Directory where to clone the repository
    - SERVICE_PORTS: Comma-separated list of ports to check

Usage:
    python windows_ssh_setup.py <ip> <username> <password>
"""

import argparse
import logging
import os
import re
import sys
import time
from typing import Optional, Tuple

import paramiko
from paramiko.ssh_exception import AuthenticationException, SSHException


def load_env_config() -> tuple:
    """Load configuration from config.env file."""
    config = {
        "GIT_TOKEN": "sample_token",
        "REPO_URL": "github.com/NVIDIA/NemoCUA.git",
        "TARGET_DIR": "C:\\nemocua-services",
        "SERVICE_PORTS": "8000,8001,8002",
        "NVCF_API_KEY": "",  # NVIDIA Cloud Functions API key
    }
    config_file = "config.env"

    # Try to load from config.env, config.env.windows, then fallback to config.env.example
    for try_file in ["config.env", "config.env.windows", "config.env.example"]:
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


def clean_console_output(text: str) -> str:
    """Remove ANSI control characters from console output."""
    # Remove ANSI escape sequences
    ansi_escape = re.compile(r"\x1B(?:[@-Z\\-_]|\[[0-?]*[ -/]*[@-~])")
    text = ansi_escape.sub("", text)

    # Remove other control characters but keep newlines
    text = "".join(char for char in text if char == "\n" or char.isprintable())

    # Remove empty lines and normalize whitespace
    lines = [line.strip() for line in text.splitlines()]
    return "\n".join(line for line in lines if line)


class WindowsSSHSetup:
    """Handles SSH connection and Windows setup commands."""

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
            "github.com/NVIDIA/NemoCUA.git",
        )
        # Use Windows-style paths
        self.checkout_dir = self.config.get("TARGET_DIR", "C:\\nemocua-services").replace("/", "\\")
        subdir = self.config.get("REPO_SUBDIR", "controllers").replace("/", "\\").strip("\\")
        if ":" in subdir or ".." in subdir.split("\\"):
            raise ValueError("REPO_SUBDIR must stay inside the repository")
        self.target_dir = self.checkout_dir.rstrip("\\") + ("\\" + subdir if subdir else "")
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
                logging.FileHandler("windows_setup.log"),
            ],
        )
        return logging.getLogger(__name__)

    def connect(self) -> bool:
        """Establish SSH connection to the Windows machine."""
        try:
            self.ssh_client = paramiko.SSHClient()
            self.ssh_client.set_missing_host_key_policy(paramiko.AutoAddPolicy())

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
            self.logger.error(f"SSH connection failed: {e}")
            return False
        except Exception as e:
            self.logger.error(f"Unexpected error during connection: {e}")
            return False

    def disconnect(self):
        """Close SSH connection."""
        if self.ssh_client:
            self.ssh_client.close()
            self.logger.info("SSH connection closed")

    def execute_command(
        self, command: str, timeout: int = 300
    ) -> Tuple[bool, str, str]:
        """
        Execute a command on the remote Windows machine.

        Args:
            command: Command to execute
            timeout: Command timeout in seconds

        Returns:
            Tuple of (success, stdout, stderr)
        """
        if not self.ssh_client:
            return False, "", "No SSH connection established"

        try:
            self.logger.info(f"Executing: {command}")

            stdin, stdout, stderr = self.ssh_client.exec_command(
                command, timeout=timeout, get_pty=True
            )

            # Read output and clean control characters
            stdout_output = clean_console_output(
                stdout.read().decode("utf-8", errors="ignore")
            )
            stderr_output = clean_console_output(
                stderr.read().decode("utf-8", errors="ignore")
            )
            exit_code = stdout.channel.recv_exit_status()

            success = exit_code == 0

            if stdout_output.strip():
                self.logger.info(f"STDOUT:\n{stdout_output}")
            if stderr_output.strip():
                self.logger.warning(f"STDERR:\n{stderr_output}")
            if not success:
                self.logger.error(f"Command failed with exit code: {exit_code}")

            return success, stdout_output, stderr_output

        except Exception as e:
            error_msg = f"Error executing command: {e}"
            self.logger.error(error_msg)
            return False, "", error_msg

    def restart_ssh_session(self) -> bool:
        """Restart the SSH session to pick up environment changes."""
        self.logger.info("Restarting SSH session to pick up environment changes...")
        try:
            # Close current connection
            if self.ssh_client:
                self.ssh_client.close()
                time.sleep(2)  # Give it a moment to properly close

            # Reconnect
            return self.connect()
        except Exception as e:
            self.logger.error(f"Failed to restart SSH session: {e}")
            return False

    def install_winget(self) -> bool:
        """Install WinGet PowerShell module."""
        self.logger.info("=== Installing WinGet PowerShell Module ===")

        # Check if WinGet is already available
        success, stdout, stderr = self.execute_command("winget --version")

        if success and "not recognized" not in stdout.lower():
            self.logger.info(f"WinGet is already available: {stdout.strip()}")
            return True

        self.logger.info("WinGet not detected, installing...")

        # Install WinGet PowerShell module
        powershell_script = """
$progressPreference = 'silentlyContinue'
Install-PackageProvider -Name NuGet -Force
Install-Module -Name Microsoft.WinGet.Client -Force -Repository PSGallery -AllowClobber | Out-Null
Repair-WinGetPackageManager
"""

        # Execute PowerShell script
        command = f'powershell -Command "{powershell_script}"'
        success, stdout, stderr = self.execute_command(command, timeout=600)

        # Give it time to settle
        time.sleep(5)

        # Restart session to pick up PATH changes
        self.restart_ssh_session()

        # Check if WinGet is now working
        success_check, stdout_check, _ = self.execute_command("winget --version")

        if success_check and "not recognized" not in stdout_check.lower():
            self.logger.info(
                f"✅ WinGet installed successfully: {stdout_check.strip()}"
            )
            return True
        else:
            self.logger.error("WinGet installation failed")
            return False

    def install_git(self) -> bool:
        """Install Git using WinGet or direct download as fallback."""
        self.logger.info("=== Installing Git ===")

        # Check if Git is already installed
        success, stdout, _ = self.execute_command("git --version")

        if success and "not recognized" not in stdout.lower():
            self.logger.info(f"Git is already installed: {stdout.strip()}")
            return True

        self.logger.info("Git not detected, installing...")

        # Try WinGet first, then fallback to direct download
        install_script = """
# First ensure WinGet sources are properly configured
Write-Output "Configuring WinGet sources..."
try {
    # Reset and update sources
    winget source reset --force
    winget source update
    
    # List available sources
    Write-Output "Available sources:"
    winget source list
    
    # Try installing Git (avoiding source specification to let WinGet choose)
    Write-Output "Attempting Git installation with WinGet..."
    winget install --id Git.Git --exact --silent --accept-package-agreements
    
    # Check if installation was successful
    if ($LASTEXITCODE -eq 0) {
        Write-Output "Git installed successfully via WinGet"
        exit 0
    }
    
    # Try alternative package ID
    Write-Output "Trying alternative package ID..."
    winget install --id Git.Git --silent
    if ($LASTEXITCODE -eq 0) {
        Write-Output "Git installed successfully"
        exit 0
    }
} catch {
    Write-Output "WinGet installation error: $_"
}

# If WinGet fails, download directly
Write-Output "WinGet failed. Attempting direct Git installation..."
try {
    $gitUrl = 'https://github.com/git-for-windows/git/releases/download/v2.43.0.windows.1/Git-2.43.0-64-bit.exe'
    $installerPath = Join-Path $env:TEMP 'GitInstaller.exe'
    
    # Download installer
    Write-Output "Downloading from: $gitUrl"
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -Uri $gitUrl -OutFile $installerPath -UseBasicParsing
    
    if (Test-Path $installerPath) {
        $fileSize = (Get-Item $installerPath).Length
        Write-Output "Download complete. File size: $fileSize bytes"
        Write-Output "Running Git installer..."
        $process = Start-Process -FilePath $installerPath -ArgumentList '/VERYSILENT','/NORESTART','/NOCANCEL','/SP-','/CLOSEAPPLICATIONS','/RESTARTAPPLICATIONS' -Wait -PassThru
        $exitCode = $process.ExitCode
        Remove-Item -Path $installerPath -Force -ErrorAction SilentlyContinue
        
        if ($exitCode -eq 0) {
            Write-Output "Git installer completed successfully"
            
            # Update PATH
            $machinePath = [System.Environment]::GetEnvironmentVariable('Path', 'Machine')
            $userPath = [System.Environment]::GetEnvironmentVariable('Path', 'User')
            $env:Path = "$machinePath;$userPath"
            
            # Verify installation
            $gitPath = (Get-Command git -ErrorAction SilentlyContinue).Path
            if ($gitPath) {
                Write-Output "Git found at: $gitPath"
                exit 0
            } else {
                # Try common Git installation paths
                $gitPaths = @(
                    'C:\Program Files\Git\cmd\git.exe',
                    'C:\Program Files (x86)\Git\cmd\git.exe',
                    'C:\Git\cmd\git.exe'
                )
                foreach ($path in $gitPaths) {
                    if (Test-Path $path) {
                        Write-Output "Git found at: $path"
                        exit 0
                    }
                }
            }
        }
        Write-Output "Git installer failed with exit code: $exitCode"
    }
} catch {
    Write-Output "Direct installation failed: $_"
}

exit 1
"""
        success, stdout, stderr = self.execute_command(
            f'powershell -NoProfile -ExecutionPolicy Bypass -Command "{install_script}"',
            timeout=600,
        )

        if not success:
            self.logger.error("Git installation failed through all methods")
            self.logger.error(f"Installation output:\n{stdout}\n{stderr}")
            return False

        # Give Windows time to update PATH
        time.sleep(5)

        # Restart session to pick up PATH changes
        self.restart_ssh_session()

        # Check if Git is available
        success_check, stdout_check, _ = self.execute_command("git --version")

        if success_check and "not recognized" not in stdout_check.lower():
            self.logger.info(f"✅ Git installed successfully: {stdout_check.strip()}")
            return True
        else:
            self.logger.warning("Git installed but not accessible in PATH")
            return True  # Installation succeeded, PATH needs time

    def install_pstools(self) -> bool:
        """Install PsTools (includes PsExec) using direct download."""
        self.logger.info("=== Installing PsTools ===")

        # Check if psexec is already available
        success, stdout, _ = self.execute_command("psexec -accepteula -h")

        if success and "not recognized" not in stdout.lower():
            self.logger.info("PsExec is already installed")
            return True

        self.logger.info("PsExec not detected, installing...")

        # Try WinGet with correct syntax
        winget_script = """
Write-Output "Attempting PsTools installation via WinGet..."
try {
    # Update sources
    winget source update
    
    # Try installing PsTools without specifying source
    winget install --id Microsoft.Sysinternals.PsTools --exact --silent --accept-package-agreements
    if ($LASTEXITCODE -eq 0) {
        Write-Output "PsTools installed via WinGet"
        exit 0
    }
    
    # Try without exact match
    winget install Microsoft.Sysinternals.PsTools --silent
    if ($LASTEXITCODE -eq 0) {
        Write-Output "PsTools installed via WinGet"
        exit 0
    }
} catch {
    Write-Output "WinGet installation failed: $_"
}
exit 1
"""
        success, stdout, stderr = self.execute_command(
            f'powershell -NoProfile -ExecutionPolicy Bypass -Command "{winget_script}"',
            timeout=300,
        )

        # If WinGet fails, use direct download immediately
        if not success or "No package found" in stdout or "0x8a15000f" in stdout:
            self.logger.warning(
                "WinGet failed or package not found, using direct download..."
            )

            # Download and extract PsTools directly from Microsoft
            install_script = """
$progressPreference = 'silentlyContinue'
$psToolsUrl = 'https://download.sysinternals.com/files/PSTools.zip'
$psToolsPath = Join-Path $env:TEMP 'PSTools.zip'
$psToolsExtractPath = 'C:\\Windows\\System32'

try {
    Write-Output "Downloading PsTools from: $psToolsUrl"
    
    # Download PSTools
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    $webClient = New-Object System.Net.WebClient
    $webClient.DownloadFile($psToolsUrl, $psToolsPath)
    
    if (Test-Path $psToolsPath) {
        $fileSize = (Get-Item $psToolsPath).Length
        Write-Output "Download complete. File size: $fileSize bytes"
        Write-Output "Extracting to: $psToolsExtractPath"
        
        # Extract to System32 for system-wide access
        Expand-Archive -Path $psToolsPath -DestinationPath $psToolsExtractPath -Force
        
        # Clean up
        Remove-Item $psToolsPath -Force -ErrorAction SilentlyContinue
        
        # Accept EULA for all users
        Write-Output "Setting EULA acceptance in registry..."
        REG ADD 'HKCU\\Software\\Sysinternals\\PsExec' /v EulaAccepted /t REG_DWORD /d 1 /f
        REG ADD 'HKLM\\Software\\Sysinternals\\PsExec' /v EulaAccepted /t REG_DWORD /d 1 /f
        
        # Verify psexec.exe exists
        $psexecPath = Join-Path $psToolsExtractPath 'psexec.exe'
        if (Test-Path $psexecPath) {
            Write-Output "PsTools installed successfully at: $psexecPath"
            exit 0
        } else {
            Write-Output "PsExec.exe not found after extraction"
            exit 1
        }
    } else {
        Write-Output "Download failed - file not found"
        exit 1
    }
} catch {
    Write-Output "PsTools installation failed: $_"
    Write-Output "Error details: $($_.Exception.Message)"
    exit 1
}
"""
            success, stdout, stderr = self.execute_command(
                f'powershell -NoProfile -ExecutionPolicy Bypass -Command "{install_script}"',
                timeout=300,
            )

            if not success:
                self.logger.error(
                    f"Direct PsTools installation failed: {stdout}\n{stderr}"
                )
                return False
            else:
                self.logger.info("PsTools installed via direct download")

        # Accept EULA
        self.execute_command("psexec -accepteula")

        # Give Windows time to update PATH
        time.sleep(5)

        # Restart session to pick up PATH changes
        self.restart_ssh_session()

        # Verify PsExec is available
        success_check, stdout_check, _ = self.execute_command("psexec -h")

        if success_check and "not recognized" not in stdout_check.lower():
            self.logger.info("✅ PsExec installed successfully")
            return True
        else:
            self.logger.error("PsExec installation failed")
            return False

    def setup_environment_variables(self) -> bool:
        """Setup environment variables on the Windows machine."""
        self.logger.info("=== Setting up Environment Variables ===")

        # Create a batch file with environment variables that can be called
        env_file_path = os.path.join(self.target_dir, "set_env.bat").replace("/", "\\")

        # Build the batch file content
        env_content = []
        env_content.append("@echo off")
        env_content.append("rem Environment variables for nemocua-services")
        env_content.append("rem Auto-generated by setup script")
        env_content.append("")

        # Add all config variables as set commands
        for key, value in self.config.items():
            # Skip empty values and default passwords/tokens
            if value and value != "sample_token":
                env_content.append(f'set "{key}={value}"')
                if key != "GIT_TOKEN":  # Don't log sensitive values
                    self.logger.info(f"Setting {key}={value}")
                else:
                    self.logger.info(f"Setting {key}=<hidden>")

        # Check if NVCF_API_KEY was in config, if not check local environment
        if "NVCF_API_KEY" not in self.config or not self.config.get("NVCF_API_KEY"):
            local_api_key = os.environ.get("NVCF_API_KEY")
            if local_api_key:
                env_content.append(f'set "NVCF_API_KEY={local_api_key}"')
                self.logger.info(
                    "Found NVCF_API_KEY in local environment, passing it to remote"
                )
                self.logger.info("Setting NVCF_API_KEY=<hidden>")

        # Join all lines
        env_file_content = "\n".join(env_content)

        # Write the batch file
        self.logger.info(f"Writing environment variables to {env_file_path}")

        # Use PowerShell to write the file properly
        ps_cmd = f"""
$content = @'
{env_file_content}
'@
$content | Out-File -FilePath '{env_file_path}' -Encoding ASCII
"""
        success, _, err = self.execute_command(
            f'powershell -NoProfile -ExecutionPolicy Bypass -Command "{ps_cmd}"'
        )
        if not success:
            self.logger.error(f"Failed to write environment file: {err}")
            return False

        # Also set system environment variables for persistence
        self.logger.info("Setting system environment variables...")
        for key, value in self.config.items():
            if (
                value and value != "sample_token" and key != "GIT_TOKEN"
            ):  # Don't persist GIT_TOKEN
                # Use setx to set permanent environment variables
                self.execute_command(f'setx {key} "{value}" /M')

        # Add NVCF_API_KEY if available
        if "NVCF_API_KEY" not in self.config or not self.config.get("NVCF_API_KEY"):
            local_api_key = os.environ.get("NVCF_API_KEY")
            if local_api_key:
                self.execute_command(f'setx NVCF_API_KEY "{local_api_key}" /M')

        self.logger.info("✅ Environment variables configured")
        return True

    def setup_repository(self) -> bool:
        """Clone repository and run setup scripts."""
        self.logger.info("=== Setting up Repository ===")

        # Check if repository already exists
        success, stdout, _ = self.execute_command(
            f'if (Test-Path "{self.checkout_dir}") {{ echo "EXISTS" }}'
        )

        if "EXISTS" in stdout:
            self.logger.info("Repository directory already exists...")
            # Check if it's a valid git repository
            success_git, stdout_git, _ = self.execute_command(
                f'Set-Location "{self.checkout_dir}"; git status'
            )

            if success_git and "fatal" not in stdout_git.lower():
                self.logger.info(
                    "Valid git repository found, using existing version..."
                )
                return self._run_setup_scripts()
            else:
                self.logger.warning(
                    "Directory exists but is not a valid git repository, removing it..."
                )
                # Remove the existing directory
                self.execute_command(
                    f'Remove-Item -Path "{self.checkout_dir}" -Recurse -Force'
                )

        # Clone repository with token
        self.logger.info(f"Cloning repository to {self.checkout_dir}...")

        # Create parent directory if it doesn't exist
        # Handle Windows paths properly
        if "\\" in self.checkout_dir:
            parent_dir = "\\".join(self.checkout_dir.split("\\")[:-1])
        else:
            parent_dir = os.path.dirname(self.checkout_dir)

        if parent_dir:
            self.logger.info(f"Creating parent directory: {parent_dir}")
            self.execute_command(
                f'New-Item -ItemType Directory -Force -Path "{parent_dir}"'
            )

        remote = f"https://{self.repo_url}"
        if self.git_token not in ("", "sample_token", "your_github_token_here", "project_access_token"):
            remote = f"https://x-access-token:{self.git_token}@{self.repo_url}"
        clone_command = f'git clone "{remote}" "{self.checkout_dir}"' 

        success, stdout, stderr = self.execute_command(clone_command, timeout=300)
        if not success:
            self.logger.error("Failed to clone repository")
            return False

        # Run setup and start scripts
        return self._run_setup_scripts()

    def _run_setup_scripts(self) -> bool:
        """Helper method to run setup and start scripts."""
        self.logger.info(f"Running scripts in: {self.target_dir}")

        # Run setup script
        self.logger.info("Running setup script...")
        success, stdout, stderr = self.execute_command(
            f'Set-Location "{self.target_dir}"; & .\\setup.bat', timeout=600
        )

        if not success:
            self.logger.warning("Setup script failed, but continuing...")

        # Setup environment variables before starting services
        if not self.setup_environment_variables():
            self.logger.warning(
                "Failed to setup environment variables, continuing anyway..."
            )

        # Run start script
        self.logger.info("Running start script...")

        # First, check what sessions are available
        self.logger.info("Checking available sessions...")
        session_check, session_out, _ = self.execute_command("query session")

        active_session = None
        if session_check:
            self.logger.info(f"Available sessions:\n{session_out}")

            # Parse the session output to find active sessions
            for line in session_out.split("\n"):
                if "Active" in line or "active" in line:
                    # Extract session ID from the line
                    parts = line.split()
                    for i, part in enumerate(parts):
                        if part.lower() == "active" and i > 0:
                            # Session ID is typically before 'Active'
                            try:
                                # Check if previous part is a number
                                session_id = int(parts[i - 1])
                                active_session = session_id
                                self.logger.info(f"Found active session: {session_id}")
                                break
                            except ValueError:
                                # Try to find session number in the line
                                for p in parts:
                                    if p.isdigit():
                                        active_session = int(p)
                                        self.logger.info(
                                            f"Found active session: {active_session}"
                                        )
                                        break
                    if active_session:
                        break

        # If no active session found, try common session IDs
        if active_session is None:
            self.logger.warning(
                "No active session detected, trying common session IDs..."
            )
            # Try sessions 1 and 2
            for session_id in [2, 1, 0]:
                test_cmd = f'psexec -accepteula -s -i {session_id} cmd /c echo "Session {session_id} works"'
                test_success, test_out, _ = self.execute_command(test_cmd, timeout=10)
                if test_success and "works" in test_out:
                    active_session = session_id
                    self.logger.info(f"Session {session_id} is responsive")
                    break

        # Use the detected session or default to 0
        session_to_use = active_session if active_session is not None else 0
        self.logger.info(f"Using session {session_to_use} for psexec")

        # Run with detected session
        # First call set_env.bat to set environment variables
        self.logger.info("Setting environment variables...")
        env_success, env_stdout, env_stderr = self.execute_command(
            f'psexec -accepteula -s -i {session_to_use} -w "{self.target_dir}" cmd /c set_env.bat',
            timeout=60,
        )

        if not env_success:
            self.logger.warning(f"set_env.bat failed: {env_stderr}")

        # Then call start.bat
        self.logger.info("Starting services...")
        success, stdout, stderr = self.execute_command(
            f'psexec -accepteula -d -s -i {session_to_use} -w "{self.target_dir}" cmd /c start.bat',
            timeout=300,
        )

        if not success:
            self.logger.warning(f"Start script failed on session {session_to_use}")
            self.logger.error(f"Start script output: {stdout}\n{stderr}")

        else:
            self.logger.info(
                f"Successfully started services on session {session_to_use}"
            )

        # Give services time to initialize
        self.logger.info("Waiting 5 seconds for services to initialize...")
        time.sleep(5)

        return True

    def check_listening_ports(self) -> bool:
        """Check listening ports and verify if services are running."""
        self.logger.info("=== Checking Listening Ports ===")

        # Get all network connections
        success, stdout, stderr = self.execute_command("netstat -an")

        if success:
            running_services = []
            all_listening = []

            for line in stdout.split("\n"):
                if "LISTENING" in line:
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
                print(f"❌ No nemocua services detected on ports {ports_list}")
                self.logger.warning(
                    f"No nemocua services detected on ports {ports_list}"
                )

            # Show some listening ports
            print("\n=== Sample Listening Ports ===")
            for line in all_listening[:10]:
                print(line)
            if len(all_listening) > 10:
                print(f"... and {len(all_listening) - 10} more ports")

            return len(running_services) > 0
        else:
            self.logger.error("Failed to check listening ports")
            return False

    def install_python(self) -> bool:
        """Install Python if not already installed."""
        self.logger.info("=== Checking Python Installation ===")

        # Check if Python is already installed
        success, stdout, _ = self.execute_command("python --version")

        if success and "Python 3" in stdout:
            self.logger.info(f"Python is already installed: {stdout.strip()}")
            return True

        self.logger.info("Python not detected, installing...")

        # Download and install Python directly
        install_script = """
$progressPreference = 'silentlyContinue'
$pythonUrl = 'https://www.python.org/ftp/python/3.11.7/python-3.11.7-amd64.exe'
$installerPath = Join-Path $env:TEMP 'python-installer.exe'

try {
    Write-Output "Downloading Python installer..."
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -Uri $pythonUrl -OutFile $installerPath
    
    if (Test-Path $installerPath) {
        Write-Output "Running Python installer..."
        # Install Python with PATH addition and pip
        $process = Start-Process -FilePath $installerPath -ArgumentList '/quiet','InstallAllUsers=1','PrependPath=1','Include_pip=1','Include_test=0' -Wait -PassThru
        $exitCode = $process.ExitCode
        Remove-Item -Path $installerPath -Force -ErrorAction SilentlyContinue
        
        if ($exitCode -eq 0) {
            Write-Output "Python installed successfully"
            
            # Update PATH
            $machinePath = [System.Environment]::GetEnvironmentVariable('Path', 'Machine')
            $env:Path = $machinePath
            
            exit 0
        } else {
            Write-Output "Python installer failed with exit code: $exitCode"
            exit 1
        }
    }
} catch {
    Write-Output "Python installation failed: $_"
    exit 1
}
"""
        success, stdout, stderr = self.execute_command(
            f'powershell -NoProfile -ExecutionPolicy Bypass -Command "{install_script}"',
            timeout=600,
        )

        if not success:
            self.logger.error(f"Python installation failed: {stdout}\n{stderr}")
            return False

        # Restart session to pick up PATH changes
        self.restart_ssh_session()

        # Verify Python is available
        success_check, stdout_check, _ = self.execute_command("python --version")

        if success_check and "Python 3" in stdout_check:
            self.logger.info(
                f"✅ Python installed successfully: {stdout_check.strip()}"
            )
            return True
        else:
            self.logger.error("Python installation failed")
            return False

    def run_full_setup(self) -> bool:
        """Run the complete setup process."""
        self.logger.info("Starting Windows machine setup process")

        try:
            # Connect to the machine
            if not self.connect():
                return False

            # Install WinGet
            if not self.install_winget():
                self.logger.error("WinGet installation failed, continuing anyway...")

            # Install Git
            if not self.install_git():
                self.logger.error("Git installation failed, aborting")
                return False

            # Install PsTools
            if not self.install_pstools():
                self.logger.error("PsTools installation failed, continuing anyway...")

            # Setup repository
            if not self.setup_repository():
                self.logger.error("Repository setup failed")
                return False

            # Install Python if setup.bat fails
            if not self.install_python():
                self.logger.error("Python installation failed, continuing anyway...")

            # Check listening ports
            self.check_listening_ports()

            self.logger.info("Setup process completed successfully!")
            return True

        except Exception as e:
            self.logger.error(f"Setup process failed with error: {e}")
            return False
        finally:
            self.disconnect()


def main():
    """Main function to parse arguments and run setup."""
    parser = argparse.ArgumentParser(
        description="SSH into Windows machine and run setup commands"
    )
    parser.add_argument(
        "hostname", help="IP address or hostname of the Windows machine"
    )
    parser.add_argument("username", help="Username for SSH connection")
    parser.add_argument("password", help="Password for SSH connection")
    parser.add_argument("--port", type=int, default=22, help="SSH port (default: 22)")

    args = parser.parse_args()

    # Create setup instance and run
    setup = WindowsSSHSetup(args.hostname, args.username, args.password, args.port)
    success = setup.run_full_setup()

    if success:
        print("\n✅ Setup completed successfully!")
        sys.exit(0)
    else:
        print("\n❌ Setup failed!")
        sys.exit(1)


if __name__ == "__main__":
    main()
