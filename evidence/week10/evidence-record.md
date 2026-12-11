# Week 10 evidence record

**Student number:** 100874830

**Week:** 10 — Final integration and live acceptance

**Repository URL:** `https://github.com/zaeemlll/6CC545-CW1.git`

**Branch:** `cw2-development`

**Immutable tag:** `week10`

**Commit hash:** `ee95ab16e88927137ac9549d38676c848020932a`

**Go version / OS:** Go 1.27.1, macOS 14.5, Intel x86_64

**Docker deployment:** Docker Desktop

**Compose file:** `../compose.secure.yaml`

**Services:** `node-a`, `node-b` and `node-c`

**Secrets directory:** `../secrets-renewed`

No JWT values or private keys are included in this record.

## Commands actually executed

The following commands were run for the project-wide checks:

```bash
go build ./...
go test ./... -count=1 -timeout 60s
go test -tags acceptance ./... -count=1 -timeout 120s
go test -race -tags acceptance ./... -count=1 -timeout 180s
go vet ./...
go mod verify
```

Docker Compose configuration validation:

```bash
docker compose -f ../compose.secure.yaml config --quiet
```

Stale versioned write protection:

```bash
go test -race ./internal/storage -run '^TestPutVersionedRejectsStaleWriteAfterNewerCommit$' -count=1 -v
```

Storage recovery and journal acceptance tests:

```bash
go test -tags acceptance ./internal/storage -run 'Test(VersionedRecovery|VersionedStore|Recover)' -count=1 -v -timeout 60s
```

Race-enabled storage recovery tests:

```bash
go test -race -tags acceptance ./internal/storage -run 'Test(VersionedRecovery|VersionedStore|Recover)' -count=1 -v -timeout 90s
```

Stalled TCP frame handling:

```bash
go test -race ./internal/ipc -run '^TestWeek10_ServerClosesStalledTCPFrame$' -count=1 -v
```

Runtime cancellation and shutdown:

```bash
go test -race ./internal/app -run '^TestWeek10_RunShutsDownAfterRuntimeCancellation$' -count=1 -v
```

Event bus acceptance and concurrency tests:

```bash
go test -race -tags acceptance ./internal/events -count=1 -v -timeout 60s
```

HTTPS peer-transfer failure tests:

```bash
go test -tags acceptance ./internal/peerfiles -run '^TestWeek10_(Truncated|Cancelled|Oversized)HTTPSDownloadPreservesExistingFile$' -count=1 -v -timeout 30s
```

Race-enabled HTTPS peer-transfer tests:

```bash
go test -race -tags acceptance ./internal/peerfiles -run '^TestWeek10_(Truncated|Cancelled|Oversized)HTTPSDownloadPreservesExistingFile$' -count=1 -v -timeout 60s
```

Secure deployment status:

```bash
docker compose -f ../compose.secure.yaml ps
```

TLS health checks:

```bash
curl --cacert ../secrets-renewed/ca.crt https://127.0.0.1:8441/healthz
curl --cacert ../secrets-renewed/ca.crt https://127.0.0.1:8442/healthz
curl --cacert ../secrets-renewed/ca.crt https://127.0.0.1:8443/healthz
```

Node failure and recovery:

```bash
docker compose -f ../compose.secure.yaml stop node-a
docker compose -f ../compose.secure.yaml start node-a
docker compose -f ../compose.secure.yaml ps
```

A read-only request was also sent from node-b to retrieve node-c's remote file metadata:

```text
GET https://127.0.0.1:8442/v1/remote-files?peer_id=node-c
```

## Observed results (do not paste expected examples as results)

### Automated verification

The project-wide checks produced the following results:

- Project build: PASSED.
- Full Go test suite: PASSED.
- Acceptance test suite: PASSED.
- Race-enabled acceptance test suite: PASSED.
- Go static analysis: PASSED.
- Go module verification: PASSED; output confirmed `all modules verified`.
- Docker Compose configuration validation completed without an error.
- No race warnings were reported.

### Stale versioned write protection

The actual test output was:

```text
=== RUN   TestPutVersionedRejectsStaleWriteAfterNewerCommit
--- PASS: TestPutVersionedRejectsStaleWriteAfterNewerCommit (0.42s)
PASS
ok      example.edu/6cc545/cw1/internal/storage 2.559s
```

