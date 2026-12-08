# Week 8 evidence record

**Student number:** 100874830

**Week:** Week 8 — Docker deployment and storage evidence

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `week08`

**Commit hash:** `c12e5abcc890894b80462cb9196a01afd3ae18e5`

**Test environment:** macOS 14.5, Intel x86_64, `go1.27.1 darwin/amd64`, Docker client and Engine 29.9.3, Docker Compose v5.7.0, `CGO_ENABLED=1`.

**Docker deployment:** Three services: `node-a`, `node-b` and `node-c`.

**Scope:** This record covers the non-secure Week 8 Docker Compose deployment, Go quality checks and storage recovery tests. The detailed supporting evidence is in `docker-environment.md`, `go-quality-checks.md` and `storage-recovery.md`. HTTPS, JWT and mTLS were introduced and tested separately in Week 9.

## Commands actually executed

The following commands are recorded in the supporting Week 8 evidence.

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

## Observed results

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

**Go and Docker checks**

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

The Docker build output recorded during the final review showed both targets finishing successfully.

## Failure case and diagnosis

The storage isolation test returned HTTP 404 when node-b was asked for a file uploaded only to node-a. This confirmed that the nodes had separate storage at this stage. The file was not automatically replicated between the nodes.

The peer availability test returned HTTP 503 with `peer_unavailable` while node-b was stopped. After node-b restarted, the remote metadata request succeeded with HTTP 200.

These were expected test outcomes rather than unresolved failures. The local storage and service on the other nodes remained separate from the unavailable peer.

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
