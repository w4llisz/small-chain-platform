# M1 verification record

Local verification for this change: 2026-09-30, Linux amd64, Go 1.27.1.

| Check | Observed result |
| --- | --- |
| `make verify` | Passed formatting, vet, race tests, static build and process smoke |
| Job engine package coverage | 92.5% statements; see CI for subsequent changes |
| HTTP API package coverage | 95.4% statements |
| `make fuzz` | Passed a 10-second normalization fuzz run, 114,593 executions, no failing input |
| Real process smoke | Passed retry/result, idempotency, SIGTERM drain and forced-deadline cancellation |
| Docker | No Docker engine available locally; workflow includes a build check |
| GitHub Actions | Inspect the PR's actual checks; local results do not imply remote success |

The command package is exercised by an external process smoke test, so its code is not included in the unit test coverage counters. Package coverage above is not a repository-wide coverage claim. The fuzz execution count is input-testing evidence, not a service throughput benchmark.

Tests focus on concurrent idempotency, worker/queue bounds, safe admission failure, retry classification/exhaustion, panic containment, late-success timeout rejection, cancellation in three nonterminal states, shutdown races, terminal immutability, retention limits, HTTP errors and a real HTTP lifecycle. No durability, multi-process recovery or performance claim has been tested in M1.

Reproduce with `make verify` and `make fuzz`. CI uses four fuzz workers to bound resource use; execution count will vary by machine.

## M2.1 admission increment — 2026-10-01

Local: Linux amd64, Go 1.27.1. `make verify` passed formatting, vet,
race tests, build and real-process smoke. The PostgreSQL integration suite also
compiled with `go test -tags=integration -run='^$' ./internal/postgres`; that
compile-only command is **not** evidence of database execution.

This workspace cannot run a native PostgreSQL service. The `postgres` CI job
therefore provisions a real PostgreSQL 16 service and runs
`make test-integration` with `-race`, then invokes the migration command twice.
Before main is advanced, the candidate is checked on a `feat/` branch; inspect
the candidate commit's actual [CI checks](https://github.com/w4llisz/small-chain-platform/actions/workflows/ci.yml)
for the integration result. The other CI job continues to check the M1 service,
fuzzing and Docker build. Untagged coverage excludes integration tests and does
not represent durable-store test coverage.

Database tests are listed in [the PostgreSQL guide](postgres.md). They test
transactional admission and reconnect persistence, not worker or database
crash recovery. No performance measurement is claimed.

The first candidate's [PostgreSQL job](https://github.com/w4llisz/small-chain-platform/actions/runs/36848797587/job/110325282403)
passed all four integration test groups (including their subcases) and both
migration-command executions. Its container build exposed a missing `go.sum`
entry in the existing `.dockerignore` allowlist; the follow-up build fix includes
that file in the Docker context. Main promotion waits for the fixed candidate's
full CI result. Local fuzzing also passed (10-second budget, 434,357 executions);
this is input-validation evidence, not throughput.

## M2.2 claim increment — 2026-10-02

Local, Linux amd64 with Go 1.27.1: the integration-tagged PostgreSQL package
compiled and passed `go vet`; this is not a substitute for database execution.
The candidate branch CI provisions PostgreSQL 16 and runs the complete suite with
the race detector before main is advanced. New real-DB cases exercise two-pool
concurrent claiming, `SKIP LOCKED`, eligibility/order, attempt/version changes,
the ready partial index, input bounds and canceled contexts. `make verify`, fuzz,
module verification and container build remain required in the same workflow.

No heartbeat, fenced completion, expired-lease recovery, database worker or
performance result is claimed by this increment.

## M2.3 fenced lifecycle increment — 2026-10-03

Local, Linux amd64 with Go 1.27.1: `make verify` passed formatting, vet, race
tests, static build and the real-process smoke workflow. The integration-tagged
PostgreSQL package is also compiled locally before submission. Database execution
is delegated to candidate-branch CI, which provisions PostgreSQL 16 and runs the
complete suite with the race detector; inspect the candidate commit's actual
checks rather than treating compilation as database evidence.

New real-database cases cover heartbeat from database time, fenced success,
delayed retry and attempt exhaustion, expired/stale lease rejection, authoritative
cancel with version advance, idempotent cancellation, a two-connection
completion/cancel race, and upgrade backfill for legacy terminal states. No
expired-lease recovery, database-backed worker/HTTP path, exactly-once side
effects or performance result is claimed.

## M2.4 expired-lease recovery increment — 2026-10-04

Local, Linux amd64 with Go 1.27.1: the integration-tagged PostgreSQL package is
compiled and vetted before submission, and `make verify` covers formatting, vet,
race tests, static build and the real-process M1 smoke workflow. Real database
execution remains a candidate-branch CI gate: PostgreSQL 16 runs the complete
integration suite with the race detector before main is advanced.

New database cases exercise live-versus-expired eligibility, database-time retry
delay, persisted budget exhaustion, version advance and lease clearing, stale
completion rejection for every recovered claim, the partial recovery index,
input/cancellation behavior, and two independent sweepers recovering 24 rows
exactly once. This proves the recovery transition, not a process-kill workflow:
the database worker loop is still planned. No throughput or exactly-once claim is
made.

## M2.5 database worker increment — 2026-10-05

Local, Linux amd64 with Go 1.27.1: `make verify` passed formatting, vet, all
unit/HTTP tests under the race detector, static build and the real-process M1
smoke workflow. The new `internal/dbworker` unit suite reported 80.5% statement
coverage and exercises free-slot polling, the concurrency bound, success,
retryable/permanent outcomes, panic containment, heartbeat-loss cancellation,
UTF-8 error bounds, and shutdown-before-drain ordering. The race detector found
and the implementation fixed a claim/executor read-write race during development.

The integration-tagged packages are compiled locally before submission. A
candidate-branch CI run is the real PostgreSQL 16 gate and runs both the store
and worker suites with `-race`. Its new scenario proves lease renewal for an
attempt longer than the initial lease, persisted retry, and expired-claim
recovery. This does not yet prove OS-process kill/restart behavior, durable HTTP
admission, exactly-once effects or throughput.

## M2.6 process recovery increment — 2026-10-06

Local, Linux amd64 with Go 1.27.1: `make verify` passed formatting, vet, race
tests, both static binaries and the existing real-process M1 smoke workflow.
The worker command reported 56.8% statement coverage from argument validation;
the process lifecycle is exercised externally. A 10-second fuzz run passed
272,879 executions. The integration-tagged packages and process test compile and
pass vet locally; database execution remains gated by candidate CI with a
disposable PostgreSQL 16 schema.

The new integration case builds the worker with the Go race detector, starts two
Linux child processes with distinct owners, waits until worker A has a persisted
lease, starts worker B, then kills A with SIGKILL. It requires B to recover and
complete the job on attempt two, checks the fencing-version sequence, rejects
A's captured completion token, and verifies B exits cleanly on SIGTERM. This is
process recovery evidence for the trusted checksum handler. It does not prove
durable HTTP admission, arbitrary external side-effect idempotency, exactly-once
execution or performance.

## M2.7 bounded admission and retention increment — 2026-10-07

Local, Linux amd64 with Go 1.27.1: `make verify`, integration-tag compilation,
integration-tag vet and module verification are required before submission. The
real PostgreSQL 16 suite remains a candidate-branch CI gate. New database cases
configure a two-record cap, prove replays/conflicts still work while new keys are
rejected, delete only terminal history beyond the replay window, reuse a key only
after deletion, and race 16 admissions against cleanup through two pools while
checking both the cap and retained counter. These are correctness checks; no
throughput, production retention cadence or durable HTTP claim is made.

## M2.8 durable HTTP increment — 2026-10-08

Local, Linux amd64 with Go 1.27.1: `make verify`, integration-tag compilation,
integration-tag vet and module verification are required before submission.
The database-backed API is exercised by candidate-branch CI against PostgreSQL
16 with the race detector and a real race-instrumented server binary.

The new process case obtains 202 only after a durable submit, maps a one-record
database cap to 503, stops the API with SIGTERM, restarts it on the same schema,
and verifies same-key replay, lookup, changed-payload conflict, cancellation and
the PostgreSQL backend metric. The server never creates a memory engine in this
mode. This proves API-process restart persistence, not database disaster
recovery, scheduled cleanup, exactly-once side effects or throughput.

## M2.9 retention maintenance increment — 2026-10-09

Local, Linux amd64 with Go 1.27.2: `make verify`, the focused maintenance race
tests, integration-tag compilation/vet and module verification are required
before submission. Candidate-branch CI runs the real PostgreSQL 16 suite.

The retention runner performs one startup sweep and serial periodic sweeps,
logs a failed call before retrying on the next cadence, and exits when its
in-flight store call observes cancellation. The real API process case ages a
canceled record outside the configured replay window, waits for the scheduled
bounded purge to release a one-record cap, and then requires clean SIGTERM
shutdown. Readiness remains tied to draining/database connectivity rather than
the previous maintenance result. No retention throughput or production cadence
claim is made.

## M2.10 transactional event foundation — 2026-10-10

Local, Linux amd64 with Go 1.27.2: `make verify`, a 10-second normalization fuzz
run, integration-tag compilation/vet and `go mod verify` passed. The real
PostgreSQL 16 suite remains the candidate-branch CI gate.

Migration `0006_job_events.sql` backfills only the provable admission event for
older rows. New admissions write one event even under 32-way same-key
concurrency, and two concurrent claimers write one event for each of 24 distinct
fencing versions. Failure-injection triggers make submitted or claimed event
inserts fail; the tests require the corresponding job row/capacity counter or
claim state/attempt/version to remain unchanged. Outcome events and event reads
are not yet implemented, and no event throughput claim is made.

## M2.11 complete lifecycle events — 2026-10-11

Local, Linux amd64 with Go 1.27.2: `make verify`, integration-tag compilation,
integration-tag vet and module verification are required before submission. The
real PostgreSQL 16 suite remains the candidate-branch CI gate.

Migration `0007_outcome_events.sql` adds resulting-state and bounded-message
evidence plus uniqueness constraints for worker outcomes, recovery fences and
terminal transitions. Success, retry scheduling, worker failure, expired-lease
recovery and cancellation now insert an event in the same statement as their
state update; heartbeats remain intentionally absent. Integration tests inject
a rejected success event and require the job to stay running, count concurrent
recovery events, and require a completion/cancel race to produce exactly one
terminal event. Event throughput measurements are not implemented.

## M2.12 bounded event reads — 2026-10-12

Local, Linux amd64 with Go 1.27.2: `make verify`, integration-tag compilation,
integration-tag vet and module verification are required before submission. The
candidate-branch workflow runs the full race-enabled PostgreSQL 16 integration
suite, including the real API process.

The new store case proves a three-event lifecycle crosses a two-row page without
duplication, preserves outcome state and fencing fields, returns a non-null
empty final page, distinguishes a missing job and rejects invalid bounds. The
process case reads submitted and canceled events through the HTTP cursor across
a server restart. These checks prove bounded cursor semantics against the
project's test workload; they do not claim snapshot export across requests,
indefinite audit retention or measured query throughput.

## M3.1 bounded job-list API — 2026-10-13

Local, Linux amd64 with Go 1.27.2: `make verify`, integration-tag compilation,
integration-tag vet and module verification are required before submission. The
candidate workflow runs PostgreSQL 16 with the race detector and the real API
process.

The store case creates deterministic recent-job ordering, crosses a two-row
page, inserts a newer row between requests and proves the later page neither
duplicates nor shifts. It also checks state filtering, non-null empty results,
input bounds and both list index shapes. The process case paginates queued jobs
after API restart, rejects reuse of a cursor under another state filter and
finds a canceled job through the filter. This proves contract correctness for
the test workload, not a cross-request snapshot or measured query latency.

## M3.5 real-stack operator workflow — 2026-10-21

Local, Linux amd64 with Go 1.27.2 and Node.js 24.19.0: `make verify`, all 32
Vitest client/component tests, TypeScript checking, the Vite production build,
shell syntax checking and Playwright test discovery passed. This local runtime
did not provide PostgreSQL or a Chromium installation, so it did not execute
the real-stack browser case and makes no local E2E-pass claim.

The candidate workflow provisions PostgreSQL 16 and Chromium, applies the real
migrations, then starts the compiled API, one database worker and Vite. Its one
30-second Playwright case submits a delayed job, waits for a committed running
lease, finds that job through the Running filter, inspects its claimed event and
owner, confirms cancellation, and requires a persisted canceled state from the
API. The CI result is the acceptance evidence; traces and screenshots are
retained only on failure. This proves one Chromium operator path, not visual
fidelity across browsers or production deployment.

## M4.1 durable state gauges — 2026-10-22

Local, Linux amd64 with Go 1.27.2: the focused HTTP/PostgreSQL packages run with
the race detector, the full `make verify` suite and integration-tag compilation
are required before submission. The local runtime has no PostgreSQL service, so
the real database assertion remains a candidate-commit CI gate.

