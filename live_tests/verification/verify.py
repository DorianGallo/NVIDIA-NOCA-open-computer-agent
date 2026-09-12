#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Native CLI qualification and CI reporting; Python standard library only."""

import argparse
import functools
import hashlib
import http.server
import json
import os
from pathlib import Path, PurePosixPath
import platform
import re
import shlex
import shutil
import signal
import subprocess
import tarfile
import tempfile
import threading
import time
import xml.etree.ElementTree as ET


ROOT = Path(__file__).resolve().parents[2]
MANIFEST = Path(__file__).with_name("profiles.json")
VERSION = "0.0.0-dev-v1"
TESTS = {
    "host": "native_cli", "unit-tests": "native_cli", "cli-smoke": "native_cli",
    "inference-contracts": "provider_contracts",
    "package": "artifact", "archive": "artifact", "install": "artifact",
    "checksum-rejection": "artifact",
}
REQUIRED_FILES = {
    "nemocua", "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md",
    "THIRD_PARTY_DEPENDENCIES.csv", "THIRD_PARTY_NPM_DEPENDENCIES.csv",
    "third_party/licenses/README.md",
}


def load_manifest(path=MANIFEST):
    data = json.loads(Path(path).read_text())
    if data.get("schema_version") != 1 or not data.get("profiles"):
        raise ValueError("Expected schema_version 1 and nonempty profiles")
    capabilities = data["capabilities"]
    if len(set(capabilities)) != len(capabilities) or not set(TESTS.values()) <= set(capabilities):
        raise ValueError("Invalid capability list")
    providers = data.get("inference_providers", [])
    provider_ids = set()
    required_providers = {"openai", "anthropic", "local"}
    for provider in providers:
        identity = provider.get("id", "")
        if not re.fullmatch(r"[a-z0-9-]+", identity) or identity in provider_ids:
            raise ValueError("Invalid or duplicate inference provider ID: " + identity)
        provider_ids.add(identity)
        if provider.get("type") not in ("openai", "anthropic", "local"):
            raise ValueError("Unsupported inference provider type: " + identity)
        if provider.get("wire_protocol") not in ("openai", "anthropic-messages"):
            raise ValueError("Unsupported inference wire protocol: " + identity)
        if not isinstance(provider.get("requires_base_url"), bool):
            raise ValueError("Inference provider requires_base_url must be boolean: " + identity)
        credential_env = provider.get("credential_env")
        if credential_env is not None and not re.fullmatch(r"[A-Z][A-Z0-9_]+", credential_env):
            raise ValueError("Invalid inference provider credential env: " + identity)
    if not required_providers <= provider_ids:
        raise ValueError("Missing required inference providers: " + ", ".join(sorted(required_providers - provider_ids)))
    providers_by_id = {provider["id"]: provider for provider in providers}
    if (providers_by_id["local"]["credential_env"] is not None
            or not providers_by_id["local"]["requires_base_url"]):
        raise ValueError("Local inference must be credential-free and require an explicit base URL")
    for identity in ("openai", "anthropic"):
        if not providers_by_id[identity]["credential_env"]:
            raise ValueError(identity + " inference must declare a credential environment variable")
    ids = set()
    for profile in data["profiles"]:
        identity = profile["id"]
        if not re.fullmatch(r"[a-z0-9-]+", identity) or identity in ids:
            raise ValueError("Invalid or duplicate profile ID: " + identity)
        ids.add(identity)
        if profile["goos"] not in ("linux", "darwin") or profile["goarch"] not in ("amd64", "arm64"):
            raise ValueError("Unsupported platform: " + identity)
        if profile["environment"] not in ("native", "wsl2"):
            raise ValueError("Unsupported environment: " + identity)
        if profile["environment"] == "wsl2" and profile["goos"] != "linux":
            raise ValueError("WSL2 requires the Linux artifact")
        if profile["support_status"] not in ("planned", "candidate", "qualified", "limited"):
            raise ValueError("Invalid support status: " + identity)
        if not set(profile["blockers"]) <= set(capabilities):
            raise ValueError("Unknown blocked capability: " + identity)
        if profile["runner"] is None:
            if not profile.get("runner_reason"):
                raise ValueError("Missing runner reason: " + identity)
        elif not re.fullmatch(r"[a-zA-Z0-9_.-]+", profile["runner"]):
            raise ValueError("Invalid runner label: " + identity)
    return data


