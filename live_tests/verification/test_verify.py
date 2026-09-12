# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

import copy
import io
import json
import os
from pathlib import Path
import sys
import tarfile
import tempfile
import unittest
import xml.etree.ElementTree as ET

import verify


class VerificationTests(unittest.TestCase):
    def setUp(self):
        self.manifest = verify.load_manifest()
        self.profile = self.manifest["profiles"][0]

    def test_regular_linux_cannot_qualify_wsl2(self):
        wsl = next(p for p in self.manifest["profiles"] if p["environment"] == "wsl2")
        for environment in ("native", "wsl1"):
            with self.subTest(environment=environment), self.assertRaisesRegex(ValueError, "environment"):
                verify.check_host(wsl, {"goos": "linux", "goarch": "amd64", "environment": environment, "rosetta": False})
        verify.check_host(wsl, {"goos": "linux", "goarch": "amd64", "environment": "wsl2", "rosetta": False})

    def test_emulated_or_wrong_architecture_cannot_qualify_native_host(self):
        observed = {"goos": "linux", "goarch": "arm64", "environment": "native", "rosetta": False}
        with self.assertRaisesRegex(ValueError, "goarch"):
            verify.check_host(self.profile, observed)
        observed.update(goarch="amd64", runner_arch="ARM64")
        with self.assertRaisesRegex(ValueError, "Runner architecture"):
            verify.check_host(self.profile, observed)
        intel = next(p for p in self.manifest["profiles"] if p["id"] == "macos-amd64")
        with self.assertRaisesRegex(ValueError, "Rosetta"):
            verify.check_host(intel, {"goos": "darwin", "goarch": "amd64", "environment": "native", "rosetta": True})

    def test_passed_native_checks_do_not_pass_live_capabilities(self):
        intel = next(p for p in self.manifest["profiles"] if p["id"] == "macos-amd64")
        cases = [{"id": name, "capability": cap, "status": "passed"} for name, cap in verify.TESTS.items()]
        capabilities = verify.capability_results(self.manifest, intel, cases)
        self.assertEqual(capabilities["native_cli"]["status"], "passed")
        self.assertEqual(capabilities["gateway"]["status"], "blocked")
        self.assertEqual(capabilities["live_inference"]["status"], "blocked")
        capabilities = verify.capability_results(self.manifest, self.profile, cases)
        self.assertEqual(capabilities["agent_task"]["status"], "not_run")

    def test_inference_provider_manifest_requires_openai_anthropic_and_local(self):
        self.assertEqual(
            {provider["id"] for provider in self.manifest["inference_providers"]},
            {"openai", "anthropic", "local"},
        )
        cases = [{"id": name, "capability": cap, "status": "passed"} for name, cap in verify.TESTS.items()]
        capabilities = verify.capability_results(self.manifest, self.profile, cases)
        self.assertEqual(capabilities["provider_contracts"]["status"], "passed")
        self.assertEqual(capabilities["live_inference"]["status"], "not_run")

        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "profiles.json"
            data = copy.deepcopy(self.manifest)
            data["inference_providers"] = [
                provider for provider in data["inference_providers"] if provider["id"] != "anthropic"
            ]
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "Missing required inference providers"):
                verify.load_manifest(path)
            data = copy.deepcopy(self.manifest)
            next(provider for provider in data["inference_providers"] if provider["id"] == "local")["credential_env"] = "LOCAL_KEY"
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "Local inference"):
                verify.load_manifest(path)

    def test_unexecuted_smoke_test_prevents_native_pass(self):
        cases = [{"id": "unit-tests", "capability": "native_cli", "status": "passed"},
                 {"id": "cli-smoke", "capability": "native_cli", "status": "not_run"}]
        result = verify.capability_results(self.manifest, self.profile, cases)
        self.assertEqual(result["native_cli"]["status"], "not_run")

    def test_duplicate_profile_and_unknown_blocker_fail_validation(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "profiles.json"
            data = copy.deepcopy(self.manifest)
            data["profiles"].append(data["profiles"][0])
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "duplicate"):
                verify.load_manifest(path)
            data = copy.deepcopy(self.manifest)
            data["profiles"][0]["blockers"]["typo"] = "bad capability"
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "Unknown blocked"):
                verify.load_manifest(path)

    def make_archive(self, path, extra=None, executable=True):
        with tarfile.open(path, "w:gz") as archive:
            for name in verify.REQUIRED_FILES:
                member = tarfile.TarInfo(name)
                member.mode = 0o755 if name == "nemocua" and executable else 0o644
                member.size = 7
                archive.addfile(member, io.BytesIO(b"fixture"))
            if extra:
                archive.addfile(extra)

    def test_archive_requires_legal_files_executable_and_safe_members(self):
        with tempfile.TemporaryDirectory() as temporary:
            archive = Path(temporary) / "cli.tar.gz"
            binary = Path(temporary) / "nemocua"
            self.make_archive(archive)
            verify.inspect_archive(archive, binary)
            self.assertEqual(binary.read_bytes(), b"fixture")
            for name in ("../escape", "/absolute", "nemocua"):
                self.make_archive(archive, tarfile.TarInfo(name))
                with self.subTest(name=name), self.assertRaisesRegex(ValueError, "Unsafe or duplicate"):
                    verify.inspect_archive(archive, binary)
            link = tarfile.TarInfo("link")
            link.type = tarfile.SYMTYPE
            link.linkname = "/outside"
            self.make_archive(archive, link)
            with self.assertRaisesRegex(ValueError, "links"):
                verify.inspect_archive(archive, binary)
            self.make_archive(archive, executable=False)
            with self.assertRaisesRegex(ValueError, "not executable"):
                verify.inspect_archive(archive, binary)
            with tarfile.open(archive, "w:gz"):
                pass
            with self.assertRaisesRegex(ValueError, "Missing archive files"):
                verify.inspect_archive(archive, binary)

    def test_timeout_retains_failure_and_junit_evidence(self):
        with tempfile.TemporaryDirectory() as temporary:
            output = Path(temporary)
            run = verify.Verification(self.manifest, self.profile, output)
            result = run.step("unit-tests", lambda: run.checked(
                [sys.executable, "-c", "import time; time.sleep(10)"], os.environ.copy(), timeout=0.05))
            self.assertFalse(result)
            evidence = json.loads((output / "results.json").read_text())
            self.assertEqual(evidence["status"], "failed")
            self.assertEqual(evidence["capabilities"]["native_cli"]["status"], "failed")
            self.assertEqual(ET.parse(output / "junit.xml").getroot().attrib["failures"], "1")
            self.assertIn("exit=", (output / "commands.log").read_text())

    def test_summary_keeps_all_profiles_and_fails_for_missing_native_evidence(self):
        with tempfile.TemporaryDirectory() as temporary:
            evidence = Path(temporary)
            report, failed = verify.summarize(self.manifest, evidence)
            self.assertTrue(failed)
            for profile in self.manifest["profiles"]:
                self.assertIn(profile["label"], report)
            for profile in self.manifest["profiles"]:
                if not profile["runner"]:
                    continue
                output = evidence / profile["id"]
                output.mkdir()
                run = verify.Verification(self.manifest, profile, output)
                for case in run.cases:
                    case.update(status="passed", reason="")
                run.save()
            report, failed = verify.summarize(self.manifest, evidence)
            self.assertFalse(failed)
            self.assertIn("| Windows WSL2 amd64 | blocked | blocked |", report)
            self.assertIn("| macOS Intel | passed | passed | passed | blocked | blocked |", report)
            path = evidence / self.profile["id"] / "results.json"
            data = json.loads(path.read_text())
            data["capabilities"]["agent_task"]["status"] = "passed"
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "disagrees"):
                verify.summarize(self.manifest, evidence)
            data["profile_id"] = "different-profile"
            path.write_text(json.dumps(data))
            with self.assertRaisesRegex(ValueError, "Mismatched evidence"):
                verify.summarize(self.manifest, evidence)

    def test_existing_output_is_never_overwritten(self):
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaises(FileExistsError):
                verify.run_native(self.manifest, self.profile, Path(temporary))


if __name__ == "__main__":
    unittest.main()
