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