The store test creates one queued and one canceled record and requires explicit
zeroes for the other four states from a single database snapshot. The API unit
case injects a state-read failure and requires HTTP 200, an `up` gauge of zero,
and no potentially stale `small_chain_jobs` series. The existing real API
process test now requires two queued and zero canceled rows after retention.
These gauges describe retained state at scrape time; they do not measure queue
latency, execution duration, throughput or an SLO.

## M4.2 durable-worker attempt histogram — 2026-10-23

Local, Linux amd64 with Go 1.27.2: `make verify` passed formatting, vet, all Go
tests under the race detector, static builds and the real-process memory-mode
smoke test. Integration-tagged PostgreSQL, worker-process and HTTP packages
compiled and passed vet; `go mod verify` also passed. The local runtime did not
provide PostgreSQL, so those compile-only checks are not database execution
evidence.

Focused tests execute three attempts concurrently and require one metric
observation for each success, retryable failure and recovered panic. Direct
histogram tests require exact cumulative bucket, `+Inf`, sum and count output,
including an observation beyond the accepted 30-second task timeout. The
command handler test requires Prometheus text content on `GET /metrics` and a
405 response for `POST`. The histogram describes process-local trusted executor
wall time; it resets on restart and excludes queue wait and every database call.
No percentile, workload latency, throughput or SLO result is claimed.

