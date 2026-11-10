# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Checks for the publishing evidence validator; no registry or model required."""

import importlib.util
import hashlib
import json
from pathlib import Path
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / "scripts/check-publishing.py"


@unittest.skipUnless(SCRIPT.is_file(), "source-checkout publishing tool tests")
class PublishingChecks(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        spec = importlib.util.spec_from_file_location("publishing_checks", SCRIPT)
        cls.checks = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.checks)

    def test_reviewed_base_is_pinned_and_matches_the_dockerfile(self):
        """Reject a build base that differs from the reviewed source plan."""
        root = SCRIPT.parents[1]
        plan, *_ = self.checks.check_config(root)
        self.assertIn(f"FROM {plan['base_image']} AS base", (root / "Dockerfile").read_text().splitlines())

    def test_unpinned_or_unapproved_base_images_are_rejected(self):
        """Reject mutable tags, other base images, and malformed digests."""
        for base in (
            "nvcr.io/nvidia/base/ubuntu:24.04",
            "ubuntu:24.04@sha256:" + "0" * 64,
            "nvcr.io/nvidia/base/ubuntu:22.04@sha256:" + "0" * 64,
            "nvcr.io/nvidia/base/ubuntu:24.04@sha256:invalid",
        ):
            with self.subTest(base=base), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                (root / "compliance").mkdir()
                (root / "compliance/licenses.json").write_text("{}")
                (root / "compliance/source-plan.json").write_text(json.dumps({"base_image": base}))
                with self.assertRaisesRegex(ValueError, "pinned by SHA-256 digest"):
                    self.checks.check_config(root)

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
