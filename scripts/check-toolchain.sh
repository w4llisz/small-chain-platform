#!/bin/sh
# Run after setup-go, before tests/builds. Compare the toolchain Go actually uses.
set -eu
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
expected="go$(cat "$repo_root/.go-version")"
actual=$(go env GOVERSION)
if [ "$actual" != "$expected" ]; then
    printf 'Go toolchain mismatch: expected %s, got %s\n' "$expected" "$actual" >&2
    exit 1
fi
printf 'Go toolchain verified: %s\n' "$actual"
