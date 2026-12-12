import subprocess
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from scripts.download_artifact import download


class DownloadArtifactTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.destination = self.root / "artifact"

    def run_download(self):
        download("123", "w4llisz/small-chain-platform", "bundle-abc", self.destination)

    def succeed(self, command, **kwargs):
        self.assertEqual(command[:9], [
            "gh", "run", "download", "123", "--repo",
            "w4llisz/small-chain-platform", "--name", "bundle-abc", "--dir",
        ])
        self.assertEqual(kwargs, {"check": True, "timeout": 25})
        staging = Path(command[-1])
        self.assertFalse(staging.exists())
        staging.mkdir()
        (staging / "complete").write_text("verified later")

    @patch("scripts.download_artifact.subprocess.run")
    def test_success_publishes_only_completed_download(self, run):
        run.side_effect = self.succeed
        self.run_download()
        self.assertEqual(run.call_count, 1)
        self.assertEqual(list(self.root.iterdir()), [self.destination])

    @patch("scripts.download_artifact.subprocess.run")
    def test_partial_failure_and_timeout_retry_in_clean_directory(self, run):
        for error in (subprocess.CalledProcessError(1, "gh"),
                      subprocess.TimeoutExpired("gh", 25)):
            with self.subTest(error=type(error).__name__):
                failed = []
                def fail(command, **kwargs):
                    staging = Path(command[-1])
                    staging.mkdir()
                    (staging / "partial").write_text("incomplete")
                    failed.append(staging)
                    raise error
                def retry(command, **kwargs):
                    self.assertFalse(failed[0].exists())
                    self.succeed(command, **kwargs)
                run.reset_mock()
                run.side_effect = lambda *a, **k: (fail if run.call_count == 1 else retry)(*a, **k)
                self.run_download()
                self.assertEqual(run.call_count, 2)
                self.assertFalse((self.destination / "partial").exists())
                (self.destination / "complete").unlink()
                self.destination.rmdir()

    @patch("scripts.download_artifact.subprocess.run")
    def test_exhausted_attempts_leave_no_destination(self, run):
        run.side_effect = subprocess.TimeoutExpired("gh", 25)
        with self.assertRaisesRegex(RuntimeError, "two attempts"):
            self.run_download()
        self.assertEqual(run.call_count, 2)
        self.assertEqual(list(self.root.iterdir()), [])

    @patch("scripts.download_artifact.subprocess.run")
    def test_existing_destination_is_preserved(self, run):
        self.destination.mkdir()
        (self.destination / "existing").write_text("keep")
        with self.assertRaises(ValueError):
            self.run_download()
        run.assert_not_called()
        self.assertEqual((self.destination / "existing").read_text(), "keep")

    def test_real_child_process_retry_discards_partial_extraction(self):
        executable = self.root / "gh"
        marker = self.root / "attempted"
        executable.write_text(
            "#!/usr/bin/env python3\n"
            "import os, sys\nfrom pathlib import Path\n"
            "target = Path(sys.argv[-1]); target.mkdir()\n"
            "marker = Path(os.environ['ATTEMPT_MARKER'])\n"
            "if not marker.exists():\n"
            " marker.touch(); (target / 'partial').touch(); sys.exit(1)\n"
            "(target / 'complete').write_text('downloaded')\n"
        )
        executable.chmod(0o755)
        with patch.dict(os.environ, {
            "PATH": str(self.root) + os.pathsep + os.environ["PATH"],
            "ATTEMPT_MARKER": str(marker),
        }):
            self.run_download()
        self.assertEqual(
            [item.name for item in self.destination.iterdir()], ["complete"]
        )

    def test_all_workflow_downloads_have_outer_deadline(self):
        workflow = (Path(__file__).resolve().parents[1] / ".github/workflows/ci.yml").read_text()
        self.assertNotIn("gh run download", workflow)
        self.assertEqual(workflow.count("timeout 60s python3 scripts/download_artifact.py"), 6)


if __name__ == "__main__":
    unittest.main()
