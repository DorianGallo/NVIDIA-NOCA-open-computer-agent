# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Check monorepo source setup paths and delivered attribution."""

from email.message import Message
from pathlib import Path
import shutil
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import linux_ssh_setup
import windows_ssh_setup
from scripts import stage_package

ROOT = Path(__file__).resolve().parents[1]


class RepositoryLayoutTests(unittest.TestCase):
    def setup_instance(self, module, name, config):
        cls = getattr(module, name)
        with patch.object(module, "load_env_config", return_value=(config, "test-config")), \
                patch.object(cls, "_setup_logging"):
            return cls("example.invalid", "test-user", "test-password")

    def test_monorepo_setup_runs_in_controllers_but_clones_the_repository_root(self):
        for module, name, checkout, service_dir in (
            (linux_ssh_setup, "LinuxSSHSetup", "/opt/NemoCUA", "/opt/NemoCUA/controllers"),
            (windows_ssh_setup, "WindowsSSHSetup", "C:\\NemoCUA", "C:\\NemoCUA\\controllers"),
        ):
            with self.subTest(platform=name):
                instance = self.setup_instance(module, name, {"TARGET_DIR": checkout})
                self.assertEqual(instance.checkout_dir, checkout)
                self.assertEqual(instance.target_dir, service_dir)
                self.assertEqual(instance.repo_url, "github.com/NVIDIA/NemoCUA.git")

    def test_standalone_layout_remains_available(self):
        instance = self.setup_instance(linux_ssh_setup, "LinuxSSHSetup",
                                       {"TARGET_DIR": "/opt/services", "REPO_SUBDIR": ""})
        self.assertEqual(instance.checkout_dir, instance.target_dir)

    def test_setup_subdirectory_cannot_escape_the_checkout(self):
        for module, name in ((linux_ssh_setup, "LinuxSSHSetup"), (windows_ssh_setup, "WindowsSSHSetup")):
            with self.subTest(platform=name), self.assertRaises(ValueError):
                self.setup_instance(module, name, {"REPO_SUBDIR": "../other"})


class PackageNoticeTests(unittest.TestCase):
    def test_staging_preserves_the_upstream_notice_and_records_its_location(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "dist").mkdir()
            for name in stage_package.BINARIES:
                (root / "dist" / name).write_bytes(b"synthetic binary for staging only")
            for name in (*stage_package.HELPERS["linux"], "LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"):
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("fixture\n")
            shutil.copyfile(ROOT / "service-transport.json", root / "service-transport.json")
            (root / "scripts").mkdir()
            shutil.copyfile(ROOT / "scripts/verify_service_artifacts.py", root / "scripts/verify_service_artifacts.py")
            relative = Path("example.dist-info/licenses/LICENSE")
            notice = root / relative
            notice.parent.mkdir(parents=True)
            notice.write_text("Copyright Example Author\nMIT license fixture\n")
            metadata = Message()
            metadata["Name"] = "example"
            metadata["License-Expression"] = "MIT"
            distribution = SimpleNamespace(metadata=metadata, version="1.0", files=[relative],
                                            locate_file=lambda item: root / item)
            output = root / "artifacts-linux"
            with patch.object(stage_package, "ROOT", root), \
                    patch.object(stage_package.importlib.metadata, "distributions", return_value=[distribution]):
                stage_package.stage("linux", output)
            delivered = output / "third_party/licenses/example@1.0" / relative
            self.assertEqual(delivered.read_bytes(), notice.read_bytes())
            self.assertIn("Copyright Example Author", (output / "THIRD-PARTY.txt").read_text())
            summary = (output / "third_party/SUMMARY.csv").read_text()
            self.assertIn("example,1.0,MIT", summary)
            self.assertIn(str(delivered.relative_to(output)), summary)
            self.assertTrue((output / "LICENSE").is_file())


if __name__ == "__main__":
    unittest.main()
