# 6CC545 CW2 — Distributed Applications and Web Services

## Project overview

This project implements a distributed file service in Go. The CW2 deployment runs three nodes that communicate over a private Docker network.

The secure deployment provides HTTPS for client requests, JWT authentication for the public API, mutual TLS for private peer communication, persistent file storage, peer membership, and versioned file reconciliation.

The repository also includes non-secure local development scripts and a separate three-node development deployment. These are for testing and should not be confused with the secure deployment.

## Prerequisites

- Go 1.23 or later for local development.
- Git.
- Docker Engine and the Docker Compose plugin.
- A POSIX-compatible shell for the `.sh` scripts.
- `curl` for HTTP checks.
- PowerShell for the `.ps1` scripts on Windows.

The Dockerfile currently uses `golang:1.27.3-bookworm` for its build image and `debian:bookworm-slim` for its runtime image. Teaching-team approval of the Go image is still pending.

## Get the project

Clone the repository and move into its root directory. Replace the placeholder with the repository URL:

    git clone <repository-url>
    cd 6CC545-CW1

## Build and test

Run these commands from the project root:

    cd source
    go build ./...
    go test ./... -count=1 -timeout 20s
    go test -race ./... -count=1 -timeout 30s
    go test -race -tags acceptance ./... -count=1 -timeout 120s
    go vet ./...
    go mod verify

The acceptance tests use the `acceptance` build tag and must be run separately from the normal test suite.

Alternatively, run the standard build, test and vet checks from the project root:

    sh source/scripts/check.sh

On Windows, use PowerShell:

    .\source\scripts\check.ps1

The check scripts do not replace the separately tagged acceptance-test command.

## Secure three-node deployment

The secure deployment uses `compose.secure.yaml`. It starts three nodes with HTTPS, JWT authentication for public API requests, and mutual TLS for private peer communication.

### Certificates and JWT signing key

The Compose file expects development credentials in the `secrets-renewed` directory. If setting up a fresh checkout, run this command from the project root:

    cd source && go run ./cmd/devcert -out ../secrets-renewed

The generator refuses to overwrite an existing output directory. Do not run it against a directory that already contains credentials. The generated CA certificate is valid for seven days and the node certificates are valid for 48 hours. When they expire, generate fresh credentials in a new directory and update the Compose file's credential mount paths to match.

The generated directory is local development material. Do not commit or submit private keys, certificates, or JWT signing keys.

### Start the deployment

Run these commands from the project root:

    docker compose -f compose.secure.yaml config --quiet
    docker compose -f compose.secure.yaml up --build -d
    docker compose -f compose.secure.yaml ps

To follow the logs:

    docker compose -f compose.secure.yaml logs -f

The three public HTTPS endpoints are:

- Node A: `https://127.0.0.1:8441`
- Node B: `https://127.0.0.1:8442`
- Node C: `https://127.0.0.1:8443`

The containers also use internal gRPC port `9443` and private peer HTTPS port `9444`. These internal ports are not published on the host.

Each node has its own persistent Docker volume. The secure Compose configuration stores application files under `/data/files` inside each container.

### Check node health

The `/healthz` endpoint is public and does not require a JWT. Run these commands from the project root:

    curl --cacert secrets-renewed/ca.crt https://127.0.0.1:8441/healthz
    curl --cacert secrets-renewed/ca.crt https://127.0.0.1:8442/healthz
    curl --cacert secrets-renewed/ca.crt https://127.0.0.1:8443/healthz

A healthy node returns JSON containing its node ID and `"status":"ok"`.

The `/readyz` endpoint is protected by JWT authentication in secure mode.

### Generate JWTs and access the public API

The public API uses bearer tokens. The supported roles are `reader` and `writer`. A reader token can access read operations; write operations require a writer token.

Generate a reader token and use it to check the status endpoint. Run these commands from the project root:

    TOKEN=$(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key -role reader -sub demo-reader)
    curl --cacert secrets-renewed/ca.crt -H "Authorization: Bearer $TOKEN" https://127.0.0.1:8441/v1/status
    unset TOKEN

Generate a writer token when you need to make an authenticated write request:

    TOKEN=$(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key -role writer -sub demo-writer)

Use the writer token to update the node status. The accepted values are `healthy` and `degraded`:

    curl --cacert secrets-renewed/ca.crt -X POST https://127.0.0.1:8441/v1/status -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"status":"degraded"}'

The successful response contains the updated status. To restore the original status:

    curl --cacert secrets-renewed/ca.crt -X POST https://127.0.0.1:8441/v1/status -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"status":"healthy"}'

Clear the token from the shell when you have finished:

    unset TOKEN

