# OpenTelemetry 1.48.0 compatibility review

Reviewed 2026-12-14. Integrates [PR #11](https://github.com/w4llisz/small-chain-platform/pull/11)
with original commit a7a54cce9c6a07ee0593ff0c9d2b172bbc84c4bb retained
as a merge parent.

## Why this is one coordinated update

The [HTTP exporter module](https://github.com/open-telemetry/opentelemetry-go/blob/v1.48.0/exporters/otlp/otlptrace/otlptracehttp/go.mod)
requires the 1.48.0 API, SDK, trace and metric modules. Its Go minimum is 1.26;
our language floor remains 1.27.0 and build toolchain remains 1.27.4.
Go's module selection brings those companion requirements into the build.
Keeping direct API/SDK pins at 1.47 would not preserve the old selected versions.

The PR also updates backoff v5 to v7, auto/sdk, grpc, grpc-gateway, x/* and
genproto requirements. pgx and protobuf are unchanged. These are recorded in
go.mod/go.sum rather than hidden behind an exporter-only description.
The overlapping PRs #12–#14 are not independently merged in this increment.

## Reviewed compatibility boundaries

[Upstream release notes](https://github.com/open-telemetry/opentelemetry-go/releases/tag/v1.48.0)
describe changed TracerProvider shutdown synchronization, OTLP retry behavior,
endpoint environment-variable precedence and diagnostic redaction.

- Our provider uses explicit endpoint/timeout options and disables exporter
  retry. A real local HTTP 503 test exercises the public production constructor
  and requires exactly one POST plus a failed ForceFlush.
- Existing race tests cover parent sampling, bounded queue drops, shutdown
  drainage/cancellation and HTTP admission while the exporter is blocked.
- Shutdown is called outside processor callbacks. The new SDK must still
  satisfy those tested lifecycle contracts.
- We use schemaless resources and do not import the moved log/global package,
  OpenTracing/OpenCensus bridges, stdout exporters or experimental metric APIs.
- No queue sizes, timeout budgets, sampling settings or application retry
  policies are changed. Dependency installation alone is not a performance
  measurement or proof of Collector interoperability.

PR CI [48304618398](https://github.com/w4llisz/small-chain-platform/actions/runs/48304618398)
passed verify, postgres, web and E2E on its original head; main-only jobs were
skipped. Local results and limitations are in [verification](../verification.md).
The integrated main commit requires its own CI results.
