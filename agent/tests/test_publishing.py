# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Checks for the publishing evidence validator; no registry or model required."""

import importlib.util
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import MagicMock, patch


SCRIPT = Path(__file__).resolve().parents[1] / "scripts/check-publishing.py"


@unittest.skipUnless(SCRIPT.is_file(), "source-checkout publishing tool tests")
class PublishingChecks(unittest.TestCase):
    def test_source_collection_reports_all_uncovered_packages_before_downloading(self):
        """Keep source coverage fail-closed while reporting the complete inventory drift."""
        spec = importlib.util.spec_from_file_location("publishing_prepare", SCRIPT.with_name("prepare-publishing.py"))
        prepare = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(prepare)
        manifest = b"ii apt 1\nii other 1\n"
        response = MagicMock(status=206)
        response.__enter__.return_value = response
        response.read.return_value = manifest
        plan = {"base_manifest_range": [0, len(manifest) - 1],
                "base_source_archive": "https://example.invalid/base.tar",
                "base_source_manifest_sha256": hashlib.sha256(manifest).hexdigest(),
                "base_source_supplements": []}
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            (output / "inventory.json").write_text(json.dumps({"base_packages": {
                name: {"version": "2", "source_package": name, "source_version": "2"}
                for name in ("apt", "other")}}))
            with patch.object(prepare.urllib.request, "urlopen", return_value=response), \
                    patch.object(prepare, "download") as download:
                with self.assertRaises(RuntimeError) as caught:
                    prepare.collect(output, plan, {})
                self.assertIn("apt 2 (source apt 2)", str(caught.exception))
                self.assertIn("other 2 (source other 2)", str(caught.exception))
                download.assert_not_called()

    @classmethod
    def setUpClass(cls):
        spec = importlib.util.spec_from_file_location("publishing_checks", SCRIPT)
        cls.checks = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.checks)

    def test_undefined_and_indeterminate_licenses_are_rejected(self):
        for expression in ("", "Unknown", "NOASSERTION", "Other", "LicenseRef-Unspecified", "MIT OR"):
            with self.subTest(expression=expression), self.assertRaises(ValueError):
                self.checks.check_expression(expression, {"MIT"}, set())

    def test_defined_license_alternatives_and_references_are_accepted(self):
        self.checks.check_expression("(MIT OR Apache-2.0) AND LicenseRef-Defined",
                                     {"MIT", "Apache-2.0"}, {"LicenseRef-Defined"})

    def test_source_paths_cannot_escape_the_delivered_bundle(self):
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaises(ValueError):
                self.checks.contained(Path(directory), "../undelivered-source.tar.gz")

    def test_with_requires_a_defined_exception(self):
        self.checks.check_expression("Apache-2.0 WITH LLVM-exception", {"Apache-2.0"}, set(), {"LLVM-exception"})
        with self.assertRaises(ValueError):
            self.checks.check_expression("MIT WITH Apache-2.0", {"MIT", "Apache-2.0"}, set())

    def test_missing_or_changed_source_cannot_pass(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            record = {"component": "example-1.0", "path": "source.tar",
                      "sha256": hashlib.sha256(b"original source").hexdigest()}
            with self.assertRaisesRegex(ValueError, "Missing delivered source"):
                self.checks.check_archive(root, record)
            (root / "source.tar").write_bytes(b"original source")
            self.checks.check_archive(root, record)
            (root / "source.tar").write_bytes(b"changed source")
            with self.assertRaisesRegex(ValueError, "hash mismatch"):
                self.checks.check_archive(root, record)
