#!/bin/sh
# Run before tests/builds. An optional executable matches Make's GO override.
set -eu
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
expected="go$(cat "$repo_root/.go-version")"
actual=$("${1:-go}" env GOVERSION)
if [ "$actual" != "$expected" ]; then
    printf 'Go toolchain mismatch: expected %s, got %s\n' "$expected" "$actual" >&2
    exit 1
fi
printf 'Go toolchain verified: %s\n' "$actual"