Do not paste generated tokens into source files, documentation, evidence records, or version control.

The token generator defaults to a five-minute lifetime. It supports lifetimes from one second to fifteen minutes. Tokens use HS256 and the configured issuer `cw2-lab` and audience `cw2-api`.

### Public API routes

The public API is served over HTTPS in the secure deployment. Except for `GET /healthz`, requests require a valid bearer token.

| Route | Method | Purpose |
|---|---|---|
| `/healthz` | GET | Public health check |
| `/readyz` | GET | Protected readiness check |
| `/v1/status` | GET, POST | Read or update node status |
| `/v1/peers` | GET, POST | List or register peers |
| `/v1/files` | GET | List stored file metadata |
| `/v1/files/{filename}` | GET, POST | Download or upload a file |
| `/v1/messages` | GET | Read available messages |
| `/v1/remote-files?peer_id={id}` | GET | Fetch remote file metadata through gRPC |
| `/v1/events` | POST | Submit an event |

The private peer HTTPS API is separate from the public API. It provides peer announcement, membership and file-transfer endpoints. It requires mutual TLS authentication.

Stored files are limited to 10 MiB. File transfers include size and SHA-256 checks so that received content can be verified.

## Optional non-secure three-node deployment

The repository also provides `compose.yaml` for a three-node development deployment. This configuration uses plain HTTP and does not provide the JWT and TLS protections of `compose.secure.yaml`. Use it only in a controlled development environment.

Start it from the project root:

    docker compose -f compose.yaml config --quiet
    docker compose -f compose.yaml up --build -d
    docker compose -f compose.yaml ps

The node endpoints are:

- Node A: `http://127.0.0.1:8081`
- Node B: `http://127.0.0.1:8082`
- Node C: `http://127.0.0.1:8083`

Check readiness:

    curl http://127.0.0.1:8081/readyz
    curl http://127.0.0.1:8082/readyz
    curl http://127.0.0.1:8083/readyz

This deployment uses separate named data volumes for the three nodes.

## Optional two-node local development

For the earlier local development setup, run the node scripts from the project root in separate terminal windows.

The local development ports are:

| Service | Node A | Node B |
|---|---:|---:|
| HTTP | `127.0.0.1:8081` | `127.0.0.1:8082` |
| TCP | `127.0.0.1:7001` | `127.0.0.1:7002` |
| UDP | `127.0.0.1:7101` | `127.0.0.1:7102` |
| gRPC | `127.0.0.1:9091` | `127.0.0.1:9092` |

Start the nodes in separate terminal windows:

    sh source/scripts/run-node-a.sh

    sh source/scripts/run-node-b.sh

These scripts build and start Node A and Node B using local development ports. They do not start the secure three-node deployment.

## Stop and clean up

Stop the secure deployment while keeping its named data volumes:

    docker compose -f compose.secure.yaml down

Remove the secure deployment and its named data volumes:

    docker compose -f compose.secure.yaml down -v

Stop the non-secure development deployment:

    docker compose -f compose.yaml down

Remove its named data volumes as well:

    docker compose -f compose.yaml down -v

The `down -v` commands delete the corresponding Docker volumes and the data stored in them. Use them only when you intend to remove that data.

## Storage, membership and reconciliation

In secure mode, each node stores files persistently. File content is checked using its declared size and SHA-256 digest before it is accepted.

Peer membership uses authenticated announcements. The membership table supports up to 128 peers and uses a four-second expiry period for active registrations. Replay watermarks are persisted under `.cw2-state` in the node's data directory.

The reconciliation process checks registered peers periodically. It retrieves remote file metadata through gRPC and downloads selected file content through the private mutual-TLS peer API.

When two versions of a file conflict:

1. The higher logical version takes precedence.
2. If versions are equal, the higher lexical writer ID takes precedence.
3. If the same writer and version identify different content, the service treats this as equivocation and rejects the conflicting content.

## Known limitations and development notes

- The development certificates and JWT signing key are for controlled lab use, not production deployment.
- The event bus uses bounded in-memory queues. Event delivery is not a durable event-history service.
- The non-secure Compose deployment and local node scripts do not provide the security protections of the secure deployment.
- The Dockerfile's Go base image still requires confirmation against the teaching team's approved version.
- The public `/v1/remote-files` endpoint returns remote file metadata. File content is transferred separately through the private peer file-transfer endpoint.

## Repository layout

- `source/` — Go application, packages, tests and command-line tools.
- `source/scripts/` — build checks, code generation and local node scripts.
- `compose.yaml` — non-secure three-node development deployment.
- `compose.secure.yaml` — secure three-node deployment.
- `evidence/` — weekly development and testing evidence.
