# Week 9 evidence record

**Student number:** 100874830

**Week:** Week 9 — Secure deployment and communication

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `week09`

**Commit hash:** `fcec228071dfb74ca17b84efd0146890914cead1`

**Test environment:** macOS 14.5, Intel x86_64, Go 1.27.1, Docker Desktop.

**Compose file:** `compose.secure.yaml`

**Deployment services:** `node-a`, `node-b` and `node-c`.

**Historical scope:** This record describes the security implementation and tests at the Week 9 development stage. Features added during Week 10, including persistent membership replay watermarks and versioned file reconciliation, are documented separately in the Week 10 evidence and are not attributed to Week 9.

## Commands actually executed

The following commands and checks are recorded in the Week 9 evidence.

**Secure deployment:**

- `docker compose -f compose.secure.yaml ps`

**HTTPS health check:**

- `curl --cacert secrets-renewed/ca.crt -i https://localhost:8441/healthz`

**Automated Go verification:**

- `go test ./... -count=1`
- `go test -tags=acceptance ./... -count=1`
- `go test -race ./... -count=1`
- `go test -race -tags=acceptance ./... -count=1`
- `go build ./...`
- `go vet ./...`
- `go mod verify`

Docker Compose configuration validation, secure image builds, and the Dockerfile test and acceptance targets were also executed. Their exact command lines should be retained in the supporting terminal evidence if available.

## Observed results

**Secure deployment**

- The three services were `node-a`, `node-b` and `node-c`.
- All three secure containers were running and healthy when the status was checked.
- Host port `8441` mapped to node-a's container port `8443`.
- Host port `8442` mapped to node-b's container port `8443`.
- Host port `8443` mapped to node-c's container port `8443`.
- The deployment used a private Docker network.
- Only the public HTTPS API ports were published to the host.
- Internal gRPC port `9443` and private peer HTTPS port `9444` were not published to the host.

**TLS and public API verification**

- The public API used HTTPS with certificates signed by the lab certificate authority.
- The client verified the server certificate using the CA certificate.
- The health request to `https://localhost:8441/healthz` returned HTTP 200 OK.
- The health endpoint remained accessible without a JWT for liveness checks.
- A protected request without a bearer token returned HTTP 401 Unauthorized.
- A request using a valid reader token returned HTTP 200 OK.
- A reader token attempting a write request returned HTTP 403 Forbidden.
- A writer-token request reached the relevant API handler. The duplicate peer registration test returned HTTP 409, confirming that the request passed authorisation and reached duplicate validation.
- Tokens and private keys were excluded from the evidence.

**JWT authentication**

- JWTs used HS256.
- Validation covered issuer, audience, expiry, not-before time, subject and role.
- The configured roles were `reader` for read-only API requests and `writer` for write API requests.
- Missing or invalid tokens were rejected with HTTP 401.
- A valid token without the required role was rejected with HTTP 403.

**Mutual TLS verification**

- The gRPC service used TLS client-certificate verification.
- The service checked the verified peer identity when authorising remote metadata requests.
- The gRPC service also applied JWT authentication.
- The private peer HTTPS listener used mutual TLS on port `9444`.
- A live request to the private peer endpoint without a client certificate was rejected during the TLS handshake with `certificate required`.
- The gRPC metadata endpoint returned the expected remote node identity.

**Peer file-transfer tests**

- The peer file-transfer helper used mutual TLS.
- Unit tests verified upload and download, including file content, size and SHA-256 validation.
- The gRPC `ListFiles` operation returned metadata; it did not transfer file contents.

**Automated verification**

- The normal Go test suite passed.
- The acceptance test suite passed.
- The race-enabled Go test suite passed.
- The race-enabled acceptance suite passed.
- `go build ./...` completed without errors.
- `go vet ./...` completed without errors.
- `go mod verify` confirmed that all modules were verified.
- No race errors were reported.
- Docker Compose configuration validation and secure image builds completed successfully.
- The Dockerfile test and acceptance targets built successfully and ran the race-enabled Go test suites in the Docker build environment.

