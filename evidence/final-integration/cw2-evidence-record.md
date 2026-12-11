# CW2 — Final Integration Evidence Record

**Student number:** 100874830

**Week:** CW2 — Final integration and acceptance

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `final-cw2` — to be created after final commit

**Commit hash:** [Insert final commit hash]

**Compose file:** `compose.secure.yaml`

**Deployment services:** `node-a`, `node-b` and `node-c`

**Scope:** This record documents the final integration and acceptance checks for the CW2 three-node distributed file service. It covers the final Go verification, Docker builds, secure deployment, authentication, replication, recovery and conflict-handling checks. Detailed Week 10 development and test evidence remains in `evidence/week10/evidence-record.md`. Week 8 and Week 9 evidence remains in the corresponding evidence directories.

The historical CW1 evidence record remains in this directory as a separate file. This document is the CW2 final integration record.

The final acceptance and conflict-resolution checks were run on 10–11 December 2026. The scripts recorded base commit `ec602d6c3102edc22dcefbe15561f7977ce623cf`, but uncommitted working-tree changes were present. These results therefore describe the tested working-tree state, not that commit or the immutable Week 10 tag. The outer final-acceptance rerun completed its checks through AT7 but stopped at the Week 10 transcript-overwrite safeguard before running the conflict stage. The Week 10 conflict checks were then run separately and passed.

## Commands actually executed

The following commands were executed during the final verification. The Go commands were run from the `source` directory; the Docker commands were run from the project root.

**Go build and automated tests — from the `source` directory:**

```bash
go build ./...
go test ./... -count=1 -timeout 60s
go test -tags acceptance ./... -count=1 -timeout 60s
go test -race -tags acceptance ./... -count=1 -timeout 120s
go vet ./...
go mod verify
```

**Docker Compose configuration — from the `source` directory:**

```bash
docker compose -f ../compose.secure.yaml config --quiet
```

**Docker test and acceptance builds — from the project root:**

```bash
docker build --target test -f Dockerfile .
docker build --target acceptance -f Dockerfile .
```

Both Docker builds completed successfully on 9 December 2026. The test and acceptance targets ran their configured race-enabled Go test suites during the image builds.

**Final live acceptance — from the project root:**

```bash
test ! -e evidence/final/acceptance-run-rerun-20261211.txt || {
  echo "FAILED: rerun transcript already exists; stopping."
  exit 1
}

CW2_ACCEPTANCE_TRANSCRIPT=evidence/final/acceptance-run-rerun-20261211.txt \
  bash scripts/final-acceptance.sh
```

The recorded run completed its checks through AT7, then stopped when the Week 10 conflict stage refused to overwrite an existing transcript. It did not complete the full script. Its output is retained in `evidence/final/acceptance-run-rerun-20261211.txt`.

The Week 10 conflict checks are recorded separately in `evidence/week10/conflict-run-final-acceptance-rerun-20261211-b.txt`.

## Observed results

**Go build and automated verification**

- `go build ./...` completed successfully.
- The normal Go test suite passed.
- The acceptance test suite passed.
- The race-enabled acceptance test suite passed.
- `go vet ./...` completed without reported findings.
- `go mod verify` confirmed that the Go modules were verified.
- The targeted storage, events, membership, transfer, synchronisation and reconciliation tests passed.
- The race-enabled tests completed without reported race failures.

**Docker build and configuration**

- Secure Docker Compose configuration validation passed.
- The Dockerfile `test` target built successfully.
- The Dockerfile `acceptance` target built successfully.
- Both targets executed their configured race-enabled Go test suites.
- The secure deployment used the three services `node-a`, `node-b` and `node-c`.

**Secure deployment and API authentication**

- The three-node secure deployment became healthy.
- HTTPS health checks returned HTTP 200 for all three nodes.
- Requests using plain HTTP were rejected.
- A protected API request without a bearer token returned HTTP 401.
- A valid reader token was accepted for permitted read operations.
- A reader token attempting a write operation returned HTTP 403.
- Writer-token file upload was accepted.
- The private peer communication used mutual TLS.
- Membership checks confirmed that the three nodes could identify one another.

**File replication and persistence**

- A file uploaded through node-a was replicated to node-b and node-c.
- File size and SHA-256 checks confirmed that the replicated content matched.
- Remote file metadata could be retrieved successfully.
- A larger test file was uploaded and verified by size and SHA-256 across the three nodes and their persistent storage volumes.
- Concurrent same-name writes converged on a valid winning version.
- Persistent data volumes remained available after the test containers were stopped.

**Failure detection and recovery**

- Node-a was stopped while node-b and node-c remained available.
- The remaining nodes continued operating.
- A file uploaded through node-b was replicated to node-c during node-a's outage.
- Node-a was restarted and rejoined the cluster.
- Its recovered state and replicated data were checked.
- Node-b was also restarted, and its persistent file data was verified.

**Conflict and equivocation checks**