The test paused an older write, committed a newer version and then released the older write. The stale write was rejected with `ErrVersionConflict`. The newer content and metadata remained intact.

### Storage recovery and journal acceptance tests

The normal acceptance run passed all 14 selected tests:

```text
=== RUN   TestRecoverCommittedData
--- PASS: TestRecoverCommittedData (0.00s)
=== RUN   TestRecoverRemovesAbandonedTemporaryFiles
--- PASS: TestRecoverRemovesAbandonedTemporaryFiles (0.00s)
=== RUN   TestRecoverRejectsSymbolicLinks
--- PASS: TestRecoverRejectsSymbolicLinks (0.00s)
=== RUN   TestRecoverHonoursCancelledContext
--- PASS: TestRecoverHonoursCancelledContext (0.00s)
=== RUN   TestRecoverPreservesCW2StateDirectory
--- PASS: TestRecoverPreservesCW2StateDirectory (0.00s)
=== RUN   TestVersionedRecoveryCompletesStagedCommit
--- PASS: TestVersionedRecoveryCompletesStagedCommit (0.25s)
=== RUN   TestVersionedRecoveryCompletesRenamedCommit
--- PASS: TestVersionedRecoveryCompletesRenamedCommit (0.18s)
=== RUN   TestVersionedRecoveryRejectsInvalidJournalFiles
--- PASS: TestVersionedRecoveryRejectsInvalidJournalFiles (0.23s)
=== RUN   TestVersionedRecoveryRejectsMissingStageAndDestination
--- PASS: TestVersionedRecoveryRejectsMissingStageAndDestination (0.16s)
=== RUN   TestVersionedRecoveryRejectsCorruptedDestinationWithoutStage
--- PASS: TestVersionedRecoveryRejectsCorruptedDestinationWithoutStage (0.14s)
=== RUN   TestVersionedRecoveryInitialisesExistingFiles
--- PASS: TestVersionedRecoveryInitialisesExistingFiles (0.09s)
=== RUN   TestVersionedRecoveryPreservesManifestAfterRestart
--- PASS: TestVersionedRecoveryPreservesManifestAfterRestart (0.10s)
=== RUN   TestVersionedRecoveryRejectsMissingManifest
--- PASS: TestVersionedRecoveryRejectsMissingManifest (0.08s)
=== RUN   TestVersionedStoreBlocksReadsUntilRecovery
--- PASS: TestVersionedStoreBlocksReadsUntilRecovery (0.08s)
PASS
ok      example.edu/6cc545/cw1/internal/storage 2.514s
```

The race-enabled run also passed all 14 tests:

```text
PASS
ok      example.edu/6cc545/cw1/internal/storage 2.719s
```

No race warnings were reported.

These tests covered committed-file recovery, abandoned temporary-file cleanup, journal completion, corrupted or missing content, manifest persistence, symbolic-link rejection, cancellation and recovery readiness.

### Stalled TCP frame handling

Actual terminal output:

```text
=== RUN   TestWeek10_ServerClosesStalledTCPFrame
--- PASS: TestWeek10_ServerClosesStalledTCPFrame (0.15s)
PASS
ok      example.edu/6cc545/cw1/internal/ipc 1.624s
```

The test sent an incomplete TCP frame and verified that the server closed the stalled connection without invoking the message callback.

### Runtime cancellation and shutdown

Actual terminal output:

```text
=== RUN   TestWeek10_RunShutsDownAfterRuntimeCancellation
2026/11/28 14:42:30 node=node-test http=127.0.0.1:63130 ready
2026/11/28 14:42:30 event metrics file.added received=0
--- PASS: TestWeek10_RunShutsDownAfterRuntimeCancellation (0.00s)
PASS
ok      example.edu/6cc545/cw1/internal/app 2.250s
```

The test started the application, confirmed that its health endpoint responded, cancelled the runtime context and verified that the application shut down.

### Event bus acceptance and concurrency tests

All seven tests passed with the race detector:

```text
=== RUN   TestTwoSubscribersAndTopics
--- PASS: TestTwoSubscribersAndTopics (0.00s)
=== RUN   TestSlowSubscriberDropsNewest
--- PASS: TestSlowSubscriberDropsNewest (0.00s)
=== RUN   TestCancelAndCloseAreIdempotent
--- PASS: TestCancelAndCloseAreIdempotent (0.00s)
=== RUN   TestPublishCancelCloseConcurrent
--- PASS: TestPublishCancelCloseConcurrent (0.00s)
=== RUN   TestInvalidEventRejected
--- PASS: TestInvalidEventRejected (0.00s)
=== RUN   TestForwardDeliversThenCancels
--- PASS: TestForwardDeliversThenCancels (0.00s)
=== RUN   TestScaffoldAllocation
--- PASS: TestScaffoldAllocation (0.00s)
PASS
ok      example.edu/6cc545/cw1/internal/events  2.089s
```

The tests covered independent subscribers, topic filtering, non-blocking handling of slow subscribers, cancellation, repeated shutdown, concurrent publish/cancel/close operations, invalid events and forwarding cancellation.

### HTTPS peer-transfer failure tests

The normal acceptance tests produced:

```text
=== RUN   TestWeek10_TruncatedHTTPSDownloadPreservesExistingFile
--- PASS: TestWeek10_TruncatedHTTPSDownloadPreservesExistingFile (0.28s)
=== RUN   TestWeek10_CancelledHTTPSDownloadPreservesExistingFile
--- PASS: TestWeek10_CancelledHTTPSDownloadPreservesExistingFile (0.25s)
=== RUN   TestWeek10_OversizedHTTPSDownloadPreservesExistingFile
--- PASS: TestWeek10_OversizedHTTPSDownloadPreservesExistingFile (0.24s)
PASS
ok      example.edu/6cc545/cw1/internal/peerfiles 2.139s
```

The race-enabled run also passed all three tests:

```text
=== RUN   TestWeek10_TruncatedHTTPSDownloadPreservesExistingFile
--- PASS: TestWeek10_TruncatedHTTPSDownloadPreservesExistingFile (0.28s)
=== RUN   TestWeek10_CancelledHTTPSDownloadPreservesExistingFile
--- PASS: TestWeek10_CancelledHTTPSDownloadPreservesExistingFile (0.24s)
=== RUN   TestWeek10_OversizedHTTPSDownloadPreservesExistingFile
--- PASS: TestWeek10_OversizedHTTPSDownloadPreservesExistingFile (0.23s)
PASS
ok      example.edu/6cc545/cw1/internal/peerfiles 2.281s
```

For all three cases, the test reopened the destination file and verified that its previous content and metadata remained unchanged.

### Three-node secure deployment

Before the failure test, Docker Compose reported:

- node-a: Up and healthy
- node-b: Up and healthy
- node-c: Up and healthy

The published HTTPS ports were:

- `127.0.0.1:8441` → node-a
- `127.0.0.1:8442` → node-b
- `127.0.0.1:8443` → node-c

The internal gRPC and private peer HTTPS ports were not published to the host.

### Live TLS and authentication checks

The three TLS health checks returned:

```text
8441 -> {"node_id":"node-a","status":"ok"}
8442 -> {"node_id":"node-b","status":"ok"}
8443 -> {"node_id":"node-c","status":"ok"}
```

Unauthenticated requests to `/v1/peers` returned HTTP 401 on all three nodes. Authenticated reader requests returned HTTP 200 on all three nodes.

Before the failure test, each node reported the other two nodes as online.

### Live three-node failure detection

Node-a was stopped without removing its container or persistent volume.

Observed Docker result:

```text
Container cw2-secure-node-a-1 Stopped
```

After waiting eight seconds, authenticated reader requests to node-b and node-c returned:

**Node-b, port 8442:**

- node-a: offline
- node-c: online
- HTTP 200

**Node-c, port 8443:**

- node-a: offline
- node-b: online
- HTTP 200

Both surviving nodes detected the unavailable node-a while continuing to recognise each other as online.

The membership configuration used a four-second peer TTL. Expiry checks ran every second, and membership announcements were sent every second.

### Communication between surviving nodes

While node-a was stopped, node-b sent an authenticated read-only request to retrieve node-c's remote file metadata.

The response returned HTTP 200 and identified `node-c`. The returned metadata included files originally written by both node-a and node-b.