def probe_host():
    release = platform.release()
    translated = False
    if platform.system() == "Darwin":
        result = subprocess.run(["sysctl", "-in", "sysctl.proc_translated"], capture_output=True, text=True)
        translated = result.stdout.strip() == "1"
    kernel = release.lower()
    wsl = "microsoft" in kernel or "wsl" in kernel or bool(os.environ.get("WSL_INTEROP"))
    return {
        "goos": {"Linux": "linux", "Darwin": "darwin"}.get(platform.system(), platform.system().lower()),
        "goarch": {"x86_64": "amd64", "aarch64": "arm64"}.get(platform.machine().lower(), platform.machine().lower()),
        "environment": "wsl2" if wsl and ("wsl2" in kernel or "microsoft-standard" in kernel) else "wsl1" if wsl else "native",
        "kernel": release, "os_version": platform.platform(), "rosetta": translated,
        "python": platform.python_version(),
        "runner_os": os.environ.get("RUNNER_OS"), "runner_arch": os.environ.get("RUNNER_ARCH"),
    }


def check_host(profile, observed):
    for key in ("goos", "goarch", "environment"):
        if observed[key] != profile[key]:
            raise ValueError(f"{key}: observed {observed[key]}, expected {profile[key]}")
    if observed["rosetta"]:
        raise ValueError("Rosetta execution cannot qualify a native Intel host")
    runner_arch = {"X64": "amd64", "ARM64": "arm64"}.get(observed.get("runner_arch"))
    if runner_arch and runner_arch != profile["goarch"]:
        raise ValueError("Runner architecture does not match the requested native profile")


def sha256(path):
    digest = hashlib.sha256()
    with Path(path).open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def inspect_archive(path, binary_path):
    """Inspect every member, then copy only the regular CLI binary."""
    with tarfile.open(path, "r:gz") as archive:
        members = archive.getmembers()
        names = set()
        for member in members:
            name = PurePosixPath(member.name)
            if name.is_absolute() or ".." in name.parts or member.name in names:
                raise ValueError("Unsafe or duplicate archive member: " + member.name)
            if not (member.isfile() or member.isdir()):
                raise ValueError("Archive links and special files are not allowed: " + member.name)
            names.add(member.name)
        if not REQUIRED_FILES <= names:
            raise ValueError("Missing archive files: " + ", ".join(sorted(REQUIRED_FILES - names)))
        for name in REQUIRED_FILES:
            member = archive.getmember(name)
            if not member.isfile() or member.size == 0:
                raise ValueError("Required member is not a nonempty file: " + name)
        binary = archive.getmember("nemocua")
        if binary.mode & 0o111 == 0:
            raise ValueError("CLI binary is not executable")
        with archive.extractfile(binary) as source, Path(binary_path).open("wb") as target:
            shutil.copyfileobj(source, target)
    Path(binary_path).chmod(0o755)


def outcome(cases):
    for status in ("failed", "blocked", "not_run"):
        if any(case["status"] == status for case in cases):
            return status
    return "passed" if cases else "not_run"


def capability_results(manifest, profile, cases):
    results = {}
    for capability in manifest["capabilities"]:
        relevant = [case for case in cases if case["capability"] == capability]
        reason = profile["blockers"].get(capability)
        if reason:
            results[capability] = {"status": "blocked", "reason": reason}
        elif relevant:
            results[capability] = {"status": outcome(relevant), "tests": [case["id"] for case in relevant]}
        else:
            results[capability] = {"status": "not_run", "reason": "Live qualification is outside this suite."}
    return results


def write_json(path, data):
    Path(path).write_text(json.dumps(data, indent=2) + "\n")