[CI run #46](https://github.com/w4llisz/small-chain-platform/actions/runs/39943382842)
completed successfully on 2026-10-23: `verify`, PostgreSQL integration,
frontend verification and the real-stack Chromium E2E job all passed.

## M4.3 health-ordered Compose demo — 2026-10-24

Local, Linux amd64 with Go 1.27.2: `make verify` passed formatting, vet, all Go
tests under the race detector, four static command builds and the real-process
memory smoke test. The health probe unit test, Compose YAML parsing, Compose
smoke shell syntax, integration-tag compilation/vet and module verification also
passed. This runtime does not provide Docker, so it cannot execute the stack
locally; no local Compose-pass claim is made.

The CI smoke case validates the Compose model, builds the shared non-root
scratch image, waits for PostgreSQL health and a successful one-shot migration,
then checks API readiness and worker metrics. It submits one checksum task,
requires the durable API to report `succeeded`, and requires both authoritative
database metric collection and at least one worker-duration observation. A
bounded failure path prints container state/logs, and the exit trap always
removes the isolated project's containers and volume. This is startup and
single-task evidence for the local demo topology, not a load, failover or
production deployment result.

## M4.4 provisioned local observability — 2026-10-25

Local checks passed shell syntax, YAML parsing, dashboard JSON parsing and
`git diff --check`. This runtime provides neither the Go toolchain nor Docker
Compose: `make verify` stopped immediately because `gofmt` and `go` were not
found, and `docker compose config` was skipped. Only CI can execute those checks
and the new images; no local Go, Compose, Prometheus or Grafana pass is claimed.

The extended Compose smoke test has a 60-second bound per endpoint or query. It
requires Prometheus to report both application targets up, a successful durable
state read and at least one completed worker attempt after a real submitted
job. It then retrieves the immutable `small-chain-overview` dashboard through
Grafana's anonymous Viewer API and checks its UID and title. This is wiring and
provisioning evidence. The dashboard's count, mean and fixed-bucket panels are
not a performance benchmark, percentile, availability result or production
SLO.

## M4.5a bounded load generator — 2026-10-26

The deterministic HTTP suite drives ten requests through a three-request
ceiling and requires the observed server concurrency to equal that ceiling.
It verifies unique ordered idempotency keys, exact classification of 202, 200,
429, record-capacity 503 and 500 responses, monotonic cumulative buckets and a
versioned payload hash. A transport double fails every call and proves four
configured requests produce four visible transport errors without retries.
Table-driven validation covers URL scope and every request/task bound.

Local Linux amd64 verification uses Go 1.27.2. The focused race test passed and
the new `internal/loadgen` package reported 90.1% statement coverage. Full
`make verify` passed vet, all race tests, five static command builds and the
real-process smoke test. During that run, `check-fmt` exposed that a missing
`gofmt` executable could previously print an error but still satisfy the empty
output test; the target now fails explicitly and supports a `GOFMT` override.
A functional command smoke sent 12 uniquely keyed requests at concurrency three
to the real memory-mode API; all 12 were accepted, the outcome sum equaled the
offered count and the `+Inf` bucket contained all observations. This only checks
the report contract and is not retained as performance evidence. M4.5b remains
the measured-report step.

## M4.5b1 raw-evidence harness — 2026-10-27

The collector statically passed Bash syntax, workflow YAML parsing and
`git diff --check`. Local Go verification passed with Go 1.27.2: formatting,
vet, race tests, five static command builds and the real-process smoke test.
This runtime has no Docker daemon, so it did not execute the Compose matrix;
the main-push measurement job is the first end-to-end collection authority.

The harness itself requires nine complete 60-request reports, exact outcome
accounting, all 540 durable jobs in `succeeded`, no active durable jobs and at
least 540 observed worker attempts. It retains raw reports, Prometheus query
responses, environment metadata, final container snapshots and hashes, while
its bounded failure path captures logs before deleting isolated volumes. These
checks prove evidence integrity and convergence for this synthetic workload.
They do not establish portable throughput, a percentile, availability or an
SLO. A measured report remains M4.5b2.

## M4.5b2a offline evidence verification — 2026-10-28

The Go validator has deterministic fixtures for a complete evidence bundle and
requires its provenance, scenario matrix, exact admission accounting,
Prometheus convergence and non-empty runtime snapshots. Negative cases prove a
changed scenario is rejected by SHA-256, rehashed queue rejection still fails
the semantic checks, and active durable work fails convergence validation.

Local Go 1.27.2 `make verify` covers formatting, vet, all race tests, six static
commands and the real-process smoke test. Bash syntax, workflow YAML parsing
and `git diff --check` also pass. No Docker daemon is available locally, so the
real measurement artifact and its report remain CI-dependent and are not
claimed here.

## M4.5b2b commit-bound provenance — 2026-10-29

The evidence command now requires `-expected-commit` and defaults to rejecting
artifacts whose hashed context records tracked-tree changes. The Compose
collector supplies its own full HEAD and explicitly requires a clean tree.
Race-tested negative cases use otherwise valid, fully rehashed fixtures to
prove a different expected commit and a dirty tree are rejected.

Local Go 1.27.2 `make verify` passes formatting, vet, all race tests, six static
command builds and the real-process smoke test. Bash syntax and
`git diff --check` also pass. The environment still has no Docker daemon, and
GitHub Actions did not start for the two preceding connector-authored commits;
no Compose measurement or artifact result is claimed.

## M4.5b2c deterministic evidence report — 2026-10-30

The evidence command now has a Markdown output mode that runs only after bundle
integrity, source provenance, workload accounting and terminal convergence all
pass. It rechecks covered file digests while reading report inputs, sorts rows
by concurrency and repetition, and copies only recorded context, per-run
admission observations and terminal worker snapshots. A new negative case
proves a rehashed scenario with task controls outside the declared matrix is
rejected. Synthetic fixtures prove repeated rendering is byte-for-byte stable.

The generated document explicitly avoids percentiles, request-rate division,
scaling claims, thresholds and SLOs. It is a deterministic review view, not a
real measurement result. The local `make verify` result and current CI state
for this revision are recorded in the corresponding commit report rather than
predeclared here.

## M4.5b3 first reviewed CI measurement — 2026-10-31

CI run #53 completed `web`, `verify`, `postgres`, real Chromium `e2e` and the
isolated Compose `measurement` job successfully. The measurement artifact was
downloaded before expiry; its ZIP SHA-256
`26370acb4f50dc199715653abc0b6ddac876d007ec3b2bd89fa0f3f84f43ad1b`
matched GitHub's recorded digest.

The source-revision validator passed all hashes, matrix controls, admission
accounting, Prometheus target/state convergence and worker observations for
`8444b4f0c4bc18b63ecf873504e36521acba03fb`. Re-rendering the Markdown from the
downloaded JSON was byte-identical. The committed evidence records 540 accepted
requests, 540 durable successes, zero active jobs and 540 worker attempts. A
repository-level `make verify` also passes after adding the report and docs.

This is one shared-runner, fixed-order, no-warm-up experiment. The review does
not claim production throughput, percentile latency, causal scaling,
availability or an SLO. All raw inputs and limitations are preserved under
`docs/measurements/8444b4f/` for independent review.

## M4.6a optional bounded tracing — 2026-11-01

The API tracing test supplies a sampled W3C parent, requires exactly one fixed
admission server span and checks the resulting trace ID, generated job ID,
replay flag and bounded outcome. It rejects any exported payload or idempotency
key value. A synchronous exporter that always fails still leaves the HTTP
response at 202, proving the observation path cannot change admission success.
The worker test requires one consumer span with job ID, attempt, fencing version
and terminal outcome while excluding payload and owner.

Go 1.27.2 `make verify` passes formatting, vet, all race tests, six static
command builds and the real-process retry/idempotency/SIGTERM smoke test. The
focused tracing, HTTP and worker race tests pass; `internal/httpapi` reports
86.0% statement coverage and `internal/dbworker` reports 82.8%. Integration-tag
compilation/vet and `go mod verify` also pass. A real memory-mode binary pointed
at an unreachable loopback OTLP endpoint still returned 202 for a submission
and exited zero after SIGTERM, exercising the bounded batch export failure path.
The preceding main revision's CI
run #54 is green across web, verify, PostgreSQL, Chromium E2E and measurement.

No live collector is available in this execution environment, so this increment
does not claim a verified OTLP network delivery or cross-process trace view.
That bounded Compose collector smoke is the M4.6b task. The current worker span
is a separate root correlated by generated job ID; no persisted parent/child
relationship is claimed.

## M4.6b optional Collector evidence — 2026-11-02

The opt-in Compose profile pins OpenTelemetry Collector Contrib v0.164.0 and
keeps the default service set independent. Its local-only pipeline has a
128 MiB memory limiter, 64-span maximum batches, a 256 MiB container ceiling
and a newline-delimited JSON sink that rotates at 5 MiB with two one-day
backups. The file exporter is alpha and is used only as disposable local
evidence, not as a production trace store.

The fresh-project smoke first rejects any default configuration that includes
the Collector. It then starts the profile, submits one real durable job and
requires an `accepted` API span plus a `succeeded` worker span with the same
32-character job ID. The validator rejects sensitive attribute names and the
known payload, idempotency key and worker owner values anywhere in retained
evidence.

Four standard-library synthetic tests pass for correlated evidence, a missing
successful attempt, a sensitive attribute name and a forbidden value. Python
compilation, shell syntax, YAML parsing and repository checks also pass. Docker
is unavailable in this local execution environment, so the real Collector
delivery check is assigned to the bounded CI `compose-trace-smoke`; no local
network-delivery result is claimed here.

## M4.7a bounded worker-crash drill — 2026-11-03

The new standard-library validator has synthetic cases for the accepted
claim/recovery/reclaim/success sequence, an incorrect recovery fence, a
non-SIGKILL exit and a missing recovery-worker attempt metric. These tests run
inside `make verify`. Shell syntax, Compose/workflow YAML parsing and tracked
diff checks are also part of the candidate verification.

The isolated real-stack command waits for worker A's version 1 claim before
SIGKILL. It retains exit 137 with `OOMKilled=false`, then requires worker B to
record recovery version 2, claim and success version 3, terminal attempt two and
the expected checksum. Its generated report explains the stale-writer fence and
the exactly-once limitation; its manifest covers every retained evidence file.

Docker is unavailable in this local execution environment, so no local
container-crash result is claimed. The independent main-push `incident` CI job
is the real PostgreSQL/Compose acceptance gate and uploads its raw bundle for 14
days.

## M4.7b reviewed worker-crash evidence — 2026-11-04

[CI run #57](https://github.com/w4llisz/small-chain-platform/actions/runs/41617447374)
passed all six jobs for commit `899cce9edf522f6ffba1591b54cdd8bda68d0e6e`.
Artifact `13220904619` was downloaded through the authenticated GitHub account.
Its ZIP SHA-256 was
`1ff017a6573fc4a6fb5e785c5d71b42f8c1e37d45e0997ed895065f8d44dc7b8`,
matching GitHub's recorded digest.

The new manifest verifier recomputed every listed SHA-256, rejected unlisted or
missing files and accepted exact coverage of the eight non-manifest files. The
existing semantic validator accepted job `0757362e18fe3c6732e36ee9d02d7c8e`,
SIGKILL exit 137 outside OOM handling, the version 1 → 2 → 3 fencing sequence,
success on attempt two and one recovery-worker attempt. A regenerated report
was byte-identical to the artifact `README.md`. Eight focused Python tests pass,
including corruption and exact-coverage failures.

Local Linux amd64 verification with Go 1.27.2 passed `make verify`,
integration-tag compilation and vet, `go mod verify` and `git diff --check`.
This review did not rerun Docker locally; CI run #57 is the source of the
preserved real PostgreSQL/Compose result.

The extracted bundle is preserved at `docs/incidents/899cce9/`. This review
confirms one synthetic checksum recovery run and the integrity of its retained
evidence. It does not establish exactly-once external effects, production
availability, recovery-time guarantees or an SLO.

## M4.8a portfolio evidence index — 2026-11-05

The new `docs/evidence.md` maps eight implemented claims to core code,
executable checks, reviewed runtime evidence and an explicit non-claim. Its
completion checklist covers the accepted M4 scope: the durable Compose stack,
metrics, optional tracing, reviewed measurement, reviewed worker-crash evidence
and linked runbook claims.

Two standard-library tests resolve more than 30 relative links, require every
target to remain inside the repository, check the claim-table shape and retain
the six-item completion checklist. This is navigation integrity, not a new
runtime correctness result. The source baseline was commit `59ea876`, whose
[CI #58](https://github.com/w4llisz/small-chain-platform/actions/runs/41818785830)
passed all six jobs before this increment.

Local Linux amd64 verification with Go 1.27.2 passed `make verify`: formatting,
vet, race-enabled Go tests, all 14 Python tests, six static binaries and the
real-process retry/idempotency/shutdown smoke. Integration-tagged packages also
compiled and passed vet, `go mod verify` passed, and `git diff --check` was
clean. No local Docker result is claimed for this documentation-only increment;
the next main-push CI remains the real Compose/PostgreSQL/Chromium gate.

## M5.1 release-candidate audit — 2026-11-06

The audit started from a new clone of remote `main` at `65b2a73`. Its
[CI run #61](https://github.com/w4llisz/small-chain-platform/actions/runs/42012055645)
had all six jobs green. The clone exposed one release defect: four Go CI jobs
and the Docker builder independently pinned Go 1.27.1 while an already-green
dependency PR proposed Docker Go 1.27.3. The candidate now records 1.27.3 once
in `.go-version`; every Go CI job reads it, the Docker builder matches it and a
standard-library test rejects future drift. The `go 1.27.0` module directive
remains the language compatibility floor rather than pretending to be a build
toolchain pin.

On Linux amd64, an exact Go 1.27.3 toolchain completed `make verify`: formatting,
vet, race-enabled Go tests, all 16 Python repository tests, six static binaries
and the real-process retry/idempotency/shutdown smoke passed. `go mod verify`
passed. PostgreSQL-tagged packages compiled and passed vet; those commands did
not execute database cases because no local database was supplied.

The v0.1.0 checklist freezes scope, records seven candidate gates and leaves all
seven unchecked until one immutable commit passes. Docker is unavailable in
this local environment, so no local image, PostgreSQL, Chromium, measurement or
incident result is claimed. The candidate's main-push workflow remains the
authoritative real-stack gate.

## M5.2 pgx dependency release gate — 2026-11-07

The review started from remote `main` at `a6b69a2`; its
[CI run #62](https://github.com/w4llisz/small-chain-platform/actions/runs/42204748540)
had all six jobs green. Dependabot PR #6 was based on the older `59ea876`
revision, so its green checks were treated as supporting evidence rather than
reused as acceptance for the current release candidate.

pgx v5.12.0 fixes upstream high-severity issues in simple-protocol batches and
required authentication/channel binding. A repository search found no
`SendBatch`, simple-protocol selection, custom `BatchResults`, `require_auth`,
or required-channel-binding use. The module update still removes the affected
v5.11.0 library from the durable database boundary, upgrades `puddle` from
v2.2.2 to v2.2.3, and adds a standard-library test that rejects a future pgx
downgrade below v5.12.0.

On Linux amd64 with Go 1.27.3, `make verify` passed formatting, vet, all
race-enabled Go tests, 17 Python repository tests, six static binaries and the
real-process retry/idempotency/shutdown smoke. `go mod verify` passed, and the
PostgreSQL-tagged packages compiled and passed vet. No local PostgreSQL or
Docker service was available, so no local database, Compose, Chromium or
worker-SIGKILL result is claimed; the main-push workflow remains the real-stack
acceptance gate for this dependency revision.

## M5.3 release notes and preparation closure — 2026-11-08

This increment started from remote `main` at `9cd820a`; its
[CI run #63](https://github.com/w4llisz/small-chain-platform/actions/runs/42365099417)
had all six jobs green. GitHub showed no open pull request, tag or published
release. The v0.1.0 candidate notes now derive their scope, run modes,
compatibility, migration path, verification evidence and deployment boundaries
from repository sources instead of treating a future release description as a
new capability claim.

The release checklist now separates three completed preparation checks from
four immutable-candidate checks. The latter intentionally stay open: selecting
and attesting an exact release commit must happen only after that commit's own
six-job main workflow is green. A standard-library contract test resolves every
relative release-note link inside the repository and rejects unsupported
availability, exactly-once and production-readiness wording.

On Linux amd64 with Go 1.27.3, `make verify` passed formatting, vet, all
race-enabled Go tests, 18 Python repository tests, six static binaries and the
real-process retry/idempotency/shutdown smoke. `go mod verify` passed, and the
PostgreSQL-tagged packages compiled and passed vet. No local PostgreSQL or
Docker service was available, so no local database, Compose, Chromium,
measurement or incident result is claimed. No tag or GitHub release was created;
the new commit's main workflow is the acceptance gate for this documentation
and contract-test increment.

## M5.4 commit-bound candidate attestation — 2026-11-09

This increment started from remote `main` at `e6a1364`; its
[CI run #64](https://github.com/w4llisz/small-chain-platform/actions/runs/42470925573)
passed `verify`, `postgres`, `web`, `e2e`, `measurement`, and `incident`.
GitHub showed no open pull request. No tag or published release existed when
the increment started.

The workflow now adds `candidate-attestation` after those six jobs. In its own
fresh checkout the generator requires `HEAD == GITHUB_SHA`, a clean tracked
tree and no tracked repository-generated paths or common credential/private-key
file names. It emits deterministic JSON containing the candidate repository,
ref, SHA, commit URL, run ID, run URL, required jobs and tracked-file count, then
uploads `candidate-<sha>` for 30 days. The generator checks paths and Git state;
it does not inspect every file for secrets or provide a cryptographic signature.

On Linux amd64 with Go 1.27.3, `make verify` passed formatting, vet, all
race-enabled Go tests, 23 Python repository tests, six static binaries and the
real-process retry/idempotency/shutdown smoke. `go mod verify` passed, and the
PostgreSQL-tagged packages compiled and passed vet. No local PostgreSQL or
Docker service was available, so no local database, Compose, browser or
candidate-artifact result is claimed. The new commit's GitHub workflow is
authoritative for the dependency ordering and uploaded candidate artifact.
This increment does not create a tag, GitHub Release, deployment or cloud
resource.

## M5.5 reviewed candidate attestation — 2026-11-10

This review started from a fresh clone of remote `main` at `a401fe1`. Its
[CI run #65](https://github.com/w4llisz/small-chain-platform/actions/runs/42605311933)
passed all six evidence jobs and the dependent `candidate-attestation` job.
GitHub showed no open pull request, tag or published release.

Artifact `13667377873` was downloaded through the authorized GitHub account.
The original ZIP SHA-256 matched GitHub's recorded
`2f50ab2ddcaabbee1e73fafb6529280aef313e91b43d3a2de91641792d37a162`.
It contained only a regular, unencrypted, non-symlink `attestation.json` entry.
The new offline verifier accepted its canonical schema and exact repository,
main-ref, commit, run, required-job and clean-source binding. The raw JSON is
preserved under `docs/releases/a401fe1/` with review metadata and limitations.

On Linux amd64 with Go 1.27.3, `make verify` passed formatting, vet, all
race-enabled Go tests, 30 Python repository tests, six static binaries and the
real-process retry/idempotency/shutdown smoke. `go mod verify` passed, and the
PostgreSQL-tagged packages compiled and passed vet. The verifier also accepted
the real downloaded artifact. No local PostgreSQL or Docker service was
available, so no new local database, Compose or browser result is claimed.

The verifier establishes artifact integrity and provenance, not a signature,
general secret scan, production-readiness result or permission to tag. This
review commit advances `main`; therefore the historical `a401fe1` snapshot is
not a tag candidate after this commit lands.

## M5.6 bounded release-bundle dry run — 2026-11-11

This increment started from remote `main` at `f753eea`; its
[CI run #66](https://github.com/w4llisz/small-chain-platform/actions/runs/42804213067)
passed the six evidence jobs and `candidate-attestation`, and GitHub showed no
open pull request. The new dependent job waits for that attestation, builds the
four operational Linux amd64 binaries from the same clean SHA and uploads one
30-day dry-run archive without creating a tag or GitHub Release.

The standard-library builder fixes gzip/tar timestamps, entry order, ownership
and modes. Its verifier enforces the exact eight-file layout, a 64 MiB archive
and 128 MiB expanded bound, regular-file-only entries, canonical commit and
toolchain metadata, complete SHA-256 coverage, and embedded Go package, module,
CGO, GOOS and GOARCH values for every binary. Synthetic tests cover
deterministic output, commit substitution, hash corruption, extra entries,
symbolic links and module substitution.

On Linux amd64 with Go 1.27.3, `make verify` passed formatting, vet, all
race-enabled Go tests, 39 Python repository tests, six static binaries and the
real-process retry/idempotency/shutdown smoke. `go mod verify` passed, and the
PostgreSQL-tagged packages compiled and passed vet. No local Docker or
PostgreSQL service was available, so no local database, Compose, browser or
packaged-runtime result is claimed; the main workflow builds the exact remote
bundle and remains authoritative for real-stack and artifact-upload evidence.

## M5.8 packaged durable-stack smoke — 2026-11-13

This increment started from remote `main` at `83918d4`; its
[CI run #68](https://github.com/w4llisz/small-chain-platform/actions/runs/43201102908)
passed all nine jobs including the first package-consumer gate, and GitHub
showed no open pull request. The new dependent gate downloads the same release
archive and exercises packaged migration, API, worker and healthcheck binaries
against a disposable PostgreSQL 16 service without installing Go.

The standard-library harness requires two successful migration runs, a durable
checksum job with one injected retry, zero-exit SIGTERM shutdown, a fresh API
and worker pair that reads the unchanged result, and a second post-restart job.
It writes commit, archive digest, job results and exit codes to a bounded JSON
artifact without recording the database URL. Synthetic tests cover the empty
runtime environment, terminal-attempt validation, checksum validation and CI
dependency/toolchain contract.

In this workspace, 48 Python repository tests, Python bytecode compilation and
`git diff --check` passed. No local PostgreSQL service or Go SDK was available,
so no local database or `make verify` result is claimed; the main workflow is
the authoritative real-PostgreSQL and full Go acceptance gate.

## M5.9 candidate evidence summary — 2026-11-14

This increment started from remote `main` at `cf20c4e`; its
[CI run #69](https://github.com/w4llisz/small-chain-platform/actions/runs/43411660961)
passed all ten jobs, including the packaged PostgreSQL restart gate, and GitHub
showed no open pull request. The new final job consumes the four exact
candidate artifacts produced by its own run and queries the same run's job and
artifact metadata with read-only Actions permission.

The standard-library validator requires all ten upstream jobs to be successful,
strict attestation repository/SHA/run binding, unique unexpired artifact
identity, canonical smoke evidence, valid retry/restart/exit results and one
shared release archive SHA-256. The output records GitHub artifact IDs and ZIP
digests, downloaded payload hashes, stable review URLs and explicit passing
checks without creating a tag, signature, release or deployment.

Synthetic tests cover the valid summary, archive-digest divergence,
wrong-commit artifact metadata, a failed required job, non-canonical smoke
evidence and the workflow dependency/toolchain contract. All 54 Python
repository tests, Python bytecode compilation and `git diff --check` passed.
The new validator also assembled a real summary from CI #69's four freshly
downloaded artifacts and API metadata, agreeing on release archive SHA-256
`bcb87bc61d78d376636b7bde860f30e960089e04dc31f201ad90580944149cf2`.
No Go SDK was available locally, so `make verify` stopped at its explicit
`gofmt is required` precondition; the new main workflow remains authoritative
for the current commit's live artifact assembly and full Go verification.

## M5.10 reviewed aggregate evidence — 2026-11-15

This review started from a fresh clone of remote `main` at `9e37407`. GitHub
showed no open pull request, and [CI run #70](https://github.com/w4llisz/small-chain-platform/actions/runs/43584342944)
had completed all 11 jobs successfully on attempt 2. Attempt 1 encountered a
transient Docker Hub PostgreSQL blob error; its failed jobs were retried rather
than treating an infrastructure download failure as product evidence.

Artifact `14109634266` was downloaded through the authorized repository
account. The original ZIP matched GitHub's recorded
`sha256:ae890c76570069f9cda9ca1774af7f239a4315ff5de3f39c793ca3a773027e03`
digest and contained only a regular, unencrypted, non-symlink `summary.json`.
The offline verifier accepted the real artifact's canonical schema, expected
repository/SHA/run/version, fixed jobs and checks, four ordered unique artifact
identities and release archive digest agreement. The byte-identical JSON and
review limitations are preserved under `docs/releases/9e37407/`.

All 65 Python repository tests, Python bytecode compilation, the real artifact
review and `git diff --check` passed. The new negative cases cover ZIP digest
substitution, extra entries, symlinks, non-canonical JSON, candidate and
artifact substitution, repeated identity, a false check, schema expansion and
release archive digest disagreement. No Go SDK was available locally, so the
bounded `make verify` attempt stopped immediately at `gofmt is required`; the
new main workflow remains the authoritative full Go and real-stack gate.

This review proves integrity and internal binding for one historical summary.
It does not re-execute every indexed payload, provide a signature, authorize a
tag or release, or establish production readiness. Committing the review
advances `main`, so `9e37407` cannot be reused as the later immutable candidate.

## README transport-integrity repair — 2026-11-16

Fresh remote main was `5bf04a2`; its CI run #71 completed all 11 jobs
successfully and no PR was open. Direct inspection of Git blobs nevertheless
found a terminal truncation header and an inline omission marker committed in
README. The omission merged the summary-script row with the verification row
and removed operator/evidence navigation. Green runtime tests had not detected
this documentation corruption.

Restored the README bytes from parent `9e37407` and added the intended M5.10
verifier row. The new document-integrity tests first failed on the damaged
README, then passed after restoration. They scan README and docs Markdown for
transport truncation markers and require complete, existing review/operator
entry points in the repository map. Normal discussion of truncation and ordinary
ellipses remain allowed. This is a targeted regression guard, not a general
proof that all prose is complete or correct.

All 69 Python repository tests, bytecode compilation and `git diff --check`
passed. With Go 1.27.3, the 60-second `make verify` run passed formatting, vet,
race-enabled Go tests and Python tests, then hit its time limit during the
first static build. Build and process smoke are checked separately below.
No Go runtime, database schema or frontend code changed in this increment.
M5.11 remains planned; this repair takes priority over the next feature.

The separate 60-second `make smoke` completed successfully: all six static
binaries built, and the real-process harness passed retry, checksum,
idempotency, SIGTERM drain and forced cancellation. Together these runs cover
all `make verify` targets, without claiming that the initial timed run exited
successfully. PostgreSQL/Chromium/Compose checks remain the new commit's CI
gates. Before the branch update, the uploaded Git tree must match the local
index tree SHA so truncated display output cannot silently become committed
file content again.

## 2026-11-17 — M5.11 deterministic candidate review report

- Started from remote main `9c571821d7358df8cde893a7a32745e48754ed8f`;
  CI run `43853793554` was successful and there were no open pull requests.
- Added optional `--report` to the offline summary verifier. The Markdown is
  bounded to 16 KiB, binds the candidate and source hashes, cites all four input
  artifacts and distinguishes recorded CI claims from the offline review.
- Go 1.27.3 `timeout 60s make verify` passed formatting, vet, race tests and all
  75 Python tests, then reached its time budget during the first static build
  (exit 124). This is not recorded as a complete `make verify` pass.
- A separate `timeout 60s make smoke` completed all six static builds and the
  real-process retry/checksum/idempotency/SIGTERM drain/forced-cancel smoke.
- Six new report tests cover deterministic CLI bytes, every artifact citation,
  invalid evidence producing no report, existing-file/source-alias protection,
  the report size ceiling and reproduction of the preserved historical report.
- Downloaded original artifact `14109634266` again through the authorized
  account. Its ZIP SHA-256 matched the recorded GitHub digest
  `ae890c76570069f9cda9ca1774af7f239a4315ff5de3f39c793ca3a773027e03`.
  The canonical JSON matched `docs/releases/9e37407/summary.json` byte for byte;
  independent CLI runs produced identical Markdown. The generated historical
  view is retained as `docs/releases/9e37407/review.md`.
- No Go runtime, database or frontend behavior changed. PostgreSQL/Chromium/
  Compose checks were not run locally; the new commit's CI remains their gate.
  The historical report does not authorize a tag, release or production claim.

## 2026-11-18 — M5.12 current runtime architecture navigation

- Fresh remote main was `3534ca4bb442dc19b2e4422ec311e2b6b599c867`;
  its CI run `44070328527` was successful, with no open pull requests.
- Replaced the memory-only README overview with separate durable and memory
  execution diagrams. Added an observation-path diagram and source-link table
  to the architecture guide; corrected stale console/E2E and binary descriptions.
- Reviewed edges against the API storage switch, durable worker claim/heartbeat/
  outcome paths, Vite proxy, Compose startup/profile definitions, Prometheus
  targets, Grafana data source and Collector/exporter configuration.
- Go 1.27.3 `timeout 60s make verify` completed successfully: formatting, vet,
  race tests, all 75 Python tests, six static builds and real-process smoke.
  A separate document check resolved all 24 local links in README/architecture
  and confirmed balanced code fences; `git diff --check` passed.
- Documentation-only change: no database, frontend or runtime code changed.
  PostgreSQL, Chromium and Compose were not rerun locally. Mermaid source was
  reviewed but no browser visual rendering was performed. Current-commit CI
  remains the integration gate; previous green CI is not its result.

## 2026-11-19 — M5.13 quick-start HTTP contract audit

- Fresh main was `6e0363544afa06eed7169d95ae5331e0b2566668`; its latest
  CI run `44306716232` was successful. Open dependency PR #7 had successful
  CI `44306843295`; this increment leaves its branch and dependency changes intact.
- Confirmed that the default memory quick start incorrectly included job-list
  and event-history requests. Moved them to explicitly PostgreSQL-only setup;
  clarified asynchronous acceptance, key reuse, cancellation races and timeout.
- Expanded the existing child-process smoke (run for both graceful and forced
  shutdown configurations) to check metrics backend identity, 202 admission,
  200 replay, 409 conflict, both 501 error codes, cancellation/readback and a
  one-attempt failure with `context deadline exceeded`. Existing checksum,
  retry and shutdown assertions remain in place. HTTP calls and polling retain
  deadlines and child cleanup runs in `finally`.
- Go 1.27.3 `timeout 60s make verify` passed formatting/vet but timed out during
  race-test compilation (exit 124). Separate bounded `make test` passed every
  race test; `make smoke` completed all six static builds and the expanded
  real-process checks. All 75 Python unit tests and `git diff --check` passed.
  These are completed equivalent checks, not a claim that the initial command passed.
- Smoke uses the documented request bodies against a fresh binary on an
  ephemeral loopback port; it does not execute literal README shell snippets.
  PostgreSQL/Chromium/Compose were not run locally because their behavior was
  unchanged; the new main workflow remains the integration gate.

## 2026-11-20 — M5.14 pgx v5.13.0 integration review

- Fresh main `b24aef9a7a25d6a5457de63f7275c0d0213d22d7` had successful CI
  `44507601988`. PR #7 at `7727c34e6b5d4ddb2d32565d1b46900af4a7759c`
  changed only go.mod/go.sum. Its CI `44306843295` passed verify, PostgreSQL,
  web and E2E; main-only evidence/package jobs were skipped.
- Reviewed the tagged upstream changelog and actual Scan/native-pgxpool/TLS
  configuration paths. Retained PR #7's dependency commit as a merge parent,
  raised the tested pgx floor to v5.13.0 and updated the release review links.
  No application code, database migration or indirect dependency was changed.
- Restored the pinned Go 1.27.3 toolchain after workspace maintenance. The
  initial `timeout 60s make verify` passed formatting/vet, then timed out
  during race-test compilation (exit 124). Separate bounded `make test` passed
  all race tests; `make smoke` passed all six static builds and the complete
  real-process HTTP/shutdown smoke. All 75 Python tests passed.
- `go mod verify` passed. Integration-tag compilation passed for postgres,
  dbworker and httpapi using `go test -tags=integration -run '^$'`; this ran
  no database tests. Local PostgreSQL/Docker were unavailable. Real database
  and browser evidence comes from the reviewed PR CI, not that compile check;
  the combined main commit requires its own integration and packaging workflow.
- Dependency-review local links and `git diff --check` passed. Certificate
  rotation, malformed-server injection and production TLS were not exercised;
  their applicability/limits are recorded in `docs/dependencies/pgx-v5.13.0.md`.

## 2026-11-21 — M5.15 post-upgrade candidate closure

- Fresh main was `6e4962b7229253f2545a40beb88019c3bfc01506`; no open PR or
  repository AGENTS.md was found. CI #77 (`44718814246`, attempt 1) completed
  all 11 jobs successfully, including the main-only package and evidence chain.
- Downloaded original summary artifact `14621481562` and candidate artifact
  `14621421358`. Both offline verifiers passed with GitHub-provided ZIP digests
  and the exact repository/SHA/run expectations. Preserved extracted JSON is
  byte-identical. The attestation payload hash matches the summary, and all
  four indexed artifact identities/sizes/digests match live GitHub metadata.
  Two independent report renders were byte-identical.
- Go 1.27.3 `timeout 60s make verify` passed in full: formatting, vet, race
  tests, 75 Python tests, six static binaries and real-process HTTP/shutdown
  smoke. Bounded `go mod verify`, integration-tag compilation and integration
  vet passed. Compilation explicitly ran no database tests. Tracked source
  remained unchanged during these checks; the review folder was untracked.
- Recorded the nine candidate-gate dispositions and the remaining publication
  decision. Added a final-review procedure that keeps the review outside the
  immutable candidate tree; no repeated audit commit is required to release.
- No Go, SQL or frontend runtime behavior changed. PostgreSQL, Chromium and
  Compose were not run locally; those results are from CI #77 for the parent
  commit. The new documentation commit must have its own CI status and does
  not inherit that historical result. No tag, release or cloud resource was created.

## 2026-11-22 — M5.16 reject ignored API positional arguments

- Fresh main `b7dd1a7c44197849a5cd2728d57cc8829ead5624` had successful
  CI `44897123491`; no open PR or repository AGENTS.md was found.
- Confirmed that the API did not check leftover arguments after Go flag parsing.
  A stray positional word stops parsing, potentially hiding a later storage
  flag. The new real-process regression failed against the old binary with a
  three-second timeout instead of the required configuration-error exit.
- Added rejection immediately after parsing, before tracing, engine creation,
  database connection or listening. The error does not echo argument values.
  Worker rejection already existed and is covered by the same smoke checks.
- `timeout 60s make verify` passed completely with Go 1.27.3: formatting, vet,
  race tests, 75 Python tests, six static builds and the extended process smoke.
  The smoke checks nine invalid API/worker invocations and successful help for
  both binaries, with three-second subprocess deadlines and no inherited DSN.
  Existing real HTTP, retry, cancellation, timeout and shutdown checks passed.
- `git diff --check` passed. No SQL, frontend or durable scheduling code changed;
  local database/E2E tests were not run. New main CI provides the integration
  check for this commit; the parent's green result is not its result.

## 2026-11-23 — M5.17 retention validation before connection

- Fresh main `85a89b037528a29fdc8a2b8ad6d5cfee76b4e17a` had successful
  CI `45013989212`. No open PR or repository AGENTS.md was found.
- The old-binary regression failed: a negative cleanup interval with an empty
  DSN reported `DATABASE_URL is required` instead of the configuration error.
  Code review also found batch validation occurred only after opening the pool.
- PostgreSQL API mode now validates cleanup settings before tracing and DSN
  handling. The constructor and startup use one enabled-loop validator. Zero
  interval still disables cleanup and ignores batch; memory mode ignores both.
- Ten bounded process cases cover absent/malformed DSNs, negative interval,
  batch 0/1001 rejection, accepted batch boundaries 1/1000, and disabled cleanup.
  Both existing memory smoke runs now include otherwise-invalid retention
  settings and still pass their HTTP/task/shutdown checks. Every new process
  invocation has a three-second deadline and replaces inherited DATABASE_URL.
- Go 1.27.3 `timeout 60s make verify` passed formatting/vet, then timed out at
  race tests (exit 124). Separate bounded `make test` passed all race tests;
  `make smoke` passed six static builds and the extended process tests. All
  75 Python tests and `git diff --check` passed. These complete the equivalent
  checks; the initial combined command did not pass.
- Integration-tag compilation passed for postgres/dbworker/httpapi with
  `-run '^$'`; no database tests ran locally. SQL and cleanup execution behavior
  were unchanged. Real PostgreSQL/E2E validation remains the new main CI gate.

## 2026-11-24 — M5.18 positional diagnostic privacy

- Fresh main `16854bcac50c975971f023d51670eeae35721aff` had successful
  CI `45157201074`. No open PR or tracked AGENTS.md was found.
- The new process regression failed against the old worker binary because its
  positional-argument error echoed a synthetic credential marker. The API
  already used a fixed message; the worker now uses that same message.
- Six real-process cases cover both commands with a connection-string-like
  argument, `--` leftovers, and a trace flag hidden after a positional word.
  Each invocation has a three-second timeout and replaces DATABASE_URL. Tests
  require exit 1, no marker in stdout/stderr, and the exact JSON exit event and
  error. No real credential or database connection is used.
- Go 1.27.3 `timeout 60s make verify` passed (exit 0): formatting, vet, race
  tests, Python tests, all six static builds and process smoke, including the
  new privacy cases. `git diff --check` passed.
- No SQL or frontend behavior changed; PostgreSQL integration and browser E2E
  were not run locally. The new commit's full CI remains the remote gate.
- This fixes only positional-argument rejection. Flag parser and connection
  diagnostics have not been certified free of supplied values.

## 2026-11-25 — M5.19 flag parser diagnostic privacy

- Fresh main `d32a78a40f5d5a9f4261e43fe1b54dadd36a7712` had successful
  CI `45380364594`; no open PR or repository AGENTS.md was found.
- The new real-binary regression failed against the original API: an invalid
  integer value was echoed to output with the synthetic private marker.
- API now uses a local ContinueOnError FlagSet. Both commands suppress parser
  output and replace parse errors, avoiding both direct stderr and error-log
  echo paths. Help is rendered after restoring output and still exits 0.
  API parse failure now exits 1 instead of 2, documented in the runbook.
- Eight process error cases cover integer/float values, unknown names, and a
  missing value after a parsed sensitive-looking string. Four help cases cover
  -h/-help after that string. Each invocation has a three-second deadline;
  assertions check stdout/stderr, exit status and structured error events.
- First make verify failed because the worker unit test expected the previous
  raw unknown-flag message. Updated that expectation to the fixed contract.
  The subsequent `timeout 60s make verify` passed: formatting, vet, race tests,
  all 75 Python tests, six static builds and complete process smoke.
- No SQL/frontend behavior changed. PostgreSQL integration and browser E2E
  were not run locally; the new commit's CI provides those remote gates.
  Connection and other post-parse errors remain outside this privacy guarantee.

## 2026-11-26 — M5.20 PostgreSQL startup connection diagnostics

- Fresh main `cdcad64b90c8b5808650b0dfa723fb3df0a1576c` passed CI
  `45616580783`. Open dependency PR #8 (setup-go) also had successful CI;
  it is outside this runtime fix. No repository AGENTS.md was found.
- A new package regression failed on the old Open implementation: pgx's
  connection error echoed a synthetic user/database marker. A nonexistent
  Unix socket in a private temporary directory avoids real databases/network.
- Only the initial Ping failure is sanitized. Pool cleanup is unchanged;
  cancellation/deadline errors preserve errors.Is identity using safe sentinels,
  while ordinary failures return a fixed connectivity/credentials hint.
- Package tests cover connection failure and both context identities. Two
  three-second process regressions exercise API/worker startup, checking exit 1,
  exact structured error events and absence of the marker in stdout/stderr.
- `timeout 60s make verify` passed: formatting, vet, race tests, 75 Python tests,
  six static builds and complete process smoke. `git diff --check` passed.
- Integration-tag compilation of postgres/dbworker/httpapi passed with
  `-run '^$'` (no database tests ran). SQL, schema and scheduling are unchanged;
  real PostgreSQL and E2E remain the new commit's remote CI gates.
- Runtime queries/readiness, pool construction, migration and tracing errors
  remain outside this scoped privacy claim. No real credentials were used.

## 2026-11-27 — M5.21 tracing endpoint prevalidation

- Fresh main `0a6faf96efad67ea3e4fb1d8f79b4b88302ec1af` passed CI
  `45805805587`. Dependency PR #8 remains open with successful CI `45616726418`;
  no repository AGENTS.md was found.
- Before the fix, a malformed synthetic URL was printed by the SDK to stderr
  and New still returned a provider. The regression failed on that acceptance.
  Inspection of pinned otlptracehttp v1.47.0 WithEndpointURL confirmed it logs
  url.Parse failures and retains its previous endpoint configuration.
- Validate the supplied endpoint before invoking the SDK: HTTP(S), absolute,
  nonempty hostname, valid URL syntax; return a fixed diagnostic on failure.
  Empty endpoints retain the existing no-op path. No export limits changed.
- Five invalid and three valid construction cases plus the existing disabled
  test pass. Eight real API/worker process cases check exit 1, exact JSON exit
  errors and no synthetic marker in stdout/stderr, each with a 3-second limit.
  No spans are created in the construction tests and no collector is contacted.
- `timeout 60s make verify` passed: formatting, vet, race tests, all 75 Python
  tests, six static builds and full process smoke. `git diff --check` passed.
- Real PostgreSQL, browser E2E and Collector integration were not run locally;
  the new CI remains their gate. URL acceptance is not a connectivity test or
  a general redaction guarantee for environment settings/runtime export errors.

## 2026-11-28 — M5.22 setup-go v7.1.0 integration

- Fresh main `957f9f2e267b49d3a001f2a04c84d2273d6ee8ad` passed CI
  `45984482309`. No repository AGENTS.md was found.
- PR #8 at `57f4a9a8fc20f7f4d4e191f1f14c4a6b85f5788a` changes five
  setup-go pins only. Upstream v7.1.0 tag resolves to the exact new commit;
  inspected action.yml still supports canonical version-file/cache inputs.
  Review scope and source links are in dependencies/setup-go-v7.1.0.md.
- PR run `45616726418` passed verify, postgres, web and e2e. Seven main-only
  jobs were skipped; these require the resulting merge's own CI.
- Merged without conflicts, retaining the original Dependabot commit as a
  second parent. Exact text comparison verified only five pin/comment changes
  in the workflow. .go-version, Dockerfile, go.mod and go.sum are unchanged.
- `timeout 60s make verify` passed formatting/vet but timed out during race
  tests after dependency downloads (exit 124). Bounded split checks then
  passed: make test (all race tests), make test-scripts smoke (75 Python tests,
  six static builds and full process smoke). These complete equivalent checks;
  the initial combined command did not pass. git diff --check passed.
- No local GitHub Actions execution, real database integration or browser E2E
  was attempted for this workflow-only update. PR evidence is historical;
  merged-main action execution and main-only gates remain pending CI.

## 2026-11-29 — M5.23 active Go toolchain gate

- Fresh main e5995bb6b0e2899ffdff85e274dd27799dda801f has no open PRs.
  All 11 jobs of CI 46136589713 succeeded. The verify job log confirms the
  reviewed setup-go SHA and actual Go 1.27.3; see dependencies/setup-go-v7.1.0.md.
- Five setup-go jobs now check actual `go env GOVERSION` against .go-version
  immediately after installation. A real local Go 1.27.3 check passed.
  Three subprocess tests cover exact match from another working directory,
  mismatch rejection and propagation of a failing Go command's exit status.
- Initial `timeout 60 make verify` reached its time limit during static builds
  after dependency downloads; its race tests and 78 Python tests had passed.
  A second bounded run with cached dependencies passed the complete make verify:
  formatting, vet, race tests, 78 Python tests, six static builds and process smoke.
- Shell syntax, placement after all five setup-go steps and git diff --check
  passed. GitHub Actions itself was not executed locally. Real PostgreSQL,
  browser E2E and Collector integration remain remote CI checks for this commit;
  the earlier merge's successful run is not evidence for the new guard's CI run.

## 2026-11-30 — M5.24 tracing sample-ratio boundary

- Fresh main f507579416242abbf2d28f856ea8965b897498e3 passed all 11 jobs
  of CI 46252013991. No open PRs or repository AGENTS.md were found.
- Before the fix, TestSampleRatioBoundaries/nan failed: New accepted NaN and
  returned no error. The new predicate negates the valid (0,1] range, so
  unordered NaN comparisons cannot bypass validation. Existing diagnostics
  and the empty-endpoint no-op path are preserved.
- Nine table cases cover NaN, both infinities, negative/zero/above-one values,
  smallest positive float, a fraction and one. Six disabled-mode inputs remain
  usable non-recording providers. Enabled construction cases create no spans
  and do not contact a Collector.
- Twelve real API/worker process cases check invalid ratios exit 1 with the
  exact structured diagnostic and no stderr, each under a three-second limit.
- `timeout 60 make verify` passed: formatting, vet, race tests, 78 Python tests,
  six static builds and the full process smoke including the new cases.
  `git diff --check` passed. No local PostgreSQL, browser E2E or Collector
  integration was run; these remain distinct remote CI gates.

## 2026-12-01 — M5.25 deterministic sampling/export evidence

- Fresh main e44e83ce101f2c2b52e17255fb3c027c45d9be01 passed all 11 jobs
  of CI 46405023401. No open PRs or repository AGENTS.md were found.
- Extracted the existing enabled-provider construction into a private helper
  shared by production and tests. Public validation, OTLP exporter creation,
  sampler policy, batch/queue limits and shutdown budgets remain unchanged.
- Five in-memory-export cases pass with the race detector: ratio-one root,
  local/remote unsampled parents at ratio one, and local/remote sampled parents
  at the smallest positive root ratio. Remote cases use actual W3C extraction.
  Checks inspect recording/sample flags, exact export count and parent/trace
  identity after a three-second-budget ForceFlush; no sleeps or Collector.
- Mutation check: temporarily removing ParentBased caused all four parent cases
  to fail (exit 1). Restored the production strategy before full verification.
  This is regression sensitivity evidence, not a newly discovered runtime bug.
- `timeout 60 make verify` passed formatting, vet, race tests, all 78 Python
  tests, six static builds and process smoke. `git diff --check` passed.
- No real PostgreSQL, browser E2E or Collector integration was run locally.
  The tests prove provider sampling and batch delivery to memory, not OTLP
  network delivery, empirical sampling rates or production trace availability.

## 2026-12-02 — M5.26 tracing shutdown evidence

- Fresh main 86e097653acaabb9948b36913dc475f5f877cbe5 passed all 11 jobs
  of CI 46624966751. No open PRs or repository AGENTS.md were found.
- The production enabled-provider constructor is exercised with a channel-gated
  in-memory exporter: the first batch is blocked, an extra ended span is queued,
  then Shutdown must complete under a three-second caller budget after release.
  All 65 unique names must arrive in order before exporter closure. No sleeps,
  ForceFlush, Collector or global telemetry state are used.
- The non-fatal wrapper is tested independently with success/failure callbacks:
  bounded deadline, context cancellation after return, exactly one structured
  WARN on failure, silence on success, and a nil-provider no-op.
- Targeted shutdown race tests and `timeout 60 make verify` passed. The latter
  includes formatting, vet, all race tests, 78 Python tests, six static builds
  and the full process smoke. `git diff --check` passed.
- Runtime code is unchanged. This evidence covers successful queue drainage and
  the warning-only wrapper, not successful delivery after timeout, OTLP network
  delivery or a real Collector. PostgreSQL, browser E2E and Collector integration
  were not run locally and remain distinct remote CI gates.

## 2026-12-03 — M5.27 shutdown cancellation boundary

- Fresh main d37b175ac011712cfc67e7fab7f2f39956d75d68 passed all 11 jobs
  of CI 46862767634. No open PRs or repository AGENTS.md were found.
- Reviewed the pinned OpenTelemetry SDK v1.47.0 batch processor: Shutdown's
  caller context bounds waiting, while an in-flight export has an independent
  export timeout. Corrected the roadmap's planned propagation assumption and
  the Provider.Shutdown comment; no runtime policy was changed.
- A race-tested controlled exporter starts a full batch, waits for its export
  context, and gates completion until the test observes the canceled Shutdown
  return. The test asserts context.Canceled for the caller, DeadlineExceeded
  for export and the canceled context reaching later exporter cleanup. Channel
  synchronization avoids pre-cancel startup races; a five-second outer budget
  bounds the case. No Collector, network calls or sleeps are used.
- Initial `timeout 60 make verify` passed formatting/vet but timed out during
  race tests after dependency downloads (exit 124). Split checks each bounded
  to 60 seconds then passed: make test (all race tests), make test-scripts smoke
  (78 Python tests, six static builds, full process smoke). Together these
  complete the equivalent checks; the initial combined run did not pass.
- git diff --check passed. Real PostgreSQL, browser E2E and Collector integration
  were not run locally. Canceled Shutdown is neither successful delivery nor
  proof that background cleanup has already finished; this test does not assert
  behavior of exporters that ignore their context in production.

## 2026-12-04 — M5.28 bounded trace queue overload

- Fresh main d11c94226ba6ebb613883351c2d4bbc42aff80a2 passed all 11 jobs
  of CI 47091745359. No open PRs or repository AGENTS.md were found.
- A synctest bubble exercises the production enabled-provider constructor with
  the existing gated exporter. After 64 spans enter the blocked export, the
  producer fills the 256-span queue and ends 64 overflow spans. It must finish
  before exporter release without advancing fake time. Shutdown then exports
  exactly the first 320 names in order and closes the exporter. No sleeps,
  global telemetry configuration, Collector or network calls are used.
- Targeted race test passed. Temporarily adding WithBlocking made it fail with
  the explicit saturated-queue producer assertion (exit 1); the original
  production file was restored byte-for-byte and the targeted race test passed
  again. This demonstrates regression sensitivity, not a new runtime defect.
- `timeout 60 make verify` passed formatting, vet, all race tests and 78 Python
  tests, then reached its time limit during the first static build (exit 124).
  `timeout 60 make smoke` then passed all six static builds and the full process
  smoke. These split checks complete the equivalent verification; the initial
  combined command did not pass. `git diff --check` passed.
- Runtime policy is unchanged. Architecture documentation now distinguishes
  the 256 queued spans from the additional in-flight batch of at most 64. The
  fixture proves nonblocking span completion and drop behavior, not HTTP/job
  throughput, total process memory bounds or OTLP network delivery. Real
  PostgreSQL, browser E2E and Collector integration were not run locally.

## 2026-12-05 — M5.29 HTTP isolation from trace overload

- Fresh main f7f373dcd7e5542610812c33296da205353ae588 passed all 11 jobs
  of CI 47313955564. No open PRs or repository AGENTS.md were found.
- The new handler-level synctest uses the production provider constructor,
  gated exporter, real HTTP handler and real memory checksum engine. With a
  blocked 64-span export and all 256 queue slots occupied, three requests must
  finish before exporter release without advancing fake time: 202 acceptance,
  200 same-ID replay with its replay header, and 409 for changed payload.
  GET must observe the original checksum succeeded in one attempt. Shutdown
  exports exactly the 320 filler spans, excluding the dropped admission spans.
- Targeted race test passed. Temporarily enabling WithBlocking produced the
  expected handler-blocked assertion (exit 1); tracing.go was restored
  byte-for-byte before full verification. No runtime policy changed.
- `timeout 60 make verify` passed formatting, vet, all race tests, 78 Python
  tests, six static builds and full real-process smoke. git diff --check passed.
- This checks ServeHTTP completion including deferred span.End, not just
  ResponseRecorder status writes. No listening HTTP server, real PostgreSQL,
  browser E2E or Collector was used for the new fixture. It is isolation
  evidence, not network delivery, production latency or throughput measurement.

## 2026-12-06 — M5.30 HTTP drain boundary and trace classification

- Fresh main bd44ba81f9128da720bb681c673d7c6e1ab12e47 passed all 11 jobs
  of CI 47511005326. No open PRs or repository AGENTS.md were found.
- A channel-gated memory executor keeps an accepted job running while repeated
  API StopAdmission calls close admission. New keys, same-key replays and
  conflicting payloads must all return 503 with error code draining and no
  success/replay headers. GET preserves the exact running snapshot; readiness
  becomes 503 while liveness remains 200. After release, the accepted job
  finishes once with the expected checksum and remains readable.
- The targeted race regression failed on the old handler (exit 1): all three
  rejection spans lacked small_chain.admission.outcome. The early return now
  records draining, matching the existing backend-error classification. Tests
  inspect the three exported spans for outcome/status and absence of job IDs.
- `timeout 60 make verify` passed formatting, vet, all race tests including the
  new regression, 78 Python tests, six static builds and full process smoke.
  git diff --check passed.
- The new test uses a synchronous in-memory exporter and bounded channel/context
  waits, not sleeps or a Collector. No local PostgreSQL, browser E2E or OTLP
  network test ran. This proves the memory-handler drain boundary and shared
  rejection classification, not a concurrent PostgreSQL commit or socket-level
  connection draining. HTTP replay rejection during drain remains intentional;
  direct memory-engine replay has a different boundary.

## 2026-12-07 — M5.31 decode rejection trace classification

- Fresh main e8edfc0a90b09aa0b37c24bdeec67ab6d3a973c2 passed all 11 jobs
  of CI 47639422100. No open PRs or repository AGENTS.md were found.
- Eight handler table cases inspect HTTP error code/status and the exported
  admission outcome/status: oversized first JSON value, oversized trailing
  whitespace, malformed JSON, unknown field, second JSON value, trailing
  garbage, missing idempotency key and invalid task spec. Rejection spans must
  omit job/replay attributes and private input markers; a corrected request
  using the rejected key must be newly accepted rather than replayed.
- Before the fix, the two oversized cases failed (exit 1): HTTP 413 reported
  body_too_large while tracing reported invalid_json. The other six passed.
  decodeError now owns both response and trace classification. HTTP status,
  messages, body limit and backend behavior are unchanged.
- `timeout 60 make verify` passed formatting, vet, all race tests including
  these cases, 78 Python tests, six static builds and full process smoke.
  git diff --check passed.
- The new cases use the real memory handler and synchronous in-memory trace
  exporter. No real PostgreSQL, browser E2E or Collector was run locally.
  The tests prove classification and rejection/key reuse, not OTLP delivery,
  socket behavior or production workload performance.

## 2026-12-08 — M5.32 exact HTTP body boundaries

- Fresh main b0095cd7a02853e6cbe4c47fb9afacc6dbcc4ce6 passed all 11 jobs
  of [CI 47796942145](https://github.com/w4llisz/small-chain-platform/actions/runs/47796942145).
  No open PRs or applicable AGENTS.md were found.
- TestAdmissionBodyBoundaries adds 16 real TCP/HTTP/1.1 cases. The server
  verifies Content-Length versus chunked framing. Leading/trailing whitespace
  brings valid JSON to 16,383, 16,384 or 16,385 bytes: the first two accept,
  the last returns 413 body_too_large. Separate multibyte UTF-8 payloads of
  4,096/4,097 bytes verify acceptance versus 400 invalid_request while the
  complete HTTP body stays below its own limit. Each request has a two-second
  context deadline; no polling or sleeps are used.
- Rejected requests can submit corrected input under the same key. Accepted
  requests replay with the same Location after whitespace removal, proving
  normalization is distinct from wire representation.
- Targeted race tests passed. Temporarily reducing the HTTP limit by one byte
  failed the four 16,384-byte cases; increasing it by one failed the four
  16,385-byte cases (both commands exited 1). The original limit was restored
  before full validation; no production code changed.
- On Linux amd64 / Go 1.27.3, `timeout 60 make verify` completed successfully:
  formatting, vet, all race tests, 78 Python tests, six static binaries and
  full real-process smoke. `git diff --check` passed.
- These tests use the memory backend over loopback HTTP. No local PostgreSQL,
  browser E2E, Collector, proxy or HTTP/2 verification ran. Those untested
  boundaries are not implied by this result; the existing CI gates will run
  against the new commit. No throughput or latency claim is made.

## 2026-12-09 — M5.33 interrupted request bodies

- Fresh main 17f97a558656054ef810cdfd88fa0177eb69f719 passed all 11 jobs
  of [CI 48038981685](https://github.com/w4llisz/small-chain-platform/actions/runs/48038981685).
  No open PRs or applicable AGENTS.md were found.
- Six injected-reader cases cover incomplete JSON, complete JSON and trailing
  whitespace, returning a private synthetic error either with the last bytes
  or on the next Read. Two real TCP tests advertise a larger Content-Length
  than the sent incomplete/complete JSON and half-close the write side.
  Dial/read/write operations have bounded deadlines, without sleeps.
- All eight targeted race cases passed: 400 invalid_json, zero backend Submit
  calls, no success headers, and corrected same-key submission accepted as new.
  Injected bodies are closed, and private read-error text is not returned.
- Temporarily removing the second Decode/end-of-body check (and its unused io
  import) produced five behavioral failures: four complete-JSON reader cases
  and the complete-JSON truncated TCP case returned 202. The original code was
  restored before full verification. An initial mutation attempt failed to
  compile due to the unused import and is not counted as behavioral evidence.
- The new tests use the memory backend and shared HTTP admission boundary.
  No local PostgreSQL, browser E2E or Collector was exercised. A half-closed TCP
  connection can still receive a response; this does not imply a fully
  disconnected client receives one, or that already-committed work is undone.
  No production behavior, error classification or performance claim changed.
- Linux amd64 / Go 1.27.3: `timeout 60 make verify` completed successfully,
  including formatting, vet, all race tests, 78 Python tests, six static builds
  and real-process smoke. `git diff --check` passed. New-commit CI is checked
  after publication; the baseline CI above is not its result.

## 2026-12-10 — M5.34 pre-admission request context

- Fresh main 0301fcca6600fc6e1ae9991c7a65289b1f4c57c7 passed all 11 jobs
  of CI 48281462114. No applicable AGENTS.md was found. Open dependency PRs
  #9 through #14 were reviewed for overlap and check results; no dependency
  changes are included here. PR #10 has an independent known verify failure:
  job 148305563719 logs show the toolchain consistency test comparing Docker
  1.27.4 against 1.27.3. Its coordinated upgrade remains the next task.
- Before the fix, three targeted race cases returned 202 and called Submit:
  an already-canceled context, a past deadline, and a reader canceling context
  when the second Decode reaches EOF. No sleeps are needed. The memory adapter
  discards context; source review of PostgreSQL Submit shows it passes context
  to BeginTx and SQL operations. No live database cancellation result is claimed.
- The shared HTTP handler now checks context after full body validation and
  before Submit. Tests require 408 request_canceled/request_timeout, matching
  trace status/outcome, no job identity or success headers, zero backend calls,
  and fresh acceptance when retrying the rejected key with a live context.
  A fourth case cancels after successful Submit and preserves 202 and same-job
  replay, avoiding a false assertion that cancellation undoes committed work.
- The first full verification caught the new test inheriting the environment's
  1% sampling ratio (no recorded spans). The fixture now explicitly uses
  AlwaysSample with its synchronous in-memory exporter; runtime sampling is
  unchanged. No PostgreSQL integration, browser E2E or Collector ran locally.
- The checkpoint cannot close the race between checking context and admission.
  A disconnected client may receive no response; cancellation during commit
  can leave acceptance uncertain. Retrying the same idempotency key remains
  necessary. This change does not alter direct engine semantics or classify
  errors returned after a backend Submit has started.
- After fixing the fixture, `timeout 60 make verify` passed on Linux amd64 /
  Go 1.27.3: formatting, vet, all race tests, 78 Python tests, six static builds
  and full real-process smoke. `git diff --check` passed. New-commit CI is
  inspected after publication; baseline CI is not evidence for the new commit.

## 2026-12-11 — M5.35 coordinated Go toolchain update

- Fresh main f3103a2b0fcdb1438501edb1984df49c60d8f514 passed all 11 jobs
  of CI 48531175227. No applicable AGENTS.md was found. Open PRs #9–#14
  were inspected; this increment integrates only #10, retaining original
  commit 2aabd41d2c20499cb57f187673d9f6d8ac7d8e52 as a merge parent.
- Applying its Docker-only update reproduced the known consistency failure:
  test_build_toolchain_has_one_exact_version compared 1.27.4 with 1.27.3.
  Docker and .go-version now select 1.27.4 together. README, current candidate
  release notes and fresh-clone checklist commands match. go.mod keeps the
  1.27.0 language baseline; historical measurements/reviews are not rewritten.
- Two release-bundle test fixtures now derive their version from .go-version.
  A new negative test rejects mismatched embedded binary toolchain metadata,
  preserving strict verification instead of weakening the consistency gate.
- Downloaded and ran Go 1.27.4 locally; check-toolchain.sh verified it. The first
  `timeout 60 make verify` passed formatting, vet, all race tests and 78 Python
  tests, then timed out during static builds (exit 124). A separate bounded
  `make smoke` completed all six static builds and the full process smoke.
  After adding the negative case, all 79 Python tests passed. Formatting was
  also checked with gofmt from the 1.27.4 toolchain, and go version -m confirmed
  all six built binaries embed go1.27.4. git diff --check passed.
- No local Docker build, PostgreSQL service, browser E2E or Collector was run.
  These and main-only packaged-artifact gates must run on the merged commit;
  the prior PR's postgres/E2E/web successes are not merged-commit evidence.
  No release tag or cloud resource was created.

## 2026-12-12 — M5.36 bounded artifact download retry

- Fresh main bf10040a3436ae737e49d0fa69f7ca88b397ab96, recent commits,
  README, roadmap, architecture and open PRs #9/#11–#14 were inspected.
  No applicable AGENTS.md was found; dependency PRs were left unchanged.
- CI 48768646740 passed verify, postgres, web, E2E, incident, measurement,
  candidate-attestation and release-bundle. Job 149929955655 failed at
  "Download the verified candidate archive": gh run download reached the
  60-second deadline and exited 124. Packaged execution never started;
  packaged-postgres-smoke and candidate-evidence-summary were skipped.
  Logs do not establish the underlying network/service cause.
- All six artifact downloads now use two 25-second attempts, retaining the
  outer 60-second deadline, exact run/repository/name and downstream checks.
  Failed attempts are cleaned before retry; only success publishes the
  destination. An existing destination is rejected without modification.
- Six helper tests cover successful download, timeout/nonzero retry with
  partial extraction, exhaustion, existing-directory preservation, workflow
  wiring and a real fake-gh child process that fails then succeeds.
  All 85 Python tests passed.
- Actual Go 1.27.4 passed check-toolchain.sh, formatting, vet and all race
  tests. timeout 60 make verify reached static build before exit 124;
  separate timeout 60 make smoke passed all six builds and process smoke.
  git diff --check passed.
- Live GitHub artifact transport, PostgreSQL, browser E2E and container gates
  were not rerun locally. The new main CI must confirm them; local retry
  tests do not prove the external service has recovered.

## 2026-12-13 — M5.37 setup-node v7.2.0 integration

- Fresh main 28d4636d894aa498af09e25e97e2772a9139f669 passed all eleven
  jobs of CI 48964139572, including both packaged-runtime gates and the
  aggregate evidence summary. This closes the previous download failure.
- Read current README, roadmap, architecture, recent commits and open PRs
  #9/#11–#14; no applicable AGENTS.md was found. Only #9 is integrated,
  retaining a269f6756200b913db0bf6b79bfe4c3d5282162b as a merge parent.
- Verified upstream v7.2.0 tag, action inputs and source changes. Workflow
  diff is exactly two action pins; Node 24.19.0 and cache/permission inputs
  remain unchanged. See dependencies/setup-node-v7.2.0.md.
- PR CI 48304589925 passed verify/postgres/web/e2e; main-only jobs were skipped.
  These older results are not validation of the resulting merge.
- Local timeout 60 make web-verify passed npm ci, 32 tests, TypeScript checking
  and Vite production build using Node 24.24.0 and npm 11.21.3. This local
  runtime differs from the exact Node 24.19.0 selected in CI.
- Actual Go 1.27.4 passed check-toolchain.sh. Initial timeout 60 make verify
  passed formatting, vet, race tests and 85 Python tests, then timed out
  during static build (124). A second bounded make verify completed fully,
  including all six binary builds and real-process smoke. git diff --check passed.
- No local PostgreSQL, Chromium E2E or Docker execution was performed. The
  setup-node action itself runs only in GitHub Actions; merged-head CI must
  validate installation plus downstream gates. No release/tag was created.

## 2026-12-14 — M5.38 OpenTelemetry 1.48.0 integration

- Fresh main 0e1d53f847013ca2fab28c2d50ae45045926a546 passed all eleven
  jobs of CI [49098038158](https://github.com/w4llisz/small-chain-platform/actions/runs/49098038158).
  This closes the setup-node integration follow-up.
- Read current README, roadmap, architecture, recent commits and open PRs
  #11–#14; no applicable AGENTS.md was found. Integrated #11 with original
  a7a54cce9c6a07ee0593ff0c9d2b172bbc84c4bb retained as a merge parent.
- Reviewed upstream release notes and the exporter module requirements;
  see dependencies/opentelemetry-v1.48.0.md. Companion API/SDK modules move
  together to 1.48.0. Go floor 1.27.0 and toolchain 1.27.4 are unchanged.
- Added a real local HTTP 503 exporter regression: the production constructor
  sends one POST to /v1/traces and ForceFlush returns an export error.
  This checks the configured no-retry boundary without a Collector or sleeps.
- Actual Go 1.27.4 passed check-toolchain.sh. timeout 60 make verify passed
  formatting, vet, all Go race tests (including the new regression) and 85
  Python tests, then reached the static build time limit (exit 124).
  Separate timeout 60 make smoke completed all six builds and process smoke
  successfully (exit 0). Together these complete the verify target's checks.
- Bounded go mod tidy -diff, go mod verify and go list -m all passed;
  module files require no further changes. git diff --check passed.
- PR CI [48304618398](https://github.com/w4llisz/small-chain-platform/actions/runs/48304618398)
  passed verify/postgres/web/e2e on its original head, with main-only jobs
  skipped. Those results are not validation of the integrated commit.
- No local PostgreSQL, Chromium E2E, Docker or Collector interoperability
  run was performed. Merged-head CI must validate the integration and
  packaged-runtime gates. No performance claim, release or tag was made.

## 2026-12-15 — M5.39 OTLP HTTP success-path contract

- Fresh main d0963af7dc89f01153da0e22b9fec1c684b77f22 passed all eleven
  jobs in CI [49262015325](https://github.com/w4llisz/small-chain-platform/actions/runs/49262015325),
  including database, E2E and both packaged-runtime gates.
- Read current README, architecture, roadmap, recent commits and PR state;
  no applicable AGENTS.md or open PR was found. PRs #12–#14 are closed without
  separate merges; their API/trace/SDK 1.48.0 requirements are already in main.
- Added a real local HTTP receiver that decodes OTLP Protobuf after production
  Provider.Shutdown. It checks one span, service.name, instrumentation scope,
  trace/span IDs, custom path, POST and content type. Conflicting generic and
  trace-specific environment endpoints must receive no requests.
- Go 1.27.4 was obtained and used. Initial dependency/cold-build attempts hit
  their 60-second limits; the focused telemetry race test then passed, and a
  second timeout 60 make verify completed successfully, including formatting,
  vet, all race tests, 85 Python tests, six binary builds and process smoke.
  Separate bounded make smoke also passed. go mod tidy -diff and go mod verify
  passed; protobuf dependencies only move from indirect to direct test imports,
  without any selected version change. git diff --check passed.
- No local PostgreSQL, browser E2E, Docker, TLS or real Collector check was
  performed. The local receiver proves wire identity and endpoint routing,
  not delivery through a Collector pipeline. New-commit CI remains distinct
  from the previous commit's successful run. No tag or release was created.

## 2026-12-16 — M5.40 stalled OTLP HTTP transport

- Fresh main deae04b60c3cc9d8c547e0c1572194f04128a641 passed all eleven
  jobs of [CI 49521080725](https://github.com/w4llisz/small-chain-platform/actions/runs/49521080725).
  Reviewed README, roadmap, architecture, recent commits and open PRs;
  there were no open PRs or applicable AGENTS.md files.
- Added real HTTP stalled-response coverage through the production constructor.
  After consuming the body, the receiver withholds headers. Export timeout and
  explicit ForceFlush cancellation must fail before an independent watchdog,
  disconnect the transport without retry, and permit a successful next batch.
- The initial assertion incorrectly required DeadlineExceeded for export timeout.
  A real run returned the SDK's processor timeout cause instead. Both processor
  and HTTP exporter have the same budget, so the test now checks failure and
  independent watchdog/transport cleanup without depending on a private sentinel
  or error string. Explicit cancellation still requires context.Canceled.
- Go 1.27.4: initial download/cold compilation checks hit 60-second limits.
  After correcting the assertion, timeout 60 make verify passed in full:
  formatting, vet, all race tests, 85 Python tests, six builds and process smoke.
  The focused stalled-response race test also passed three consecutive runs.
  Separate make smoke, go mod verify and git diff --check passed.
- Runtime code, dependencies and timeout budgets are unchanged. Local checks do
  not establish PostgreSQL, browser E2E, TLS or Collector interoperability;
  those integration gates remain the new commit's CI responsibility. Business
  isolation is covered by existing handler/queue tests, not inferred solely
  from a disconnected HTTP export. No release/tag was created.

## 2026-12-17 — M5.41 Go 1.27.5 toolchain consistency

- Fresh main 2555c71decf3eb1e35c3e227f8f9ec5176d4feb0 passed all eleven
  jobs of [CI 49774076013](https://github.com/w4llisz/small-chain-platform/actions/runs/49774076013).
  Read current README, architecture, roadmap, recent commits and open PRs
  #15/#16; no applicable AGENTS.md was found.
- Prioritized the actual failure in PR #15 over the planned OTLP response test.
  [CI 49799388719](https://github.com/w4llisz/small-chain-platform/actions/runs/49799388719)
  failed test_build_toolchain_has_one_exact_version: Docker selected 1.27.5
  while .go-version still selected 1.27.4. Its Go tests, postgres and E2E passed;
  this was an inconsistent upgrade, not evidence of a Go runtime regression.
- Integrated original PR commit 1fc942ccb43178f9f82bcffccde0b91c0dcb1fb6
  as a merge parent. Aligned .go-version, Docker and current setup/release
  documentation to 1.27.5. All five CI setup steps already use .go-version.
  go.mod keeps the 1.27.0 language floor; historical evidence is unchanged.
- Actual Go 1.27.5 passed check-toolchain.sh. Initial timeout 60 make verify
  passed format/vet and reached race compilation before timeout (124).
  A second bounded make verify passed completely: all race tests, 85 Python
  tests including the previously failing contract, six builds and process smoke.
  Separate bounded make smoke and git diff --check also passed.
- No local Docker, PostgreSQL or Chromium execution was performed; the new
  merged-head CI must verify those integration and package gates. PR #16's
  OTLP protobuf upgrade remains separate. The partial-success response test
  remains planned, and this increment makes no new telemetry behavior claim.
  No tag or release was created.

## 2026-12-18 — M5.42 OTLP partial-success responses

- Fresh main cb2ba093f9b9ea53d7a41f5bf2875f85e08f3b68 passed all eleven
  jobs of [CI 50031589203](https://github.com/w4llisz/small-chain-platform/actions/runs/50031589203).
  Reviewed README, roadmap, architecture, recent commits and the open PR #16;
  its [CI 49799402462](https://github.com/w4llisz/small-chain-platform/actions/runs/49799402462)
  succeeded. No applicable AGENTS.md was found. The dependency update remains
  separate from this increment.
- Added eight real local HTTP cases using the production telemetry constructor:
  Protobuf and JSON responses each cover empty partial success, rejected spans,
  rejected spans with a message and warning-only partial success. The selected
  SDK returns a ForceFlush error for either a nonzero rejection count or a
  nonempty diagnostic, including zero rejected spans with a warning. Empty
  partial success succeeds. Assertions require one request without retry and
  a successful next batch containing only its new span, followed by shutdown.
- Focused Go 1.27.5 race tests passed all eight response cases. Each subtest has
  a five-second context budget; shell verification commands have 60-second
  outer limits. Full timeout 60 make verify then passed formatting, vet, all
  race tests (including decoded next-batch identity checks), 85 Python tests,
  six binary builds and real-process smoke. Neither command timed out.
  git diff --check passed before submission.
- Runtime code, dependency versions and exporter limits are unchanged. No
  local PostgreSQL, browser E2E, Docker, TLS or real Collector check was run.
  These tests establish exporter response handling, not Collector persistence,
  background diagnostic logging or a new business-isolation guarantee. Existing
  handler/queue tests cover business isolation separately. New-commit CI must
  provide its own integration/package results. No tag or release was created.

## 2026-12-19 — M5.43 OTLP Protobuf dependency compatibility

- Fresh main a245bf52dc062a3cd0c95451e6104825ab669a62 passed all eleven
  jobs of [CI 50276113494](https://github.com/w4llisz/small-chain-platform/actions/runs/50276113494).
  Reviewed README, roadmap, architecture, recent commits and the sole open
  PR #16. No applicable AGENTS.md was found.
- Integrated original PR commit 812175e2063b667fc2f861a20d8540fa86672169
  as a merge parent. Reviewed upstream release/module requirements and direct
  imports. OTLP v1.12.0 requires the selected x/net and two genproto updates;
  SDK/exporter versions and runtime policies are unchanged. Details are in
  [the dependency review](dependencies/otlp-proto-v1.12.0.md).
- Go 1.27.5: go mod tidy -diff produced no diff and go mod verify passed.
  Initial timeout 60 make verify passed formatting/vet and reached race
  compilation, then hit the outer limit (124) after fresh toolchain/dependency
  downloads. This was not recorded as a successful test run.
- A second bounded make verify passed completely: formatting, vet, all race
  tests including OTLP wire/partial-success/cancellation cases, 85 Python tests,
  six binary builds and real-process smoke. Integration-tag compilation passed
  for postgres/dbworker/httpapi with no database tests executed. git diff --check
  passed. The module files match the reviewed PR exactly.
- Original PR CI 49799402462 passed verify/postgres/web/E2E and skipped its
  seven main-only gates. No local live PostgreSQL, Chromium, Docker or real
  Collector execution was performed. The merged main SHA requires its own
  CI integration/package results. No tag or release was created.

## 2026-12-20 — M5.44 malformed OTLP response recovery

- Fresh main 814d529857c345551adeab00c5623caf63860a08 passed all eleven
  jobs of [CI 50475584851](https://github.com/w4llisz/small-chain-platform/actions/runs/50475584851).
  Reviewed README, roadmap, architecture and recent commits. No open PR or
  applicable AGENTS.md was found.
- Added four production-constructor HTTP cases: invalid Protobuf tag, truncated
  nested Protobuf message, incomplete JSON and a nonnumeric rejected-span count.
  Every HTTP 200 response must cause ForceFlush failure before the five-second
  caller watchdog. Requests are counted and decoded: there is one failed batch,
  no retry, then one successful batch containing only the new span. Shutdown
  must succeed without another request.
- Go 1.27.5 focused race tests passed all four cases under timeout 60, including
  initial dependency downloads/compilation. No runtime or dependency change
  was needed; this adds regression evidence for the selected exporter SDK.
- Full timeout 60 make verify passed formatting, vet, all race tests, 85 Python
  tests, six binary builds and real-process smoke. Both verification commands
  completed within their limits. git diff --check passed before submission.
- No local PostgreSQL, Chromium, Docker, TLS or real Collector check was run.
  Response handling and later export recovery do not prove persisted delivery
  or background diagnostic logging. Existing handler/queue tests separately
  cover business isolation. New-commit integration/package CI remains distinct
  from the previous main's successful result. No tag or release was created.

## 2026-12-21 — M5.45 local candidate toolchain gate

- Fresh main 32cf5cf8956057e661ee70774be99d81c3b51dc1 passed all eleven
  jobs of [CI 50612151908](https://github.com/w4llisz/small-chain-platform/actions/runs/50612151908).
  Read README, roadmap, architecture, release checklist and recent commits;
  no open PR or applicable AGENTS.md was found. The previous dependency updates
  are integrated. This is not a new vulnerability scan or artifact review.
- Candidate review found make verify omitted the actual Go version check used
  by CI. It now gates a recursive invocation of the remaining checks, so even
  make -j cannot start them before version acceptance. The existing script
  accepts an optional executable, matching Make's GO override.
- Two process regressions fail against the old Makefile: check-toolchain is
  absent and a wrong selected Go starts formatting/Go commands instead of
  reporting version mismatch. The probe excludes test-scripts to prevent
  recursive self-invocation if the gate regresses. All five focused toolchain
  tests passed after the fix.
- Go 1.27.5 was selected and accepted by the new gate. Initial timeout 60
  make verify passed formatting, vet, all race tests and 87 Python tests, then
  timed out during cold binary compilation (124). This partial run was not
  recorded as a complete verify success.
- A second timeout 60 make verify passed completely: the actual-toolchain gate,
  formatting, vet, all race tests, 87 Python tests, six builds and real-process
  smoke. git diff --check passed.
- Remaining release gates: independently download and verify the intended
  candidate's attestation/summary ZIPs, and retain the final review outside its
  source tree. These were not performed here. This change advances main, so
  its own CI must pass; the previous SHA's success cannot authorize a release.
  No tag or release was created. Local live PostgreSQL, Chromium, Docker and
  Collector checks were not run.

## 2026-12-22 — M5.46 attestation ZIP file-type contract

- Fresh main 5502f58fea3e7d9e3d2a82f928432019058b277f passed all eleven
  jobs of [CI 50777993793](https://github.com/w4llisz/small-chain-platform/actions/runs/50777993793).
  No open PR or applicable AGENTS.md was found. README, roadmap, architecture
  and recent commits were reviewed.
- Independently downloaded original candidate ZIP artifact 17427747311 and
  summary ZIP artifact 17428565448 through the w4llisz GitHub connection.
  Both offline verifiers passed repository/SHA/run binding and canonical
  schema checks against metadata fetched separately from GitHub. ZIP SHA-256:
  candidate e8a276c9eea96496ec69d36501dc5451ec5963eeb0d29d10628e75c936b39d9d;
  summary 77c2a5fde66ba1db89f9eddb82784c68059075c74adfe5accfe3dc8eb663d978.
  The rendered review remained outside the source tree. The four indexed
  payloads were not independently downloaded or rerun in this review.
- Review found the attestation verifier accepted FIFO, socket, character-device,
  block-device and directory Unix modes with an ordinary attestation.json name.
  All five negative subcases failed against the original code with valid JSON
  and a matching ZIP digest. Explicit type validation now rejects them; all
  nine focused tests pass, including ordinary files and omitted type bits.
  The real candidate ZIP also passes the updated verifier. No extraction exploit
  or cryptographic weakness is claimed: this fixes a documented format contract.
- This increment changes main, so the historical artifact review is not a
  release approval for the new commit. No tag or release was created. No local
  live PostgreSQL, Chromium, Docker or Collector run was performed; application
  runtime, database schema and frontend code are unchanged.
- Go 1.27.5: first timeout 60 make verify passed the toolchain/format/vet
  stages but reached the deadline during cold race-test compilation after
  dependency downloads (exit 124). A second bounded make verify passed fully:
  formatting, vet, all race tests, 89 Python tests, six static builds and the
  real-process memory smoke. git diff --check passed. The new commit's CI
  remains separate from the historical eleven-job success above.

## 2026-12-23 — M5.47 candidate run-ID schema

- Fresh main 58bd1d54a4a8de4478e6bcceb84230c1ae74ca1d passed all eleven
  jobs of [CI 51037924395](https://github.com/w4llisz/small-chain-platform/actions/runs/51037924395).
  README, roadmap, architecture and recent commits were read; there were no
  open PRs or applicable AGENTS.md files.
- Canonical ZIP fixtures with valid digests reproduced floating-point run IDs
  passing both offline verifiers. Python considers an integer and its exact
  floating-point equivalent equal, including inside dictionaries. Explicit
  integer checks now precede identity comparisons. These checks also exclude
  booleans; reviewer inputs reject nonintegers and nonpositive integers with
  the verifier's own error instead of leaking a TypeError.
- Four new tests exercise both verifier paths and reviewer inputs. The focused
  suite failed before the fix (six failures and four errors) and passed all
  30 tests afterward, including preserved historical artifact checks. This
  fixes schema conformance; it does not claim acceptance of another run's ID
  or a cryptographic weakness.
- Full downloaded-package review remains pending. No new artifact download,
  local live PostgreSQL, Chromium, Docker or Collector check was performed.
  There is no database/frontend/runtime change and no tag or release.
- Go 1.27.5: first bounded make verify timed out during cold race-test
  compilation after dependency downloads (exit 124). The second passed the
  toolchain, formatting, vet, all race tests and 93 Python tests, then timed
  out during static compilation (124). A separate timeout 60 make smoke passed
  all six static builds and real-process smoke. Together these complete the
  make verify checks; neither timed-out invocation is claimed as a full pass.
  git diff --check passed. The new commit still requires its own CI result.

## 2026-12-24 — M5.48 independent downloaded-package closure

- Fresh main 935fc45a166d8b317b48a30fc627b57175d929c0 passed all eleven
  jobs of CI 51315024191; no open PR or applicable AGENTS.md was found.
  README, roadmap, architecture and recent commits were reviewed.
- The [package audit](releases/935fc45/README.md) closes the earlier gap:
  all five original ZIPs were independently downloaded and matched GitHub's
  sizes/digests. Both offline reviews and complete release-bundle inspection
  passed. Regenerating the summary from the four downloaded payloads and
  GitHub metadata was byte-identical to the CI summary.
- The downloaded API/healthcheck then passed a local packaged-runtime smoke:
  checksum completed in two attempts and SIGTERM exited zero without source
  or a Go toolchain on the child PATH. CI PostgreSQL restart evidence was
  validated and preserved separately; no local database execution is claimed.
- Retained payload hashes, candidate bindings, job/artifact metadata, runtime
  outcomes and byte-identical report rendering were rechecked after copying.
  Binaries and original ZIPs are not tracked. Historical evidence applies only
  to 935fc45; this documentation commit does not authorize a tag or release.
- Go 1.27.5 timeout 60 make verify passed the toolchain gate, formatting, vet,
  all race tests and 93 Python tests, then timed out during cold static build
  (exit 124). A separate timeout 60 make smoke passed six static builds and
  source-built real-process smoke, completing the remaining checks. The
  timed-out invocation is not claimed as a complete pass. git diff --check
  passed. No local Chromium, PostgreSQL, Docker or Collector check was run.

## 2026-12-25 — release command deadlines and process cleanup

- Fresh main 6e375ea496ca0919aa99b11732dcd6ea69977c1e passed all eleven
  jobs of [CI 51562528231](https://github.com/w4llisz/small-chain-platform/actions/runs/51562528231).
  README, roadmap, architecture, recent commits and open PRs were reviewed;
  there were no open PRs or applicable AGENTS.md files.
- Inspection found that release-bundle Git/Go subprocesses had no execution
  deadline. The helper now fails after 60 seconds per command. On POSIX it
  kills the isolated process group, drains pipes and reaps the direct child.
  The deadline is not a timeout for the complete multi-command operation;
  non-POSIX descendant cleanup is not claimed.
- Four real-process regressions cover working directory/environment/output,
  nonzero-exit diagnostics, direct-child timeout/reaping followed by a successful
  command, and an exited parent whose descendant still holds the output pipes.
  All 14 release-bundle tests passed. Disabling group termination in memory
  made the inherited-pipe test fail by waiting for its finite five-second child;
  the mutation was not written to the repository.
- Go 1.27.5 `timeout 60 make verify` passed the toolchain and formatting gates,
  then timed out during the cold dependency/vet stage (exit 124). Separate
  `timeout 60 make vet test test-scripts` passed vet, all Go race tests and
  all 97 Python tests. `timeout 60 make smoke` passed six static builds and the
  real-process smoke. These complete the equivalent checks; the original
  timed-out invocation is not claimed as a full pass.
- The changed helper also inspected real embedded Go metadata for all four
  locally built release executables, matching their expected package paths
  and Go 1.27.5. `git diff --check` passed. Local PostgreSQL, Chromium and full
  release-archive construction were not rerun; CI owns the packaged gates.
  No database schema, frontend or application runtime behavior changed.

## 2026-12-26 — interrupted release-command cleanup

- Fresh main 570ad569512245b4176ff90e7fbc689549adf7e4 passed all eleven
  jobs of [CI 51770873030](https://github.com/w4llisz/small-chain-platform/actions/runs/51770873030).
  README, roadmap, architecture, recent commits and open PRs were reviewed;
  there were no open PRs or applicable AGENTS.md files.
- New regressions first failed on the old helper: injecting KeyboardInterrupt
  or a reader error at the communication boundary left a real sleeping child
  alive. The test always cleans up its own fixture, including on failure.
- Cleanup now also runs for non-timeout communication exceptions, kills the
  POSIX process group, reaps the child and closes both pipe handles. It avoids
  decoding incomplete output again and re-raises the exact original exception.
  Only TimeoutExpired is translated to the existing BundleError diagnostic.
- All 15 release-bundle tests passed, including injected KeyboardInterrupt,
  RuntimeError and UnicodeDecodeError with real children and closed-pipe checks.
  This is wait-boundary fault injection, not an OS signal-delivery test.
- Go 1.27.5 `timeout 60 make verify` passed the toolchain, formatting and vet
  gates, then reached its limit during cold race-test compilation (exit 124).
  The separately bounded remaining checks passed all Go race tests and all
  98 Python tests. Local database and browser E2E were not rerun; no database,
  frontend or Go runtime code changed.
- `timeout 60 make test test-scripts build smoke` completed successfully,
  including six static binaries and real-process smoke. Together the split
  invocations cover make verify; the first timed-out command is not a pass.
  `git diff --check` passed. Packaged archive/runtime gates remain CI checks.

## 2026-12-27 — real SIGINT delivery to the release helper

- Fresh main dd46b5f285f9325f832a744b4b7ffe0214cb6a96 passed all eleven
  jobs of [CI 51934660862](https://github.com/w4llisz/small-chain-platform/actions/runs/51934660862).
  README, roadmap, architecture, recent commits and open PRs were reviewed;
  no open PR or applicable AGENTS.md was found.
- M5.50 explicitly covered wait-boundary exception injection, not OS signal
  delivery. A new POSIX test runs the real helper in a separate Python process.
  Its child installs SIG_IGN, atomically publishes its PID and waits. The test
  checks separate process groups, sends SIGINT only to the helper and requires
  propagated KeyboardInterrupt plus a reaped child. Readiness, communication
  and fixture cleanup have deadlines; failure paths also clean up fixtures.
- All 16 release-bundle tests passed. A mutation confined to the helper process
  restored timeout-only cleanup; the new test then failed because the child's
  PID still existed. No mutation was written to the repository. This closes
  the real SIGINT gap without claiming SIGTERM or Windows behavior.
- Go 1.27.5 `timeout 60 make verify` passed toolchain, formatting and vet,
  then timed out during cold race-test compilation (exit 124). The timed-out
  invocation is not a complete pass.
- `timeout 60 make test test-scripts build smoke` passed all Go race tests
  and all 99 Python tests, then reached the separate deadline during static
  build (exit 124). No test failure was observed.
- `timeout 60 make smoke` subsequently passed all six static builds and the
  real-process smoke, completing the make verify equivalent checks across
  bounded invocations. `git diff --check` passed. Local PostgreSQL, Chromium
  and packaged-archive gates were not rerun. Only tests and documentation
  changed; no runtime or schema capability is added by this increment.
