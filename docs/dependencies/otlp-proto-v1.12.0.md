# OTLP Protobuf v1.12.0 compatibility review

Reviewed 2026-12-19. Integrates [PR #16](https://github.com/w4llisz/small-chain-platform/pull/16)
and retains its original commit 812175e2063b667fc2f861a20d8540fa86672169
as a merge parent.

## Selected module changes

The [upstream release](https://github.com/open-telemetry/opentelemetry-proto-go/releases/tag/v1.12.0)
provides generated Go bindings for OTLP v1.12.0. Its
[module requirements](https://github.com/open-telemetry/opentelemetry-proto-go/blob/v1.12.0/otlp/go.mod)
require Go 1.26.0, below this project's 1.27.0 language floor and 1.27.5 build toolchain.

| Module | Before | After |
| --- | --- | --- |
| go.opentelemetry.io/proto/otlp | v1.11.0 | v1.12.0 |
| golang.org/x/net | v0.63.0 | v0.64.0 |
| google.golang.org/genproto/googleapis/api | 20261202194610-22e8acf14972 | 20261208174415-ec42e8b014cb |
| google.golang.org/genproto/googleapis/rpc | 20261202194610-22e8acf14972 | 20261208174415-ec42e8b014cb |

These are the PR's complete selected-version changes, not an exporter SDK
upgrade. OpenTelemetry API/SDK/exporter remain v1.48.0; grpc v1.85.0,
grpc-gateway v2.34.0 and protobuf v1.36.12 already satisfy the requirements.
Go module selection brings the new indirect requirements into the build.

## Application boundary

Production tracing consumes these bindings through the OTLP HTTP exporter.
Direct application imports are in the wire tests, which decode exported spans
and construct Protobuf/JSON partial-success responses. Existing tests exercise
explicit endpoint routing, span identity, rejected/warning responses, disabled
retry, stalled-response cancellation and successful later batches. Queue,
sampling, export timeout and shutdown policies are unchanged.

The original PR's [CI](https://github.com/w4llisz/small-chain-platform/actions/runs/49799402462)
passed verify, PostgreSQL, web and E2E; its seven main-only gates were skipped.
The integrated tree also contains the newer partial-success tests, so the old
PR result alone is insufficient. See the [verification log](../verification.md)
for local results. The resulting main commit needs its own integration and
package results. This update does not claim new Collector features, persisted
trace delivery, performance gains or production readiness.
