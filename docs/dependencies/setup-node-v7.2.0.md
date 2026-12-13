# setup-node v7.2.0 review

Reviewed 2026-12-13 for [PR #9](https://github.com/w4llisz/small-chain-platform/pull/9).

## Scope and provenance

- Original PR commit: a269f6756200b913db0bf6b79bfe4c3d5282162b, retained as a merge parent.
- Previous action pin: 949feb2413d6458794dcd2491c4babbbce0c15c1.
- New pin: 8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce.
- [Upstream tag](https://api.github.com/repos/actions/setup-node/git/ref/tags/v7.2.0)
  resolves directly to the new commit.
- Reviewed [release notes](https://github.com/actions/setup-node/releases/tag/v7.2.0),
  [source diff](https://github.com/actions/setup-node/compare/949feb2413d6458794dcd2491c4babbbce0c15c1...8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce),
  and [action metadata](https://github.com/actions/setup-node/blob/8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce/action.yml).

Only the web and e2e setup-node pins change. Node 24.19.0,
package-manager-cache: false, job permissions and timeouts are preserved.
No application dependency, lockfile or Go module changes.

## Behavior relevant to this repository

The installer adds a raw-manifest fallback after GitHub API failures, filters
prereleases from latest/current/node aliases, and adds allow-alpha with a false
default. It uses the GitHub token for GitHub manifest/download endpoints rather
than a mirror token. The release also updates internal handlebars and undici
dependencies. These are upstream changes, not claims of measured improvements
in this repository.

Our exact stable Node pin uses neither version aliases nor alpha opt-in.
No custom mirror or mirror token is configured. The action metadata continues
to support the existing version/cache inputs. Pinning the action commit fixes
installer code; the separate node-version input selects the application
toolchain. This review is not an exhaustive audit of bundled JavaScript.

## Evidence and limits

Before integration, PR run [48304589925](https://github.com/w4llisz/small-chain-platform/actions/runs/48304589925)
passed web, e2e, postgres and verify. Main-only jobs were skipped there.
Fresh main [28d4636](https://github.com/w4llisz/small-chain-platform/commit/28d4636d894aa498af09e25e97e2772a9139f669)
passed all eleven jobs in [48964139572](https://github.com/w4llisz/small-chain-platform/actions/runs/48964139572),
closing the prior artifact-download failure.

Local checks and their actual runtime versions are recorded in
[verification](../verification.md). The merged commit still needs its own
GitHub Actions results: local tests do not execute the setup-node action.