- The outer final-acceptance rerun did not execute the conflict stage because the script stopped at its transcript-overwrite safeguard.
- A separate Week 10 conflict-check rerun tested equal-version writes from different writers in both arrival orders.
- Both separate live scenarios converged on node-c's version-5 content.
- The `TestPlanSelectsHigherVersionAndWriterID` and `TestPlanRejectsEquivocation` tests passed in that separate conflict-check run.
- Automated quarantine tests passed for preservation of conflicting versions and the current live file, idempotency, tamper detection and rejection of stale local metadata.
- Live quarantine behaviour was not independently demonstrated by the separate live conflict run.

**Security and cleanup checks**

- No temporary storage files remained after the tested operations.
- The test containers and network were stopped and removed.
- Persistent `cw2-final-current-3` data volumes were retained.
- Existing credential files in `secrets-renewed/` were reused from a private directory with mode 700. Reader and writer tokens were issued to a private temporary folder and were not printed. The acceptance run found no likely token or private-key strings in container logs.

The complete final acceptance transcript is available at `evidence/final/acceptance-run-rerun-20261211.txt`. The Week 10 conflict transcript is available at `evidence/week10/conflict-run-final-acceptance-rerun-20261211-b.txt`.

## Failure cases and diagnosis

The automated tests cover failure conditions in the storage, event, transfer, membership and reconciliation components. The final verification included the following areas:

- Interrupted storage writes and startup recovery.
- Stale versioned writes and conflicting version metadata.
- Equivocation involving the same writer and logical version but different content.
- Failed or incomplete HTTPS peer downloads.
- Event-bus concurrency and subscriber isolation.
- Runtime cancellation and stalled TCP frame handling.
- Concurrent same-name reconciliation and version selection.

The recorded automated tests passed. The live acceptance checks also verified the tested single-node failure and recovery scenario.

The single-node failure test does not prove behaviour for every network partition, simultaneous multi-node failure or every possible recovery ordering. The conflict checks cover the recorded scenarios and do not establish exhaustive testing of all possible concurrent writes.

Storage recovery tests simulate interrupted filesystem states. They are not physical power-loss tests across all filesystems and hardware.

## Design decisions and alternatives

The final deployment uses three Go nodes with HTTPS client APIs, JWT authentication, mutual TLS for private peer communication and persistent file storage.

The public API uses TLS certificates signed by the coursework certificate authority. Clients verify the server certificate against the CA certificate. JWT authentication provides application-level access control through separate `reader` and `writer` roles.

The private peer HTTPS listener uses mutual TLS. Its handlers check the verified certificate identity against the registered peer identities. The internal gRPC service also uses TLS client-certificate verification and JWT authentication; its file-listing service matches the requester ID and JWT subject to the certificate identity.

File reconciliation uses version metadata and deterministic conflict selection. Higher logical versions take precedence. For equal versions from different writers, the lexically higher writer ID wins. If the same writer and version identify different content, the conflict is treated as equivocation and quarantined rather than resolved using the content hash.

Reconciliation uses two workers and a bounded work queue. Per-name locking and a recheck of the current version help prevent an older proposal from overwriting a newer committed file.

An alternative would be to rely only on the private Docker network and plaintext internal communication. The implementation instead uses TLS and certificate identity verification to authenticate private peer connections. Docker network isolation reduces exposure, while TLS and application-level checks provide additional security controls.

## Remaining limitations

- **Shared HS256 key:** A compromised node holding the shared signing key could create tokens claiming other subjects or roles.
- **Token replay:** Client bearer tokens can be reused until expiry. There is no `jti` replay store.
- **Revocation:** There is no general certificate or token revocation mechanism.
- **Rate limiting:** There is no general client request rate limiter.
- **Trusted enrolled nodes:** An enrolled node can publish false versions of its own files with valid digests. The system does not implement Byzantine agreement.
- **Network partitions:** Membership expiry cannot distinguish a crashed node from a network-partitioned node.
- **Eventual reconciliation:** Repair depends on a later successful anti-entropy and transfer round.
- **Event history:** Message and event history is not a fully replicated, durable history.
- **Backups:** The project does not establish an external backup and restore system. Loss or deletion of persistent Docker volumes can result in permanent data loss if no separate backup exists.
- **Development credentials:** The development certificates and shared JWT signing key are for the closed coursework environment only. Secret files and private keys must not be committed or included in the submission archive.

## Related evidence

The following records provide supporting evidence for the final integration:

- `evidence/week08/evidence-record.md`
- `evidence/week08/docker-environment.md`
- `evidence/week08/go-quality-checks.md`
- `evidence/week08/storage-recovery.md`
- `evidence/week09/evidence-record.md`
- `evidence/week09/compose-secure-tls13-finalcheck-20261211.txt` — post-tag TLS 1.3 verification.
- `evidence/week10/evidence-record.md`
- `evidence/week10/conflict-run-final-acceptance-rerun-20261211-b.txt`
- `evidence/final/acceptance-run-rerun-20261211.txt`
- `evidence/final/container-environment.md` — current post-checkpoint host, Go, Docker Engine and Compose environment capture.