class Verification:
    def __init__(self, manifest, profile, output):
        self.manifest, self.profile, self.output = manifest, profile, output
        self.cases = [{"id": name, "capability": capability, "status": "not_run", "duration_seconds": 0,
                       "reason": "Prerequisite did not complete."} for name, capability in TESTS.items()]
        self.environment = {
            "observed": probe_host(), "profile": profile,
            "inference_providers": manifest["inference_providers"],
            "started_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        }

    def step(self, name, action, failure_status="failed"):
        case = next(case for case in self.cases if case["id"] == name)
        started = time.monotonic()
        try:
            action()
            case.update(status="passed", reason="")
        except (OSError, ValueError, subprocess.SubprocessError, tarfile.TarError) as error:
            case.update(status=failure_status, reason=str(error))
        case["duration_seconds"] = round(time.monotonic() - started, 3)
        print(f"{self.profile['id']}: {name}: {case['status']}", flush=True)
        self.save()
        return case["status"] == "passed"

    def command(self, argv, env, timeout=120):
        with (self.output / "commands.log").open("a") as log:
            log.write("\n$ " + shlex.join([str(arg) for arg in argv]) + "\n")
            log.flush()
            with tempfile.TemporaryFile(mode="w+") as capture:
                process = subprocess.Popen(argv, cwd=ROOT, env=env, stdout=capture, stderr=subprocess.STDOUT, start_new_session=True)
                timed_out = False
                try:
                    process.wait(timeout=timeout)
                except subprocess.TimeoutExpired:
                    timed_out = True
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait()
                capture.seek(0)
                output = capture.read()
                log.write(output + f"\nexit={process.returncode}\n")
        if timed_out:
            raise ValueError(f"Command timed out after {timeout}s: {argv[0]}; see commands.log")
        return process.returncode, output

    def checked(self, argv, env, timeout=120):
        code, output = self.command(argv, env, timeout)
        if code:
            raise ValueError(f"Command exited {code}: {argv[0]}; see commands.log")
        return output

    def save(self):
        write_json(self.output / "environment.json", self.environment)
        result = {"schema_version": 1, "profile_id": self.profile["id"], "suite": "artifact-and-native-cli",
                  "support_status": self.profile["support_status"], "status": outcome(self.cases),
                  "inference_providers": [p["id"] for p in self.manifest["inference_providers"]],
                  "capabilities": capability_results(self.manifest, self.profile, self.cases), "tests": self.cases}
        write_json(self.output / "results.json", result)
        skipped = sum(case["status"] in ("blocked", "not_run") for case in self.cases)
        failures = sum(case["status"] == "failed" for case in self.cases)
        suite = ET.Element("testsuite", name=self.profile["id"], tests=str(len(self.cases)), failures=str(failures), skipped=str(skipped))
        for case in self.cases:
            node = ET.SubElement(suite, "testcase", name=case["id"], classname=case["capability"], time=str(case["duration_seconds"]))
            if case["status"] == "failed":
                ET.SubElement(node, "failure", message=case["reason"])
            elif case["status"] != "passed":
                ET.SubElement(node, "skipped", message=case["reason"])
        ET.ElementTree(suite).write(self.output / "junit.xml", encoding="utf-8", xml_declaration=True)


class QuietHandler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


def run_native(manifest, profile, output):
    output.mkdir(parents=True, exist_ok=False)
    verification = Verification(manifest, profile, output)
    verification.save()
    go_environment = {}

    def preflight():
        check_host(profile, verification.environment["observed"])
        go_environment.update(json.loads(verification.checked(
            ["go", "env", "-json", "GOHOSTOS", "GOHOSTARCH", "GOMODCACHE", "GOCACHE", "GOPATH"], os.environ.copy())))
        for key in ("goos", "goarch"):
            if go_environment["GOHOST" + key[2:].upper()] != profile[key]:
                raise ValueError("Go toolchain host does not match the native profile")

    if not verification.step("host", preflight, "blocked"):
        return 1
    with tempfile.TemporaryDirectory(prefix="nemocua-verify-") as temporary:
        work = Path(temporary)
        test_home = work / "test home"
        test_home.mkdir()
        env = os.environ.copy()
        for name in ("GOMODCACHE", "GOCACHE", "GOPATH"):
            env[name] = go_environment[name]
        # Scope user state to child processes; retain explicitly configured Go caches.
        env.update(HOME=str(test_home), XDG_CONFIG_HOME=str(test_home / ".config"),
                   CGO_ENABLED="0", GOOS=profile["goos"], GOARCH=profile["goarch"], LC_ALL="C")
        env.pop("GITHUB_OUTPUT", None)
        verification.step("unit-tests", lambda: verification.checked(["go", "test", "-count=1", "-timeout=10m", "./..."], env, 1200))
        verification.step("inference-contracts", lambda: verification.checked(
            ["go", "test", "-count=1", "-timeout=5m", "./internal/router"], env, 600))
        release = work / "releases" / "download" / ("v" + VERSION)
        release.mkdir(parents=True)
        package_ok = verification.step("package", lambda: verification.checked(
            ["bash", str(ROOT / "scripts/package-cli.sh"), VERSION, profile["goos"], profile["goarch"], str(release)], env, 900))
        if not package_ok:
            return 1
        archive = release / f"nemocua_{VERSION}_{profile['goos']}_{profile['goarch']}.tar.gz"
        binary = work / "nemocua"

        def archive_check():
            inspect_archive(archive, binary)
            metadata = verification.checked(["go", "version", "-m", str(binary)], env)
            for key in ("goos", "goarch"):
                if not re.search(r"\b" + key.upper() + "=" + profile[key] + r"\s", metadata):
                    raise ValueError("Binary build metadata does not match " + key)
            verification.environment["artifact"] = {"filename": archive.name, "sha256": sha256(archive), "build_metadata": metadata}
            verification.environment["commit"] = verification.checked(["git", "rev-parse", "HEAD"], env).strip()
            verification.environment["worktree_dirty"] = bool(verification.checked(["git", "status", "--porcelain"], env).strip())
            verification.environment["go_version"] = verification.checked(["go", "version"], env).strip()

        if not verification.step("archive", archive_check):
            return 1
        (release / "checksums.txt").write_text(f"{sha256(archive)}  {archive.name}\n")
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(QuietHandler, directory=str(work)))
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            install_dir = work / "install path with spaces"
            install_env = dict(env, NEMOCUA_INSTALL_BASE_URL=f"http://127.0.0.1:{server.server_port}",
                               NEMOCUA_INSTALL_VERSION=VERSION, NEMOCUA_INSTALL_DIR=str(install_dir),
                               NO_PROXY="127.0.0.1,localhost", no_proxy="127.0.0.1,localhost")

            def install_check():
                verification.checked(["sh", str(ROOT / "scripts/install.sh")], install_env)
                if sha256(install_dir / "nemocua") != sha256(binary):
                    raise ValueError("Installed binary differs from packaged binary")
                installed_version = verification.checked([str(install_dir / "nemocua"), "version"], env)
                expected = f"nemocua {VERSION} (commit: {verification.environment['commit']},"
                if not installed_version.startswith(expected):
                    raise ValueError("Installed version/commit mismatch")

            if verification.step("install", install_check):
                def cli_smoke():
                    help_text = verification.checked([str(install_dir / "nemocua"), "--help"], env)
                    if "Usage:" not in help_text or "Available Commands:" not in help_text:
                        raise ValueError("CLI help is missing usage or available commands")
                verification.step("cli-smoke", cli_smoke)

            def reject_checksum():
                (release / "checksums.txt").write_text(f"{'0' * 64}  {archive.name}\n")
                bad_dir = work / "rejected install"
                bad_env = dict(install_env, NEMOCUA_INSTALL_DIR=str(bad_dir))
                code, rejection = verification.command(["sh", str(ROOT / "scripts/install.sh")], bad_env)
                if code == 0 or (bad_dir / "nemocua").exists() or f"{archive.name}: FAILED" not in rejection:
                    raise ValueError("Expected checksum-specific rejection without installing a binary")

            verification.step("checksum-rejection", reject_checksum)
        finally:
            server.shutdown()
            server.server_close()
            thread.join()
    return 0 if outcome(verification.cases) == "passed" else 1