This verified remote metadata retrieval through the private authenticated gRPC connection. It was a metadata check; the separate file-content replication tests below provide the evidence for actual file transfer.

### Node recovery

Node-a was restarted.

Observed Docker result:

```text
Container cw2-secure-node-a-1 Started
```

Docker Compose then reported all three nodes as Up and healthy.

After a short recovery period, authenticated reader requests to `/v1/peers` returned HTTP 200 on all three nodes. Final membership showed:

- node-a reported node-b and node-c online
- node-b reported node-a and node-c online
- node-c reported node-a and node-b online

This verified that node-a recovered and rejoined the three-node cluster.

### Live file-content replication and recovery

All three containers used separate persistent data volumes. The tests used the authenticated public HTTPS API.

**Replication from node-a to node-b and node-c**

Node-a accepted `cw2-week10-live-transfer-20261128.txt`.

Observed upload result:

- HTTP 201
- Size: 61 bytes
- SHA-256: `4f4bda79e8e183e4bb2af3549ffc4273b8aa33437e5dbbb36233da9568b8d07c`
- Version: 5
- Writer: node-a

The file was downloaded independently from node-b and node-c. Both returned HTTP 200, with a size of 61 bytes and the same SHA-256 hash as the source.

**Replication while node-a was stopped**

While node-a was stopped, node-b accepted `cw2-week10-survivor-transfer-20261128.txt`.

Observed upload result:

- HTTP 201
- Size: 75 bytes
- SHA-256: `8356a9defdb0f0191232105f8c2d81b05575b2ddba900db9a753c16fad4d9aaf`
- Version: 6
- Writer: node-b

Node-c downloaded the file while node-a remained stopped. The download returned HTTP 200, with a size of 75 bytes and the same SHA-256 hash as the node-b source.

This confirmed that the two surviving nodes replicated actual file content without node-a.

**Recovery of node-a**

After node-a restarted, an authenticated request to its `/v1/peers` endpoint returned HTTP 200 and reported node-b and node-c as online.

The survivor file was then downloaded from node-a.

Observed result:

- HTTP 200
- Size: 75 bytes
- SHA-256: `8356a9defdb0f0191232105f8c2d81b05575b2ddba900db9a753c16fad4d9aaf`

Recovered content:

```text
Week 10 survivor test. Source: node-b. Node-a is stopped. Date: 2026-11-28.
```

The recovered hash matched the original node-b hash. This demonstrated content recovery after node-a returned.

## Failure case and diagnosis

Week 10 tested several failure conditions and checked that committed data was protected.

- **Stale versioned write:** An older write was delayed while a newer version was committed. When the older write continued, it was rejected with `ErrVersionConflict`. The newer content and metadata remained intact.
- **Interrupted storage operations:** Recovery tests covered staged and renamed commits, abandoned temporary files, invalid journals, missing files, corrupted destinations and missing manifests. The tests confirmed the expected recovery or rejection behaviour.
- **Stalled TCP frame:** An incomplete frame was sent to the server. The server closed the stalled connection without invoking the message callback.
- **Runtime cancellation:** Cancelling the application context caused the application to shut down successfully.
- **Truncated HTTPS download:** The server advertised a larger response than it sent. The download failed and the existing destination file remained unchanged.
- **Cancelled HTTPS download:** The transfer was cancelled after response data started arriving. The download stopped and the existing destination file remained unchanged.
- **Oversized HTTPS download:** The server sent more bytes than the advertised file size using a chunked response. The download failed and the existing destination file remained unchanged.
- **Node-a failure:** After node-a was stopped, node-b and node-c detected it as offline while remaining online themselves. The surviving nodes continued to communicate.
- **Node recovery:** Restarting node-a allowed it to rejoin the cluster and recover the file written by node-b.

These were expected failure-handling outcomes. The evidence does not show an unresolved test failure in these scenarios.

## Design decision and alternative

The final integration used three separate secure nodes, each with its own persistent data volume. HTTPS was used for the public API, while internal peer communication used authenticated gRPC and private peer HTTPS connections.

The membership mechanism used peer announcements and a four-second TTL to identify unavailable nodes. The live failure test demonstrated that the surviving nodes could continue communicating when node-a was stopped.

