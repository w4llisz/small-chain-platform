# Independent downloaded-package review: 935fc45

Reviewed on 2026-12-24 against commit
`935fc45a166d8b317b48a30fc627b57175d929c0`, then current main with no open PR.
[CI 51315024191](https://github.com/w4llisz/small-chain-platform/actions/runs/51315024191)
passed all eleven jobs. Unlike the earlier [6e4962b review](../6e4962b/README.md),
this review independently downloaded and inspected the actual release archive,
then executed its API and healthcheck locally. No rebuild supplied those binaries.

## Results and preserved inputs

| Check | Observed result |
| --- | --- |
| Original ZIP transport | All five downloaded ZIP sizes and SHA-256 digests matched separately fetched GitHub metadata before reading entries |
| Attestation and summary | Both offline verifiers passed strict schema and repository/SHA/run binding |
| Complete package | Fixed archive layout, modes, timestamps, manifest and embedded metadata passed for all four Go 1.27.5 Linux amd64, CGO-disabled binaries |
| Evidence reconstruction | Rebuilding the summary from downloaded attestation, archive and both CI smoke results plus GitHub metadata produced byte-identical summary.json |
| Independent local execution | Packaged healthcheck succeeded; packaged API completed the retrying checksum in two attempts and exited zero after SIGTERM, with no source or Go toolchain on its runtime PATH |
| PostgreSQL execution | Downloaded CI evidence reports two migrations, durable result surviving restart and four zero process exit codes; not rerun locally |

The release tar.gz payload digest is
`70b53fd6cd5f81e3b41210eb7d523f258942fad7e861c11ca05d5ce4584977d7`.
This differs from the enclosing GitHub ZIP digest, as expected.

- [github-metadata.json](github-metadata.json): selected fields from GitHub APIs,
  including all five ZIP digests, sizes, expiration times and job conclusions.
  This is a review snapshot, not a signed API response.
- [attestation.json](attestation.json) and [summary.json](summary.json): unchanged
  downloaded payload bytes. The summary indexes the four inputs and their hashes.
- [ci-memory.json](ci-memory.json) and [ci-postgres.json](ci-postgres.json): unchanged
  downloaded CI results, validated independently against the same archive digest.
- [local-memory.json](local-memory.json): new local execution result, kept separate
  from CI evidence; its job ID is naturally different.
- [review.md](review.md): deterministic offline summary rendering. Its narrow
  summary-only boundary is supplemented by the package checks recorded here.

## Reproduce the package boundary

Use the source revision above and the original artifacts linked in the metadata.
First compare each original ZIP digest and size against trusted GitHub metadata.
Read only its expected single regular entry, with a size limit; do not blindly
extract archive-controlled paths. Run the two offline artifact verifiers with
the exact repository, SHA, run ID and recorded ZIP digests.

After extracting the verified release payload to a new review directory, run:

```sh
python3 scripts/release_bundle.py verify \
  --archive /path/to/small-chain-platform-v0.1.0-linux-amd64.tar.gz \
  --repository w4llisz/small-chain-platform \
  --sha 935fc45a166d8b317b48a30fc627b57175d929c0 --version v0.1.0
python3 scripts/release_bundle_smoke.py \
  --archive /path/to/small-chain-platform-v0.1.0-linux-amd64.tar.gz \
  --repository w4llisz/small-chain-platform \
  --sha 935fc45a166d8b317b48a30fc627b57175d929c0 --version v0.1.0 \
  --evidence /path/to/new-local-memory.json
```

Bound each command to 60 seconds. The first command uses Go to inspect embedded
metadata; the second isolates the child runtime from the Go toolchain. Neither
rebuilds the package. Use candidate_evidence_summary.py with the four downloaded
payloads and GitHub metadata, then compare its output byte-for-byte with the
downloaded summary. Original ZIPs and binaries are not committed; after artifact
expiration, retained JSON alone cannot reproduce the archive hash or execution.

## Disposition and limits

The review was performed outside the candidate tree before preserving this
historical record. This documentation commit creates a newer main; the results
above apply only to 935fc45 and do not complete a later candidate's release gates.
No tag, release or deployment was created. The final selection record should
stay outside the selected source tree, with fresh main/PR/CI checks.

The local run exercises the packaged memory API and healthcheck. Migration and
worker binaries were inspected locally but their execution evidence comes from
CI's disposable PostgreSQL service. No local database, browser or Collector run
was performed. This is synthetic functional evidence, not a performance result,
production readiness claim, failover test or exactly-once guarantee.