## Failure case and diagnosis

A request to the private peer HTTPS endpoint without a client certificate was rejected during the TLS handshake with the message `certificate required`.

This was an expected security rejection. The private peer listener required a client certificate, so a request without one could not establish the authenticated TLS connection.

The public API authentication checks also produced the expected rejection responses. A request without a bearer token returned HTTP 401, while a reader token attempting a write request returned HTTP 403. A duplicate peer registration using a writer token returned HTTP 409 after passing authorisation and reaching duplicate validation.

These results demonstrate different stages of request handling: authentication, role authorisation, TLS client-certificate verification and application-level validation.

## Design decision and alternative

The secure deployment uses `compose.secure.yaml` to run three Go nodes with HTTPS, JWT authentication and mutual TLS for private peer communication.

The public API uses TLS certificates signed by the lab certificate authority. Clients verify the server certificate against the CA certificate. JWT authentication provides application-level access control, with separate reader and writer roles. The health endpoint remains accessible without a JWT for liveness checks.

The gRPC service verifies client certificates and checks the authenticated peer identity when authorising remote metadata requests. It also applies JWT authentication. The private peer HTTPS listener uses mutual TLS on port `9444`.

An alternative would be to rely only on the private Docker network and plaintext internal communication. The Week 9 implementation instead uses TLS and certificate identity verification for private peer communication. Docker network isolation limits network exposure, while mTLS provides peer authentication.

The peer file-transfer helper was tested independently using mTLS. The gRPC `ListFiles` operation continued to provide metadata rather than file contents. The complete automatic versioned reconciliation and file-fetching workflow was added later in Week 10.

## Remaining limitations

The certificates and shared JWT signing key were development credentials for the closed coursework environment, not production credentials.

At this stage, active peer registrations and message/event state were held in memory. The file catalogue was rebuilt from files in the configured data directory during startup recovery.

The peer file-transfer helper had been tested, but the complete automatic versioned reconciliation and file-fetching workflow was not yet part of the Week 9 implementation. Persistent membership replay protection and versioned reconciliation were added later and are documented in Week 10.

The Week 9 unit tests for file transfer did not establish that a complete live file-replication workflow between the deployed nodes had been tested at that stage.

## Sources and AI-use disclosure

I consulted the supplied Week 9 coursework integration guide and related project materials.

ChatGPT assisted with explanations. I ran the commands and checked the reported results.

## Post-tag TLS 1.3 and security verification — 11 December 2026

This verification was completed after the historical `week09` tag. It
used the uncommitted working tree based on commit
`ec602d6c3102edc22dcefbe15561f7977ce623cf`. It is additional evidence
and does not change the historical Week 9 commit.

**Command actually executed:**

`CW2_WEEK09_TRANSCRIPT=evidence/week09/compose-secure-tls13-finalcheck-20261211.txt bash scripts/week09-security-check.sh`

**Transcript:** `evidence/week09/compose-secure-tls13-finalcheck-20261211.txt`

**Observed results:**

- All three secure nodes became healthy.
- HTTPS health checks returned HTTP 200. Plain HTTP requests were rejected.
- The public API rejected an untrusted server CA.
- TLS 1.3 connections succeeded; connections forced to TLS 1.2 were rejected.
- The private peer listener rejected missing client certificates, untrusted CA certificates and hostname mismatches.
- A registered peer client certificate was accepted.
- Missing, forged, expired, wrong-audience, wrong-issuer and malformed JWTs were rejected. Basic authentication was also rejected.
- A reader token was denied write access. A writer token successfully uploaded a file; the response reported four deliveries and zero drops.
- Remote peer metadata requests succeeded.
- Missing required JWT and TLS configuration prevented node startup with the expected configuration errors.
- The log check found no matching credential material.
- The test containers and network were removed without deleting persistent data volumes.

These results verify the TLS 1.3 minimum and additional security checks in
the tested working-tree state. They must not be attributed to the historical
`week09` tag.
