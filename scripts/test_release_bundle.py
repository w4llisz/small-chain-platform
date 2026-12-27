import io
import os
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import patch

from scripts.release_bundle import (
    BINARY_PACKAGES,
    BundleError,
    DOCUMENT_SOURCES,
    METADATA_PATH,
    canonical_json,
    expected_root,
    metadata,
    run,
    verify_bundle,
    write_deterministic_archive,
    write_manifest,
)


REPOSITORY = "w4llisz/small-chain-platform"
SHA = "a" * 40
VERSION = "v0.1.0"
ROOT = Path(__file__).resolve().parents[1]
TOOLCHAIN = "go" + (ROOT / ".go-version").read_text(encoding="utf-8").strip()


class ReleaseCommandTest(unittest.TestCase):
    @unittest.skipUnless(os.name == "posix", "POSIX signal delivery")
    def test_real_sigint_reaps_isolated_command(self):
        child_code = (
            "import os,signal,sys,time\nfrom pathlib import Path\n"
            "signal.signal(signal.SIGINT, signal.SIG_IGN)\n"
            "marker = Path(sys.argv[1]); ready = marker.with_suffix('.ready')\n"
            "ready.write_text(str(os.getpid())); ready.rename(marker)\n"
            "time.sleep(10)\n"
        )
        helper_code = (
            "import sys\nfrom scripts.release_bundle import run\n"
            "try:\n run([sys.executable, '-c', sys.argv[1], sys.argv[2]])\n"
            "except KeyboardInterrupt:\n print('interrupted')\n"
            "else:\n raise SystemExit('interruption was swallowed')\n"
        )
        with tempfile.TemporaryDirectory() as temporary:
            marker = Path(temporary) / "child.pid"
            helper = subprocess.Popen(
                [sys.executable, "-c", helper_code, child_code, str(marker)],
                cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                text=True, start_new_session=True,
            )
            try:
                deadline = time.monotonic() + 3
                while not marker.exists() and helper.poll() is None:
                    if time.monotonic() >= deadline:
                        self.fail("command did not become ready within three seconds")
                    time.sleep(0.01)
                self.assertTrue(marker.exists(), "helper exited before command readiness")
                child_pid = int(marker.read_text())
                self.assertEqual(os.getpgid(child_pid), child_pid)
                self.assertNotEqual(os.getpgid(child_pid), os.getpgid(helper.pid))
                # Target only the helper, after its isolated child has installed
                # SIG_IGN. Child termination must come from the helper's cleanup.
                helper.send_signal(signal.SIGINT)
                stdout, stderr = helper.communicate(timeout=3)
                self.assertEqual((helper.returncode, stdout.strip(), stderr),
                                 (0, "interrupted", ""))
                with self.assertRaises(ProcessLookupError):
                    os.kill(child_pid, 0)
            finally:
                # Also clean fixtures if an assertion fails or cleanup regresses.
                if marker.exists():
                    try:
                        os.killpg(int(marker.read_text()), signal.SIGKILL)
                    except ProcessLookupError:
                        pass
                if helper.poll() is None:
                    helper.kill()
                helper.communicate(timeout=2)

    @unittest.skipUnless(os.name == "posix", "POSIX process cleanup")
    def test_abnormal_communication_reaps_child_and_preserves_exception(self):
        # Inject the exception at the wait boundary, but use a real sleeping
        # child so missing cleanup cannot pass as a mocked kill/wait call.
        for error in (KeyboardInterrupt(), RuntimeError("reader failed"),
                      UnicodeDecodeError("utf-8", b"\xff", 0, 1, "invalid byte")):
            with self.subTest(error=type(error).__name__):
                child = subprocess.Popen(
                    [sys.executable, "-c", "import time; time.sleep(5)"],
                    stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                    text=True, start_new_session=True,
                )
                try:
                    with patch("scripts.release_bundle.subprocess.Popen", return_value=child), \
                         patch.object(child, "communicate", side_effect=error):
                        with self.assertRaises(type(error)) as caught:
                            run(["fixture-command"])
                    self.assertIs(caught.exception, error)
                    self.assertIsNotNone(child.poll(), "interrupted command is still running")
                    self.assertTrue(child.stdout.closed)
                    self.assertTrue(child.stderr.closed)
                finally:
                    if child.poll() is None:
                        child.kill()
                    child.wait(timeout=2)
                    child.stdout.close()
                    child.stderr.close()

    def test_success_preserves_working_directory_environment_and_output(self):
        environment = os.environ.copy()
        environment["RELEASE_TEST_VALUE"] = "candidate"
        output = run(
            [sys.executable, "-c", "import os; print(os.getcwd()); "
             "print(os.environ['RELEASE_TEST_VALUE'])"],
            env=environment,
        )
        self.assertEqual(output, f"{ROOT}\ncandidate")

    def test_failure_keeps_stderr_and_stdout_fallback(self):
        for stream in ("stdout", "stderr"):
            with self.subTest(stream=stream):
                with self.assertRaisesRegex(BundleError, "command failed") as caught:
                    run([sys.executable, "-c", "import sys; "
                         f"print('diagnostic', file=sys.{stream}); sys.exit(7)"])
                self.assertTrue(str(caught.exception).endswith("): diagnostic"))

    @unittest.skipUnless(os.name == "posix", "POSIX process cleanup")
    def test_timeout_reaps_direct_child_and_allows_next_command(self):
        with self.assertRaisesRegex(BundleError, "command timed out after 1s") as caught:
            run([sys.executable, "-c", "import os,time; "
                 "print(os.getpid(), flush=True); time.sleep(5)"], timeout_seconds=1)
        cause = caught.exception.__cause__
        self.assertIsInstance(cause, subprocess.TimeoutExpired)
        pid = int(cause.output.strip())
        with self.assertRaises(ProcessLookupError):
            os.kill(pid, 0)
        self.assertEqual(run([sys.executable, "-c", "print('recovered')"]), "recovered")

    @unittest.skipUnless(os.name == "posix", "POSIX process group cleanup")
    def test_timeout_closes_pipes_inherited_by_descendant(self):
        # The direct child exits successfully; only its descendant holds the
        # pipes open. Its finite sleep also bounds a broken implementation.
        command = [sys.executable, "-c", "import subprocess,sys; "
                   "subprocess.Popen([sys.executable, '-c', "
                   "'import time; print(\"descendant ready\", flush=True); time.sleep(5)'])"]
        started = time.monotonic()
        with self.assertRaisesRegex(BundleError, "command timed out after 1s") as caught:
            run(command, timeout_seconds=1)
        self.assertIn(b"descendant ready", caught.exception.__cause__.output)
        self.assertLess(time.monotonic() - started, 4,
                        "waited for the descendant instead of killing the process group")