def summarize(manifest, evidence):
    lines = ["## Platform verification", "", "Results cover artifact installation, native CLI checks, and credential-free provider contracts. Live inference and support policy remain separate.", "",
             "| Profile | Artifact | Native CLI | Provider contracts | Gateway | Live inference | Linked services | Agent task | Recovery |",
             "| --- | --- | --- | --- | --- | --- | --- | --- | --- |"]
    missing_or_failed = False
    reasons = []
    for profile in manifest["profiles"]:
        path = evidence / profile["id"] / "results.json"
        capabilities = capability_results(manifest, profile, [])
        if path.exists():
            result = json.loads(path.read_text())
            if result.get("profile_id") != profile["id"] or result.get("schema_version") != 1:
                raise ValueError("Mismatched evidence: " + str(path))
            cases = result.get("tests", [])
            if (result.get("suite") != "artifact-and-native-cli"
                    or result.get("inference_providers") != [p["id"] for p in manifest["inference_providers"]]
                    or len(cases) != len(TESTS)
                    or {case.get("id") for case in cases} != set(TESTS)
                    or any(case.get("capability") != TESTS[case["id"]]
                           or case.get("status") not in ("passed", "failed", "blocked", "not_run") for case in cases)):
                raise ValueError("Incomplete or invalid evidence: " + str(path))
            capabilities = capability_results(manifest, profile, cases)
            status = outcome(cases)
            if result.get("status") != status or result.get("capabilities") != capabilities:
                raise ValueError("Evidence status disagrees with its tests: " + str(path))
            missing_or_failed |= bool(profile["runner"]) and status != "passed"
        else:
            for capability in ("artifact", "native_cli"):
                capabilities[capability] = {"status": "blocked", "reason": profile.get("runner_reason", "Native job did not produce evidence.")}
            missing_or_failed |= bool(profile["runner"])
        lines.append("| " + " | ".join([profile["label"]] + [capabilities[cap]["status"] for cap in manifest["capabilities"]]) + " |")
        for capability, result in capabilities.items():
            if result["status"] == "blocked":
                reasons.append(f"- {profile['label']} / {capability}: {result.get('reason', 'See evidence.')}")
    lines.extend([""] + reasons)
    lines.extend(["", "WSL2 requires a run inside an actual WSL2 distribution; Linux CI does not qualify it.",
                  "Intel macOS managed workflows remain blocked by missing OpenShell host assets.", ""])
    return "\n".join(lines), missing_or_failed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("matrix", help="Validate profiles and print the native GitHub Actions matrix")
    sub.add_parser("providers", help="Validate and print the live inference provider matrix")
    run = sub.add_parser("run", help="Run L0/L1 checks on the current native host")
    run.add_argument("--profile", required=True)
    run.add_argument("--output", type=Path, required=True, help="New directory; existing evidence is never overwritten")
    summary = sub.add_parser("summary", help="Report all five profiles, failing on missing/failed native CI evidence")
    summary.add_argument("--evidence", type=Path, required=True)
    args = parser.parse_args()
    manifest = load_manifest()
    if args.command == "matrix":
        print(json.dumps({"include": [{"profile": p["id"], "runner": p["runner"]} for p in manifest["profiles"] if p["runner"]]}))
        return 0
    if args.command == "providers":
        print(json.dumps({"include": [
            {
                "provider": p["id"], "type": p["type"], "wire_protocol": p["wire_protocol"],
                "credential_env": p["credential_env"], "requires_base_url": p["requires_base_url"],
            }
            for p in manifest["inference_providers"]
        ]}))
        return 0
    if args.command == "summary":
        report, failed = summarize(manifest, args.evidence)
        print(report)
        return int(failed)
    profile = next((profile for profile in manifest["profiles"] if profile["id"] == args.profile), None)
    if profile is None:
        parser.error("Unknown profile: " + args.profile)
    return run_native(manifest, profile, args.output.resolve())


if __name__ == "__main__":
    raise SystemExit(main())
