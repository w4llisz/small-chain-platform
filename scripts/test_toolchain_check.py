import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class ToolchainCheckTest(unittest.TestCase):
    def invoke(self, version, status=0):
        with tempfile.TemporaryDirectory() as directory:
            go = Path(directory) / "go"
            go.write_text('#!/bin/sh\n[ "$*" = "env GOVERSION" ] || exit 99\nprintf "%s\\n" "$FAKE_GO_VERSION"\nexit "$FAKE_GO_STATUS"\n')
            go.chmod(0o755)
            return subprocess.run(
                [str(ROOT / "scripts/check-toolchain.sh")],
                cwd=directory, capture_output=True, text=True, timeout=3,
                env=dict(os.environ, PATH=directory + ":" + os.environ["PATH"],
                         FAKE_GO_VERSION=version, FAKE_GO_STATUS=str(status)),
            )

    def test_exact_toolchain_passes_outside_repository_cwd(self):
        expected = "go" + (ROOT / ".go-version").read_text().strip()
        result = self.invoke(expected)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(expected, result.stdout)

    def test_wrong_toolchain_fails(self):
        result = self.invoke("go0.0.0")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Go toolchain mismatch", result.stderr)
        self.assertNotIn("verified", result.stdout)

    def test_go_failure_is_not_success(self):
        result = self.invoke("", 17)
        self.assertEqual(result.returncode, 17)
        self.assertNotIn("verified", result.stdout)

    def test_make_verify_rejects_wrong_selected_go_before_other_checks(self):
        with tempfile.TemporaryDirectory() as directory:
            selected = Path(directory) / "selected-go"
            selected.write_text('#!/bin/sh\n[ "$*" = "env GOVERSION" ] || exit 99\necho go0.0.0\n')
            selected.chmod(0o755)
            marker = Path(directory) / "formatter-ran"
            formatter = Path(directory) / "gofmt"
            formatter.write_text(f'#!/bin/sh\ntouch "{marker}"\necho unexpected-formatting\n')
            formatter.chmod(0o755)
            # Avoid recursively invoking this test if the gate regresses.
            result = subprocess.run(
                ["make", "-j4", "-o", "test-scripts", "verify", f"GO={selected}", f"GOFMT={formatter}"],
                cwd=ROOT, capture_output=True, text=True, timeout=5,
                env=dict(os.environ, MAKEFLAGS="", MFLAGS=""),
            )
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("Go toolchain mismatch", result.stderr)
            self.assertFalse(marker.exists(), "formatting ran before version rejection")

    def test_make_toolchain_uses_explicit_go_override(self):
        with tempfile.TemporaryDirectory() as directory:
            selected = Path(directory) / "selected-go"
            version = "go" + (ROOT / ".go-version").read_text().strip()
            selected.write_text(f'#!/bin/sh\n[ "$*" = "env GOVERSION" ] || exit 99\necho {version}\n')
            selected.chmod(0o755)
            result = subprocess.run(
                ["make", "check-toolchain", f"GO={selected}"], cwd=ROOT,
                capture_output=True, text=True, timeout=5,
                env=dict(os.environ, MAKEFLAGS="", MFLAGS=""),
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn(f"Go toolchain verified: {version}", result.stdout)
