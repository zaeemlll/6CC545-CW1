# Week 8 evidence record

> **Historical Docker evidence: UNVERIFIED.** The earlier Docker
> records below describe a previous environment and run whose execution
> cannot be independently confirmed. A separate Docker rerun on
> 9 December 2026 was executed and is documented in the
> [verified rerun section](#verified-docker-rerun--9-december-2026),
> with its full transcript in `compose-run.txt`. The Go quality
> results are recorded separately in `go-quality-checks.md`.

**Student number:** 100874830

**Week:** Week 8 — Docker deployment and storage evidence

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `week08`

**Commit hash:** `c12e5abcc890894b80462cb9196a01afd3ae18e5`

**Test environment:** macOS 14.5, Intel x86_64, `go1.27.1 darwin/amd64`, Docker client and Engine 29.9.3, Docker Compose v5.7.0, `CGO_ENABLED=1`.

**Docker deployment:** Three services: `node-a`, `node-b` and `node-c`.

**Scope:** This record preserves the historical Week 8 Docker Compose and storage-recovery account alongside the Go quality-check record. Docker execution is unverified; the Docker outcomes below are not presented as confirmed test results. Go quality results are documented separately in `go-quality-checks.md`. HTTPS, JWT and mTLS were introduced and tested separately in Week 9.

## Week 8 command record

The following commands are listed in the historical Week 8 records. Execution of the Docker commands cannot be independently confirmed. The Go quality-check commands and their recorded results are documented separately in `go-quality-checks.md`.

**Docker Compose commands:**

- `docker compose config --quiet`
- `docker compose config --services`
- `docker compose build`
- `docker compose up -d`
- `docker compose ps`
- `docker compose restart node-a`
- `docker compose down`
- `docker volume ls`

**Go quality checks:**

- `go test -count=1 -timeout 30s ./...`
- `go test -count=1 -timeout 60s -tags=acceptance ./...`
- `go test -race -count=1 -timeout 30s ./...`
- `go test -race -count=1 -timeout 120s -tags=acceptance ./...`
- `go vet ./...`
- `go build ./...`
- `go mod verify`
- `gofmt -l` over the Go source files
- `git diff --check`

**Docker test targets:**

- `docker build --target test -f Dockerfile .`
- `docker build --target acceptance -f Dockerfile .`

## Docker outcomes stated in the historical record (execution unverified)

**Docker deployment and networking**

- Compose configuration validation completed successfully.
- The three services were `node-a`, `node-b` and `node-c`.
- All three containers started and became healthy.
- Host ports 8081, 8082 and 8083 mapped to container port 8080.
- Health and readiness checks returned HTTP 200.
- The six directed HTTP reachability checks between the nodes succeeded over the private Docker network.
- A temporary gRPC client successfully requested metadata from node-b.

**Storage and recovery**

- Each node used a separate named Docker volume mounted at `/data`.
- A 35-byte file uploaded to node-a remained available after `docker compose restart node-a`.
- The recovered file matched the original byte-for-byte.
- The original and recovered SHA-256 values matched: `8246babb2456aa456df9ec9f5024cc7ca3562c86b1f9c94fabced72671f0f653`.
- A separate local storage test confirmed recovery of file content and metadata after a graceful shutdown and restart.
- The named Docker volumes remained after `docker compose down` without the `-v` option.

**Peer behaviour**

- The remote metadata request returned HTTP 200 when node-b was available.
- A file uploaded only to node-a was not found on node-b. The request returned HTTP 404 with `file_not_found`, as expected for separate node storage at this stage.
- When node-b was stopped, the remote metadata request returned HTTP 503 with `peer_unavailable`.
- After node-b was restarted, the remote metadata request returned HTTP 200.

**Go quality checks (recorded separately)**

- The normal Go tests passed.
- The acceptance tests passed.
- The race tests passed.
- The race-enabled acceptance tests passed.
- `go vet ./...` completed successfully.
- `go build ./...` completed successfully.
- `go mod verify` completed successfully.
- The Go formatting and whitespace checks passed.
- The Docker test and acceptance targets built successfully.
- The Docker test target ran `CGO_ENABLED=1 go test -race ./... -count=1 -timeout 60s`.
- The Docker acceptance target ran `CGO_ENABLED=1 go test -race -tags=acceptance ./... -count=1 -timeout 120s`.

The supporting record states that both Docker targets finished successfully; this outcome is unverified.

## Historical failure scenarios (execution unverified)

The storage isolation test returned HTTP 404 when node-b was asked for a file uploaded only to node-a. This confirmed that the nodes had separate storage at this stage. The file was not automatically replicated between the nodes.

The peer availability test returned HTTP 503 with `peer_unavailable` while node-b was stopped. After node-b restarted, the remote metadata request succeeded with HTTP 200.

The historical record describes these as expected outcomes rather than unresolved failures. Because Docker execution is unverified, these outcomes cannot be independently confirmed.

## Design decision and alternative

The Week 8 deployment uses Docker Compose to run three separate Go application containers: `node-a`, `node-b` and `node-c`. Each node has its own named Docker volume mounted at `/data`, so its stored files are independent of the other nodes' storage.

The containers communicate over a private Docker network. The host publishes the client HTTP API through ports 8081, 8082 and 8083, mapped to container port 8080. Health and readiness checks are used to check the running services.

The separate named volumes allow a node's files to remain available after its container is restarted or the Compose deployment is stopped without removing the volumes. The recovery test compared the original and recovered file content and SHA-256 digest.

An alternative would be to use one shared storage volume for all three containers. The Week 8 deployment instead uses separate volumes to preserve independent node storage. This also means that a file stored on one node is not automatically available on another node at this stage.

The remote gRPC request retrieves metadata from a peer; it does not transfer or replicate file contents. HTTPS, JWT and mTLS were not part of this Week 8 deployment and were addressed in Week 9.

## Remaining limitations

- The Week 8 deployment used plaintext HTTP. HTTPS, JWT and mTLS were introduced and tested later.
- The storage tests covered graceful recovery and Docker named-volume persistence, not physical disk corruption or recovery after deleting the volumes.
- The Week 8 isolation test did not demonstrate automatic file replication.
- Successful gRPC metadata retrieval did not demonstrate file-content replication.
- The recorded Docker image identifiers were local image identifiers, not proof of publication to a remote registry.
- The supporting Docker evidence records that teaching-team approval of the Go build image remained outstanding.
- The Week 8 results describe the non-secure deployment at that development stage and should not be presented as evidence of the later Week 9 security implementation.

## Sources and AI-use disclosure

I consulted the Week 8 supporting evidence records: `docker-environment.md`, `go-quality-checks.md` and `storage-recovery.md`.

## Verified Docker rerun — 9 December 2026

A later Docker run was executed from the submission root. Its complete
command output is retained in `compose-run.txt`. This run is separate
from the historical Intel Mac results above.

**Recorded environment:**

- Docker client and Engine: 29.10.1
- Engine platform: linux/arm64
- Docker Compose: v5.8.1
- Go build image: `golang:1.27.3-bookworm`
- Go image digest:
  `sha256:dc0963f32053e4bc451d24d87e3892d42d01021b61f093e98eb95c0352bb84b0`
- Run timestamp: 2026-12-09T23:16:32Z
- Working-tree commit at the time: `ec602d6c3102edc22dcefbe15561f7977ce623cf`

**Commands and observed results:**

- Docker version and Compose version checks completed successfully.
- The deployment scaffold probe reported three healthy services.
- The Docker test target completed `go test -race ./...` successfully.
- The real three-node Compose images built successfully.
- Compose configuration validation passed.
- Node A, node B and node C became healthy.
- All three `/healthz` endpoints returned the expected node identity.
- The remote metadata request from node A to node B returned HTTP 200.
- Uploading `w8.txt` to node A returned a file record with size 22
  and SHA-256
  `f5415303ab0bba20fd7e3ec9744d3b1477dbac0d13f836bb987b6c0d8cce97c0`.
- The upload response reported three event deliveries and zero drops.
- Node B's file list was empty before synchronisation.
- When node B was stopped, node A remained healthy and the remote
  request returned HTTP 503 with `peer_unavailable`.
- After node B restarted, all three services became healthy.
- The uploaded file remained available on node A after all containers
  were stopped and started again. Its SHA-256 matched the upload.
- The file remained available after `docker compose down` followed
  by `docker compose up -d`. Its SHA-256 still matched.
- The final normal shutdown completed without deleting named volumes.
- The three volumes `cw2-lab_data-a`, `cw2-lab_data-b` and
  `cw2-lab_data-c` remained present.

**Limitations of this rerun:**

- The empty node-B file list was observed before synchronisation;
  this run does not establish successful file-content replication.
- Event delivery does not by itself prove that file contents were
  replicated to every node.
- The run verifies persistence across container and Compose
  restarts, not recovery after deleting volumes or physical disk failure.

The results in this section are supported by the actual
`compose-run.txt` transcript. They do not retrospectively verify
the earlier historical Docker records.
