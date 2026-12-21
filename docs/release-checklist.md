# v0.1.0 release-candidate checklist

This checklist turns the current portfolio scope into a reviewable release
decision. It does not declare v0.1.0 released: every unchecked gate must be
completed against the exact commit that will be tagged.

## Preparation gates

- [x] The pgx v5.13.0 security-floor decision and compatibility review are recorded below.
- [x] [`docs/evidence.md`](evidence.md) and [`docs/verification.md`](verification.md) identify the strongest evidence and its limits.
- [x] [Candidate release notes](releases/v0.1.0.md) describe memory and PostgreSQL modes, compatibility, local-only credentials and the unauthenticated demo boundary.

## Frozen scope

The candidate contains the bounded memory engine, PostgreSQL scheduling and
recovery, the React operations console, optional observability, and the
reviewed measurement and worker-crash evidence listed in the [portfolio
evidence index](evidence.md). Release work may correct verified defects,
dependencies, documentation, or reproducibility. It must not add another
scheduler, service, cloud resource, blockchain feature, or production claim.

The release does not claim authenticated multi-tenancy, TLS termination,
exactly-once external effects, multi-region failover, production availability,
an SLO, or performance outside the retained synthetic experiments.

## Reviewed dependency floor

The release candidate requires pgx v5.13.0 or later. The [v5.13.0 applicability review](dependencies/pgx-v5.13.0.md) covers malformed-row handling, ambiguous retries and client-certificate reload behavior. Version 5.12.0 fixes the
upstream [simple-protocol batch injection advisory](https://github.com/jackc/pgx/security/advisories/GHSA-j38q-h3ph-jjpq)
and [authentication/channel-binding advisory](https://github.com/jackc/pgx/security/advisories/GHSA-95fj-3fxw-g62g).
Small Chain does not call `SendBatch`, select simple-protocol batches, implement
`BatchResults`, or configure `require_auth`/required channel binding. The floor
still prevents a later release edit from silently restoring a dependency with
known high-impact defects. Future pgx upgrades must repeat the PostgreSQL,
process-recovery and main-branch CI gates rather than relying on this review.

## Fresh-clone candidate check

Run from a new directory so ignored build output and cached repository state
cannot satisfy a gate accidentally:

```sh
git clone https://github.com/w4llisz/small-chain-platform.git
cd small-chain-platform
test "$(cat .go-version)" = "1.27.5"
make verify
go mod verify
go test -tags=integration -run '^$' ./internal/postgres ./internal/dbworker ./internal/httpapi
go vet -tags=integration ./internal/postgres ./internal/dbworker ./internal/httpapi
git status --short
```

`make verify` first compares the actual `GO` executable's `env GOVERSION`
with `.go-version`, including when invoked with `-j`. A mismatch stops before
formatting, tests or builds start. `GO=/path/to/go` selects an executable for
both this gate and the Go commands. The remaining checks cover formatting, vet,
race-enabled unit tests, repository
contract tests, six static binaries, and a real API process smoke test. The
tagged integration command compiles database-only test paths without claiming
to execute PostgreSQL. A clean final status proves the checks did not edit the
candidate.

On a `main` push, `candidate-attestation` runs only after `verify`, `postgres`,
`web`, `e2e`, `measurement`, and `incident` succeed. It checks the exact
`GITHUB_SHA`, a clean checkout, and tracked-path deny rules before uploading
`candidate-<sha>` with the commit and workflow run URLs. These path rules catch
the repository's generated output plus common private-key and credential-file
names; they are not a general secret scanner.

Before selecting a tag, independently download the unextracted
`candidate-<sha>` ZIP and run `scripts/verify_release_attestation.py` with the
digest GitHub records for that artifact, the intended SHA and its workflow run
ID. The verifier requires one canonical `attestation.json`, rejects archive
substitution, extra entries and symlinks, and checks the exact commit/run
binding. The first reviewed example is preserved under
[`docs/releases/a401fe1/`](releases/a401fe1/).

After `candidate-attestation` succeeds, the dependent `release-bundle` job
builds `small-chain-platform-v0.1.0-linux-amd64.tar.gz` from the same clean
checkout. The archive has a fixed root and contains only the API, worker,
migration and healthcheck binaries, `LICENSE`, candidate release notes,
canonical build metadata and `SHA256SUMS`. Its verifier rejects unexpected
entries, links, unsafe paths, wrong modes, incomplete hashes, a mismatched
commit and binaries whose embedded Go package/module/target metadata differs.
The bundle is a dry-run artifact retained for 30 days; it does not create a tag
or GitHub Release.

The dependent `packaged-smoke` job downloads that retained archive rather than
rebuilding it. Without a Go setup step, it safely expands the fixed layout into
a new directory, runs the packaged memory API with an empty `PATH`, probes it
with the packaged healthcheck, completes a retrying checksum job and requires a
zero exit after SIGTERM. Its commit-bound `packaged-smoke-<sha>` JSON evidence
is retained for 30 days. PostgreSQL package execution is outside this gate.

The following `packaged-postgres-smoke` gate downloads the same archive and
uses an ephemeral PostgreSQL 16 service. Without installing Go, it runs the
packaged migration twice, starts packaged API and worker processes, completes a
retrying durable task, restarts both processes, reads the persisted result and
completes another task. Its evidence is retained for 30 days; this is not a
production database, upgrade-migration or failover claim.

The final `candidate-evidence-summary` gate reads the same run's job and
artifact metadata, downloads the attestation, archive and both smoke results,
and emits one canonical reviewer index. The index requires all ten upstream
jobs to be successful, records the four GitHub artifact IDs and digests, and
proves both smoke results refer to the downloaded archive SHA-256. It is
navigation evidence, not a signature or permission to tag.

Before selecting a tag, independently download that summary ZIP and run
`scripts/verify_candidate_evidence_summary.py` with GitHub's recorded digest
and the intended repository, SHA, run ID and version. The verifier rejects ZIP
substitution, unsafe or extra entries, non-canonical or expanded schemas,
identity/URL substitution and release archive digest disagreement. The first
reviewed example is preserved under
[`docs/releases/9e37407/`](releases/9e37407/). A later head requires a new
summary and review.

## Immutable candidate gates

- [ ] The candidate is the current `origin/main` commit, has no unresolved release-blocking PR and the tracked tree is clean.
- [ ] The fresh-clone commands above pass with the Go version in `.go-version`.
- [ ] The main-branch CI run for that exact commit passes `verify`, `postgres`, `web`, `e2e`, `measurement`, and `incident`, then uploads its successful `candidate-<sha>` attestation.
- [ ] No credentials, generated artifacts, binaries, coverage output, or dirty measurement bundles are tracked.
- [ ] The dependent release-bundle job verifies and uploads the exact candidate's bounded Linux amd64 archive.
- [ ] The packaged-smoke job downloads that exact archive and passes healthcheck, checksum/retry and graceful SIGTERM checks without a Go toolchain runtime path.
- [ ] The packaged-postgres-smoke job uses that archive to pass migration, cross-process durable execution, restart persistence and graceful shutdown checks against ephemeral PostgreSQL.
- [ ] The candidate-evidence-summary job binds all ten successful upstream jobs and the four exact evidence artifacts to the same repository, commit, run, version and release archive digest.
- [ ] The unextracted candidate-evidence summary ZIP passes independent digest, archive-shape, canonical-schema and candidate-binding review using GitHub's recorded artifact digest.

## Final review record

Keep this tracked checklist as a template. Record final gate decisions in a
separate review document outside the candidate working tree, identifying the
full SHA, run ID/attempt, artifact IDs and GitHub digests, commands/results,
reviewer and unresolved gaps. A completed record must refer to one immutable
candidate; it must not infer current success from an older audit.

Committing completed checkboxes or a review changes `main` and therefore creates
a new candidate. Historical audits can be committed when they preserve a useful
finding, such as the [post-pgx-upgrade closure audit](releases/6e4962b/README.md),
but generating another audit commit for every successful run is not a release
gate. For the final selection, leave the reviewed source untouched and use the
CI artifacts and external review record. Check that the working tree is clean,
no blocking PR has appeared and remote main still equals the reviewed SHA
immediately before tagging. If it changed, review the new candidate instead.

A green workflow completes technical checks; it does not select the release
commit or authorize publication. Tagging and publishing remain separate actions.

## Tag and publish

Only after every gate is checked on one immutable commit:

```sh
git fetch origin main --tags
test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"
git tag -a v0.1.0 -m "small-chain-platform v0.1.0"
git push origin v0.1.0
```

Create the GitHub release from that annotated tag and link its successful CI
run. If a required job fails or `main` advances, do not reuse the candidate
result: fix or rebase, then rerun the gates on the new commit. The release
process creates no deployment and provisions no cloud resources.
