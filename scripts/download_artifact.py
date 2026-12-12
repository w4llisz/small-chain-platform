"""Download one exact CI artifact with bounded, isolated retry attempts."""

import argparse
from pathlib import Path
import subprocess
import tempfile


def download(run_id: str, repository: str, name: str, destination: Path) -> None:
    if destination.exists():
        raise ValueError("artifact destination must not already exist")
    destination.parent.mkdir(parents=True, exist_ok=True)
    for attempt in range(2):
        # A failed extraction must never contaminate the next attempt.
        with tempfile.TemporaryDirectory(
            prefix=".artifact-", dir=destination.parent
        ) as temporary:
            staging = Path(temporary) / "download"
            command = [
                "gh", "run", "download", run_id, "--repo", repository,
                "--name", name, "--dir", str(staging),
            ]
            try:
                subprocess.run(command, check=True, timeout=25)
            except (subprocess.CalledProcessError, subprocess.TimeoutExpired) as error:
                print(f"artifact download attempt {attempt + 1}/2 failed", flush=True)
                if attempt == 1:
                    raise RuntimeError("artifact download failed after two attempts") from error
                continue
            staging.rename(destination)
            return


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run_id")
    parser.add_argument("--repo", required=True)
    parser.add_argument("--name", required=True)
    parser.add_argument("--dir", type=Path, required=True)
    args = parser.parse_args()
    download(args.run_id, args.repo, args.name, args.dir)


if __name__ == "__main__":
    main()
