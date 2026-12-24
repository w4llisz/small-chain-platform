# Candidate evidence review

Result: offline summary integrity and candidate binding verified.
This report does not authorize a tag or release or establish production readiness.

- Repository: `w4llisz/small-chain-platform`
- Version: `v0.1.0`
- Commit: [935fc45a166d8b317b48a30fc627b57175d929c0](https://github.com/w4llisz/small-chain-platform/commit/935fc45a166d8b317b48a30fc627b57175d929c0)
- Workflow: [run 51315024191](https://github.com/w4llisz/small-chain-platform/actions/runs/51315024191)
- Summary ZIP SHA-256: `b843a8bde2768cd93b16692740c35b8c20ec0d0f416cdb9be1ffb798921eecae`
- Canonical summary JSON SHA-256: `33bfd3e8f3e3c18db7989341a05699dff98d7883d6de3b1d65e8bc7b5f8b5b0b`
- Release archive SHA-256: `70b53fd6cd5f81e3b41210eb7d523f258942fad7e861c11ca05d5ce4584977d7`

## Indexed input artifacts

ZIP digests identify GitHub downloads; payload digests identify their extracted contents.

### candidate-935fc45a166d8b317b48a30fc627b57175d929c0

- Source: [artifact 17654958909](https://github.com/w4llisz/small-chain-platform/actions/runs/51315024191/artifacts/17654958909)
- Recorded ZIP size: 507 bytes
- GitHub ZIP digest: `sha256:a3879d6f552df497c8f2806fc90cc115eaf21dfc978b83f3c07b24411623321d`
- Payload SHA-256: `a19366d9d48840e6dce8b22d69a64f0a76c13b62605b36feb00c61e3d65a32fa`

### release-bundle-935fc45a166d8b317b48a30fc627b57175d929c0

- Source: [artifact 17653854606](https://github.com/w4llisz/small-chain-platform/actions/runs/51315024191/artifacts/17653854606)
- Recorded ZIP size: 40437497 bytes
- GitHub ZIP digest: `sha256:c12d8f686a06a43adbd0529b0df8f9867c399f9d59d0d84094e98d4094ae7a7c`
- Payload SHA-256: `70b53fd6cd5f81e3b41210eb7d523f258942fad7e861c11ca05d5ce4584977d7`

### packaged-smoke-935fc45a166d8b317b48a30fc627b57175d929c0

- Source: [artifact 17654348808](https://github.com/w4llisz/small-chain-platform/actions/runs/51315024191/artifacts/17654348808)
- Recorded ZIP size: 512 bytes
- GitHub ZIP digest: `sha256:389180c18872b8877341977aa10176b4cd40d3fceccd402403e316021d45b42c`
- Payload SHA-256: `aeb1278dc339c8ab842d21c88b91b54a91a65f66128b6a4fd37ee9db1b262e1f`

### packaged-postgres-smoke-935fc45a166d8b317b48a30fc627b57175d929c0

- Source: [artifact 17654819965](https://github.com/w4llisz/small-chain-platform/actions/runs/51315024191/artifacts/17654819965)
- Recorded ZIP size: 659 bytes
- GitHub ZIP digest: `sha256:a15e27f8307763daff2ad37c94911e3c3973664428988e7ca001ec71b9a21ffb`
- Payload SHA-256: `e5190ce3503271328d4ab548c1353be5391a213cd1882fca2a46eb1e81a4ec8a`

## Checks recorded by the summary

- `archive_digest_consensus`: passed
- `artifact_identity_binding`: passed
- `attestation_binding`: passed
- `packaged_postgres_restart_evidence`: passed
- `packaged_runtime_evidence`: passed
- `required_jobs_successful`: passed

## Upstream jobs recorded as successful

- `candidate-attestation`
- `e2e`
- `incident`
- `measurement`
- `packaged-postgres-smoke`
- `packaged-smoke`
- `postgres`
- `release-bundle`
- `verify`
- `web`

## Review boundary

The ZIP digest and repository/SHA/run/version expectations must come from trusted
metadata supplied by the reviewer. This offline view checks the summary; it does
not download or independently re-run the four indexed payloads or their tests.
It provides no cryptographic signature, current-main check or current CI status.
Artifact links may expire. Historical success cannot be applied to a newer commit.
Tagging and publishing require a separate current-head review and authorization.
The synthetic checksum evidence does not prove production readiness, an SLO,
PostgreSQL failover or exactly-once external side effects.
