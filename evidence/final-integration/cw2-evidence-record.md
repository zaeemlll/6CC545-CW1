# CW2 — Final integration evidence record

## Scope

This record summarises the final integration and acceptance checks for the CW2 three-node distributed file service. Detailed Week 10 test output and live test steps are retained in `evidence/week10/evidence-record.md`. Week 8 Docker checks are retained in the supporting Week 8 evidence files.

The existing `evidence-record.md` in this directory is historical CW1 evidence and has not been replaced.

## Commands executed

### From the `source` directory

    go build ./...
    go test ./... -count=1 -timeout 60s
    go test -tags acceptance ./... -count=1 -timeout 120s
    go test -race -tags acceptance ./... -count=1 -timeout 180s
    go vet ./...
    go mod verify
    docker compose -f ../compose.secure.yaml config --quiet

### From the project root

    docker build --target test -f Dockerfile .
    docker build --target acceptance -f Dockerfile .

### Live deployment checks

The secure three-node deployment and live checks are recorded in the Week 10 evidence. These included:

- Checking the three containers with Docker Compose.
- Checking each node's HTTPS health endpoint using the lab CA certificate.
- Testing JWT authentication and reader/writer permissions.
- Checking peer failure detection when node-a was stopped.
- Checking communication between the surviving nodes.
- Restarting node-a and checking its recovery.
- Verifying file-content replication and recovery across the nodes.

## Observed results

- Go build, unit tests, acceptance tests, race-enabled acceptance tests, `go vet` and `go mod verify` passed.
- Secure Docker Compose configuration validation passed.
- Both Docker test and acceptance image builds completed successfully.
- The three-node secure deployment became healthy.
- HTTPS health checks returned HTTP 200 for all three nodes.
- JWT authentication and role checks produced the expected results.
- Private peer communication used mutual TLS.
- The live failure-detection, surviving-node communication and node-recovery checks passed.
- Live file-content replication and recovery checks passed.

The detailed test output, commands and observed responses are recorded in `evidence/week10/evidence-record.md`.

## Failure cases and limitations

The test suite includes checks for stale versioned writes, interrupted storage recovery, stalled TCP frames, runtime cancellation, event-bus concurrency and failed or incomplete HTTPS peer downloads. The recorded tests passed.

The live node-failure test stopped node-a while the other two nodes remained running. It does not prove behaviour for every possible network partition or simultaneous multi-node failure.

The live replication checks cover the scenarios recorded in Week 10. They do not establish that every possible concurrent conflict or failure sequence has been tested. Message and event history is not a fully replicated, durable history.

Storage recovery tests simulate interrupted filesystem states; they are not physical power-loss tests across all filesystems and hardware.

Development certificates and the shared JWT signing key are for the closed coursework environment only. Secret files and private keys must not be included in the submission.

## Final result

The recorded Go checks, Docker image builds, secure three-node deployment and Week 10 live integration checks passed. The implementation provides authenticated HTTPS client access, mutual-TLS peer communication, persistent file storage, membership replay protection and versioned file reconciliation.

This evidence records the checks performed; it is not a claim of complete test coverage.

## Related evidence

- `evidence/week08/evidence-record.md`
- `evidence/week08/docker-environment.md`
- `evidence/week08/go-quality-checks.md`
- `evidence/week08/storage-recovery.md`
- `evidence/week09/evidence-record.md`
- `evidence/week10/evidence-record.md`