The final acceptance transcript records the outer run through AT7, including its subsequent transcript-overwrite safeguard failure. The separate Week 10 transcript records the successful live conflict checks. This evidence record distinguishes those executions and does not claim that every possible failure condition or concurrent execution has been tested.

## Sources and AI-use disclosure

The record is based on the CW2 implementation, the supplied coursework materials, the Week 8–10 evidence records and the final acceptance output.

ChatGPT assisted with organising and editing this evidence record. The commands were executed in the project environment and the recorded results were checked against the available terminal output and test evidence.

## Post-acceptance quality verification — 10 December 2026

A separate quality rerun was completed after the live acceptance run.
It used the working tree based on commit
`ec602d6c3102edc22dcefbe15561f7977ce623cf`; the working tree remained
uncommitted.

The following checks passed:

- `go test ./... -count=1 -timeout 120s`
- `go test -race ./... -count=1 -timeout 180s`
- `go test -race -tags acceptance ./... -count=1 -timeout 180s`
- `go vet ./...`
- `go mod verify`
- `gofmt -l` for the two state migration files (no output)
- `git diff --check`
- `bash -n scripts/*.sh`

This was a quality verification rerun, not another live Docker
acceptance test. It does not provide additional evidence of live
quarantine behaviour.

The complete output is retained in
`evidence/final/post-acceptance-quality-rerun.txt`.

## Post-tag TLS 1.3 verification — 11 December 2026

A separate isolated Week 9 security verification was run against the
uncommitted working tree based on commit
`ec602d6c3102edc22dcefbe15561f7977ce623cf`. This is post-tag
verification and does not change the historical Week 9 checkpoint.

The run confirmed that TLS 1.3 connections succeeded and TLS 1.2
connections were rejected with a protocol-version alert. It also
verified HTTPS health checks, rejection of an untrusted public CA,
private-peer mutual TLS checks, JWT authentication and role restrictions,
a successful writer upload, remote metadata access, and rejection of
missing required security configuration. The containers and network
were removed without deleting persistent volumes.

Transcript:
`evidence/week09/compose-secure-tls13-finalcheck-20261211.txt`

## Distinction between final acceptance and conflict verification

The outer final-acceptance run is recorded in
`evidence/final/acceptance-run-rerun-20261211.txt`. It completed its
checks through AT7, then stopped when the Week 10 conflict stage refused
to overwrite an existing transcript. It did not complete the full
script.

The separate Week 10 conflict run is recorded in
`evidence/week10/conflict-run-final-acceptance-rerun-20261211-b.txt`.
That run passed both live arrival-order scenarios, with all three nodes
converging on node-c's version-5 content. Its version-selection and
equivocation unit tests also passed.

These were separate executions. The successful conflict run does not
turn the outer final-acceptance run into a complete successful run.

## Supplementary full final acceptance — 11 December 2026

A later execution reached the end of the final-acceptance script, including
the Week 10 conflict stage. It supersedes the earlier incomplete execution
as the latest final acceptance evidence. The earlier failed attempt and its
transcript remain preserved.

The tested state was the uncommitted working tree based on
`ec602d6c3102edc22dcefbe15561f7977ce623cf`, not the immutable Week 10 tag.

**Command actually executed — from the project root:**

```bash
CW2_FINAL_PROJECT=cw2-final-acceptance-20261211 \
CW2_ACCEPTANCE_TRANSCRIPT=evidence/final/acceptance-run-complete-20261211.txt \
CW2_FINAL_CONFLICT_TRANSCRIPT=evidence/week10/conflict-run-final-acceptance-complete-20261211.txt \
CW2_CONFLICT_PROJECT_A=cw2-conflict-final-acceptance-20261211-a \
CW2_CONFLICT_PROJECT_B=cw2-conflict-final-acceptance-20261211-b \
CW2_TEST_BASE_PORT=18451 \
bash scripts/final-acceptance.sh
```

**Observed results:**
- The final acceptance script completed successfully.
- 358 race-enabled acceptance tests and subtests passed, with zero failures or skips.
- Go tests, race tests, vet, formatting and Compose checks passed.
- The three-node deployment, HTTPS/JWT checks, replication, diagnostics,
  outage recovery and conflict-resolution checks passed.
- Both conflict arrival orders selected node-c's version-5 content.
- Staticcheck was not run because installation was blocked by the Go module proxy.
Transcripts:
- evidence/final/acceptance-run-complete-20261211.txt
- evidence/week10/conflict-run-final-acceptance-complete-20261211.txt
This verification tested the working tree based on
ec602d6c3102edc22dcefbe15561f7977ce623cf, not the immutable Week 10 tag.
No final commit, push, tag or submission archive was created by this test run.