Versioned storage rejected stale writes and used recovery journals to handle interrupted commit operations. The HTTPS peer-download tests also checked the response size and transfer outcome before replacing existing committed content. This helped prevent incomplete or oversized downloads from replacing valid files.

The live replication tests demonstrated that files could be transferred between nodes, including between node-b and node-c while node-a was unavailable. After node-a restarted, it recovered the survivor file.

An alternative would be to rely only on each node's local storage and expose remote metadata without transferring file contents. The live file-download and hash comparisons provided evidence of actual content replication rather than metadata-only communication.

## Remaining limitations

- The certificates and shared JWT signing key are development credentials for the coursework environment, not production credentials.
- Membership replay-protection state is persisted locally. Active peer registrations are maintained in memory and refreshed through announcements.
- Message and event state is not maintained as a fully replicated, durable history.
- The live tests verified file-content replication from node-a to node-b and node-c, replication from node-b to node-c while node-a was stopped, and recovery of that file by node-a after restart. They did not cover every possible network failure or concurrent conflict across all nodes.
- The Docker failure test covered the loss and recovery of node-a while node-b and node-c remained running. It did not simulate simultaneous failures of multiple nodes.
- Storage recovery tests simulated interrupted filesystem states, including staged and renamed journal operations. They did not simulate a physical power failure or prove recovery under every filesystem or hardware failure.
- The HTTPS transfer tests covered truncated, cancelled and oversized responses. They do not establish that every possible network failure has been tested.

## Sources and AI-use disclosure

I used the supplied CW2 coursework brief, Week 10 workbook, integration guidance and project materials.

ChatGPT assisted with explanations. I ran the commands and checked the reported results.

## Additional deterministic conflict-resolution verification (10 December 2026)

This additional runtime check was completed after the historical `week10` tag. It was run against the uncommitted working tree recorded in the transcript, not against the historical tagged commit.

**Command actually executed:**

```bash
CW2_CONFLICT_TRANSCRIPT=evidence/week10/conflict-run-final-acceptance-7.txt CW2_TEST_BASE_PORT=18641 bash scripts/week10-conflict-check.sh
```

**Transcript:** `evidence/week10/conflict-run-final-acceptance-7.txt`

**Observed results:**

- Run A started node-b before node-c. All three nodes converged on node-c version-5 content.
- Run B started node-c before node-b. All three nodes converged on node-c version-5 content.
- All three nodes finished with version 5, writer `node-c`, and SHA-256 `929dbd483c4b69ec128a78b4f3a54d1b08bb9bc5ea3761e93e3245c76d4ab3cf`.
- Additional anti-entropy checks confirmed convergence in both runs.
- `TestPlanSelectsHigherVersionAndWriterID` passed, including higher-version precedence and higher writer-ID precedence at equal versions.
- `TestPlanRejectsEquivocation` passed.
- Both Compose projects stopped and their containers and networks were removed without deleting their named data volumes.
- `bash -n scripts/week10-conflict-check.sh` and `git diff --check` passed.

The run used host ports 18641–18643. The old `cw2-conflict-port18541_data-b` volume was preserved and was not reused by either scenario.

This is additional working-tree verification. It does not change the historical `week10` tag or its commit hash.
## Additional final-acceptance conflict verification (11 December 2026)

This verification was completed after the historical `week10` tag. It
used the uncommitted working tree based on
`ec602d6c3102edc22dcefbe15561f7977ce623cf`.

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

- Both conflict arrival orders converged on node-c version-5 content.
- The selected content had SHA-256
  `929dbd483c4b69ec128a78b4f3a54d1b08bb9bc5ea3761e93e3245c76d4ab3cf`.
- Higher-version precedence, equal-version writer-ID precedence and
  equivocation tests passed.
- The final acceptance run completed, including the conflict checks.
- Conflict containers and networks were removed; named data volumes
  were retained.

**Transcripts:**

- `evidence/final/acceptance-run-complete-20261211.txt`
- `evidence/week10/conflict-run-final-acceptance-complete-20261211.txt`

Staticcheck was not run because installation was blocked by the Go module
proxy. This is post-tag working-tree verification; it does not alter the
historical `week10` tag. No final commit, push, tag or archive was created.