def valid_inspector(path: Path) -> dict[str, object]:
    package = BINARY_PACKAGES[f"bin/{path.name}"]
    return {
        "build": {"CGO_ENABLED": "0", "GOARCH": "amd64", "GOOS": "linux"},
        "go_version": TOOLCHAIN,
        "module": "github.com/w4llisz/small-chain-platform",
        "package": package,
    }


class ReleaseBundleTest(unittest.TestCase):
    def make_fixture(self) -> tuple[tempfile.TemporaryDirectory, Path, Path]:
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name) / expected_root(VERSION)
        (root / "bin").mkdir(parents=True)
        for relative in BINARY_PACKAGES:
            path = root / relative
            path.write_bytes(f"fake:{relative}".encode())
            path.chmod(0o755)
        for relative in DOCUMENT_SOURCES:
            (root / relative).write_text(f"fixture {relative}\n", encoding="utf-8")
        (root / METADATA_PATH).write_bytes(
            canonical_json(metadata(REPOSITORY, SHA, VERSION, TOOLCHAIN))
        )
        write_manifest(root)
        archive = Path(temporary.name) / "release.tar.gz"
        write_deterministic_archive(root, archive)
        return temporary, root, archive

    def test_valid_bundle_passes(self):
        _temporary, _root, archive = self.make_fixture()
        digest = verify_bundle(
            archive,
            REPOSITORY,
            SHA,
            VERSION,
            inspector=valid_inspector,
        )
        self.assertEqual(64, len(digest))

    def test_archive_is_deterministic(self):
        temporary, root, first = self.make_fixture()
        second = Path(temporary.name) / "second.tar.gz"
        write_deterministic_archive(root, second)
        self.assertEqual(first.read_bytes(), second.read_bytes())

    def test_wrong_commit_binding_is_rejected(self):
        _temporary, _root, archive = self.make_fixture()
        with self.assertRaisesRegex(BundleError, "expected candidate"):
            verify_bundle(
                archive,
                REPOSITORY,
                "b" * 40,
                VERSION,
                inspector=valid_inspector,
            )

    def test_manifest_detects_file_corruption(self):
        _temporary, root, archive = self.make_fixture()
        (root / "bin" / "small-chain").write_bytes(b"changed after manifest")
        write_deterministic_archive(root, archive)
        with self.assertRaisesRegex(BundleError, "SHA-256 mismatch"):
            verify_bundle(
                archive,
                REPOSITORY,
                SHA,
                VERSION,
                inspector=valid_inspector,
            )

    def test_extra_entry_is_rejected(self):
        _temporary, root, archive = self.make_fixture()
        (root / "unexpected.txt").write_text("unexpected", encoding="utf-8")
        write_deterministic_archive(root, archive)
        with self.assertRaisesRegex(BundleError, "fixed release layout"):
            verify_bundle(
                archive,
                REPOSITORY,
                SHA,
                VERSION,
                inspector=valid_inspector,
            )

    def test_nondeterministic_gzip_timestamp_is_rejected(self):
        _temporary, _root, archive = self.make_fixture()
        raw = bytearray(archive.read_bytes())
        raw[4:8] = (1).to_bytes(4, "little")
        archive.write_bytes(raw)
        with self.assertRaisesRegex(BundleError, "zero timestamp"):
            verify_bundle(
                archive,
                REPOSITORY,
                SHA,
                VERSION,
                inspector=valid_inspector,
            )

    def test_symbolic_link_entry_is_rejected(self):
        temporary, bundle_root, archive = self.make_fixture()
        root = bundle_root.name
        replacement = Path(temporary.name) / "symlink.tar.gz"
        with tarfile.open(replacement, "w:gz") as bundle:
            for path in sorted(item for item in bundle_root.rglob("*") if item.is_file()):
                relative = path.relative_to(bundle_root).as_posix()
                entry = tarfile.TarInfo(f"{root}/{relative}")
                if relative == "LICENSE":
                    entry.type = tarfile.SYMTYPE
                    entry.linkname = "target"
                    bundle.addfile(entry)
                else:
                    data = path.read_bytes()
                    entry.size = len(data)
                    entry.mode = 0o755 if relative in BINARY_PACKAGES else 0o644
                    bundle.addfile(entry, io.BytesIO(data))
        raw = bytearray(replacement.read_bytes())
        raw[4:8] = (0).to_bytes(4, "little")
        replacement.write_bytes(raw)
        with self.assertRaisesRegex(BundleError, "regular files"):
            verify_bundle(
                replacement,
                REPOSITORY,
                SHA,
                VERSION,
                inspector=valid_inspector,
            )

    def test_embedded_module_metadata_is_required(self):
        _temporary, _root, archive = self.make_fixture()

        def wrong_module(path: Path) -> dict[str, object]:
            details = valid_inspector(path)
            details["module"] = "example.invalid/substitution"
            return details

        with self.assertRaisesRegex(BundleError, "embedded Go metadata"):
            verify_bundle(
                archive,
                REPOSITORY,
                SHA,
                VERSION,
                inspector=wrong_module,
            )

    def test_embedded_toolchain_must_match_selected_version(self):
        _temporary, _root, archive = self.make_fixture()

        def wrong_toolchain(path: Path) -> dict[str, object]:
            details = valid_inspector(path)
            details["go_version"] = "go0.0.0"
            return details

        with self.assertRaisesRegex(BundleError, "embedded Go metadata"):
            verify_bundle(
                archive, REPOSITORY, SHA, VERSION, inspector=wrong_toolchain
            )

    def test_workflow_builds_only_after_candidate_attestation(self):
        workflow = (ROOT / ".github" / "workflows" / "ci.yml").read_text(
            encoding="utf-8"
        )
        self.assertIn("  release-bundle:\n", workflow)
        self.assertIn("    needs: [candidate-attestation]\n", workflow)
        self.assertIn('make release-bundle RELEASE_SHA="$GITHUB_SHA"', workflow)
        self.assertIn("name: release-bundle-${{ github.sha }}", workflow)
        self.assertIn("compression-level: 0", workflow)


if __name__ == "__main__":
    unittest.main()
