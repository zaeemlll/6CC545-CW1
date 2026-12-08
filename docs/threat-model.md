# Threat model (CW2, secure profile)

This threat model covers the secure deployment in `compose.secure.yaml`: three nodes (Node A, Node B and Node C, containers `node-a`, `node-b` and `node-c`) with `SECURITY_MODE=required`.


The red numbers in the architecture diagram identify the trust boundaries described in Section 2:

- **1** — the client API connection.
- **2** — communication between nodes.
- **3** — secrets supplied to each container.
- **4** — file storage on each node.

The cleartext profiles are intended for the closed lab only:

- CW1 loopback mode;
- the Week 8 `compose.yaml` deployment.

The controls below describe the secure profile. The evidence references point to files that are present in this repository. A passing test demonstrates the tested case only; it is not proof against every possible attack or failure.

## 1. Assets requiring protection

| Asset | Where it lives | Why it matters |
|---|---|---|
| Stored files | Each node's `DATA_DIR/files` on its own volume (`data-a`, `data-b`, `data-c`) | User data must not be read without permission or replaced without detection |
| Version records and SHA-256 digests | `DATA_DIR/state/versions.json`, also represented in the peer catalogue | Peers use these records to decide what to fetch and accept |
| Membership state | Active membership in node memory; incarnation record in `node.json`; replay watermarks in `DATA_DIR/state/watermarks.json` | False or stale membership information could affect peer communication |
| Node private keys | `secrets-renewed/node-*/server.key`, mounted read-only into the corresponding service | Anyone holding a node key may be able to act as that node |
| CA private key | `secrets-renewed/ca.key`, stored on the host and not mounted into a node | Anyone holding it could issue trusted certificates |
| JWT key (HS256) | `secrets-renewed/jwt.key`, mounted into every node | It verifies tokens, but its holder can also create tokens |
| Bearer tokens | Client memory and `Authorization` headers | A stolen token can be reused until it expires |
| Availability | The three node processes | Users need a working node; the tested single-node failure scenario does not cover every possible failure combination |
| Diagnostics and logs | `GET /v1/diagnostics` and container logs | These can reveal peer, file and failure information and must not expose credentials |

## 2. Trust boundaries

| Port | Listener | Protection | Reachable from |
|---|---|---|---|
| 8443 (host ports 127.0.0.1:8441, 8442 and 8443) | Client API | TLS 1.3 server certificate and JWT role | Host only |
| 9444 | Peer HTTPS | Mutual TLS, allow-list and token bound to the certificate identity | Compose network |
| 9443 | gRPC | Mutual TLS, authentication interceptor and token bound to the certificate identity | Compose network |

The four boundaries are:

- **1. Host to client API.** TLS 1.3 protects the connection. Every route except `/healthz` requires a bearer token with the appropriate role. Client users do not need a client certificate.

- **2. Node to node.** Mutual TLS is used by the peer HTTPS listener and gRPC. The caller must be on `PEER_ALLOWLIST` and must provide a token whose subject matches its certificate identity.

- **3. Host to container.** The client API is published on host loopback addresses. Secrets are supplied through Compose file-backed secrets and mounted read-only. This does not mean that the files are encrypted at rest. The container runs as user 65532 with a read-only root filesystem.

- **4. Process to disk.** Files are written under `DATA_DIR` through temporary files that are checked before being renamed. `Recover` cleans temporary files and re-checks stored files during start-up.

**Network isolation is not identity.** The Docker bridge network controls which containers can reach the peer and gRPC ports, but it does not establish who a peer is or what it may do. Any process that joins that network can attempt a connection. Peer identity and authorisation are provided by mutual TLS, certificate identity verification, the `PEER_ALLOWLIST` check and a token bound to the certificate.

## 3. Potential attackers

| Attacker | Capability assumed | Not assumed |
|---|---|---|
| Network observer on the host or bridge | Can read, record, replay or change traffic | Does not hold a lab key |
| Unauthenticated client | Can reach published ports and send HTTP requests | Does not hold a token |
| Authenticated reader | Holds a valid `reader` token | Does not hold a `writer` token |
| Rogue process on the bridge network | Can connect to ports 9443 and 9444 and present its own or a self-signed certificate | Does not hold a node key issued by the lab CA |
| Compromised node | Holds one node's key and the shared JWT key | Does not hold the CA key |
| Local user on the Docker host | Can read files permitted by host filesystem permissions | Root access is outside this threat model |

## 4. Threats and controls

| Threat | Boundary | Control | Repository evidence |
|---|---|---|---|
| Eavesdropping or changing traffic | 1, 2 | TLS 1.3 on secure communication paths; no intended cleartext fallback on secure listeners | `evidence/week09/evidence-record.md` |
| Client without a token, or with an invalid token | 1 | Authentication is required on protected routes; invalid credentials are rejected | `evidence/week09/evidence-record.md` |
| Reader attempts a write | 1 | Write operations require the `writer` role | `evidence/week09/evidence-record.md` |
| Rogue process attempts to act as a peer | 2 | Client certificate must be trusted and verified against the lab CA | `evidence/week09/evidence-record.md` |
| Unexpected node attempts to join | 2 | Peer identity is checked against `PEER_ALLOWLIST` | `evidence/week09/evidence-record.md` |
| A node claims another node's identity | 2 | Token subject and peer identity fields are checked against the certificate identity | `evidence/week09/evidence-record.md` and `evidence/week10/evidence-record.md` |
| Client connects to an untrusted server | 1, 2 | Certificate chain and expected server or peer identity are verified | `evidence/week09/evidence-record.md` |
| Path traversal or unsafe file names | 4 | File names are validated and storage operations are restricted to the storage root | `evidence/week07/evidence-record.md` and `evidence/week07/test-results.txt` |
| Corrupt, truncated or oversized file transfer | 2, 4 | File size and SHA-256 are checked before the replacement is committed | `evidence/week07/storage-verification-2026-11-30.txt` and `evidence/week10/evidence-record.md` |
| Replay of an announcement | 2 | Persisted incarnation and sequence watermarks reject stale or repeated announcements | `evidence/week10/evidence-record.md` |
| Replay of a bearer token | 1, 2 | Short token lifetimes reduce the period of exposure; peer tokens are also bound to a certificate | Known limitation described in Section 7 |
| Secrets leaking through logs or diagnostics | 3 | Secrets are supplied through files and should not be written to logs or diagnostic responses | `evidence/week09/evidence-record.md` and `evidence/final-integration/evidence-record.md` |
| Missing or incorrect security configuration | 3 | Secure configuration is validated during start-up | `evidence/week09/evidence-record.md` |
| Resource exhaustion | 1, 2, 4 | Request limits, timeouts, bounded queues and concurrency limits reduce resource use | Relevant Week 6–10 evidence records |

The evidence records above are the repository's available supporting records. They are not substitutes for raw logs or individual test-output files where those files are not present.

## 5. Authentication and authorisation

**Client API.** JWT bearer-token authentication is checked on every route except `/healthz`. Authorisation uses roles:

| Role | Allowed operations |
|---|---|
| No token | `GET /healthz` only; this reveals node identity and readiness |
| `reader` | `GET` and `HEAD` on client routes, including file, sync, membership, event, peer, remote-file and diagnostics routes |
| `writer` | Reader operations plus the write operations supported by the client API |

Status codes:

- **401** means credentials are missing, malformed, expired, not yet valid, wrongly signed, or have the wrong issuer, audience or algorithm.
- **403** means the token is valid but its role does not permit the requested operation.

**Peer HTTPS listener (9444).** A request must pass these checks:

1. The client certificate chains to the lab CA.
2. Its identity is on `PEER_ALLOWLIST` and is not the node itself.
3. Its reader token has a subject matching that identity.

`/v1/peer/hello` can respond to an enrolled certificate without a token. This allows a caller to establish which identity it reached before sending a token. The route reveals advertised addresses.

**gRPC (9443).** An authentication interceptor checks calls before they reach the service:

- No verified certificate: `Unauthenticated`.
- Identity not on the allow-list, or the node itself: `PermissionDenied`.
- Missing or invalid token: `Unauthenticated`.
- Token subject does not match the certificate identity, or the role is insufficient: `PermissionDenied`.

The file-listing service also checks that a supplied `requester_id` matches the authenticated identity.

## 6. TLS and certificate protection

The secure profile uses TLS 1.3 for its HTTPS and gRPC listeners. The legacy CW1 TCP and UDP listeners are separate loopback-only sockets and are not TLS listeners. The secure configuration must not use `InsecureSkipVerify` to accept an unverified connection.

Certificates are generated using the lab certificate tool:

- The CA certificate is valid for 7 days and node certificates for 48 hours.
- Node certificates carry server and client extended key usage.
- Their subject alternative names include the node name, `localhost`, `127.0.0.1` and the URI `spiffe://cw2.local/<node-id>`.
- Node identity is taken from the URI SAN, not from the Common Name or a request field.
- A node must refuse to start if its certificate identity differs from `NODE_ID` or its private key does not match its certificate.

**Certificate verification matrix**

| Connection | What is verified |
|---|---|
| Client to Node A (`127.0.0.1:8441`) | CA chain and server identity (`localhost`); TLS 1.3 |
| Client to Node B (`127.0.0.1:8442`) | CA chain and server identity (`localhost`); TLS 1.3 |
| Client to Node C (`127.0.0.1:8443`) | CA chain and server identity (`localhost`); TLS 1.3 |
| Node A to Node B | Both certificates against the CA; expected server name and peer URI identity; caller identity and token subject |
| Node A to Node C | The same checks in both directions |
| Node B to Node C | The same checks in both directions |

Client users do not present a client certificate; they authenticate using JWTs.

**Key protection.** The CA private key stays on the host and is not mounted into a node. Each node receives its own private key and certificate, the CA certificate and the shared JWT key through read-only Compose file-backed secret mounts. The current secure Compose run uses `secrets-renewed/`; earlier Week 9 material may refer to the historical `secrets/` directory.

The generated host directory is intended to have mode 0700 and the CA private key mode 0600. The node keys and `jwt.key` are readable by the container process through their configured read-only mounts. These are Compose file-backed secrets, not an encrypted secrets vault. The generated directory must be excluded from Git and the Docker build context and must not be included in the submission archive.

## 7. JWT security

JWT validation uses `golang-jwt/jwt/v5`:

- Only HS256 is accepted.
- The issuer is `cw2-lab` and the audience is `cw2-api`.
- `exp` and `nbf` are checked.
- Subject and role claims are checked.
- Tokens longer than 8 KiB are rejected before parsing.
- The signing key must be at least 32 bytes.

Client tokens generated by `devtoken` last at most 15 minutes. Each node creates its own two-minute reader token, with the node ID as its subject, for peer calls. A peer token is accepted together with the matching client certificate.

**Known weaknesses**

- **Shared key.** HS256 is symmetric: the key used to verify a token can also sign one. Every node holds `jwt.key`. Therefore, a compromised node can technically create a token claiming any subject or role, including `writer`. Certificate checks still constrain direct peer connections, but they do not remove the risk created by the shared signing key. A compromised node may also publish misleading version metadata for files it controls. The system does not implement Byzantine agreement, so authenticated messages do not prove that an enrolled node is behaving honestly. A public-key signing design with a separate issuer could reduce this risk, but the supplied contract uses HS256.

- **Token replay.** No token identifier (`jti`) is recorded in a replay store. A captured client token can therefore be reused until it expires. Short lifetimes limit the exposure window but do not prevent reuse during that period. Peer tokens are also bound to the matching client certificate.

## 8. Peer authentication

A node accepts another node using direct evidence over mutual TLS:

- An **announcement** is accepted only when its ID matches the certificate identity and its incarnation and sequence values are newer than the stored watermark.
- **Gossiped addresses** remain candidates until the corresponding identity announces itself directly.
- **Membership** expires after the configured member TTL (4 seconds) without an accepted announcement. Expiry does not prove that a node has permanently failed; a network partition can produce the same result. Watermarks are retained after expiry and stored in `state/watermarks.json`, so they survive a restart.
- **Transfers** use the authenticated address of a live member, HTTPS, an exact host match, no redirects and a 30-second deadline.
- **Peer events** are accepted only when their `origin` matches the sender's authenticated identity.

The Week 10 evidence record documents the membership, failure and rejoining checks carried out for the project.

## 9. File integrity, replay, tampering and denial of service

**File integrity.** An upload must declare its SHA-256 digest using `X-Content-SHA256`. `Store.Put` checks size and digest while streaming into a temporary file, then commits the file using a rename. A failed write should preserve the previous committed version and remove its temporary file.

A peer transfer uses the size and digest in the authenticated peer catalogue. Corrupt, truncated or oversized responses are rejected. Version metadata is updated only after the file content has been committed.

If the same writer and version are associated with different content, the conflict is treated as equivocation (`syncstate.ErrEquivocation`). The conflicting remote content is not fetched, the local committed file is kept, and a quarantine record stores the conflicting version metadata. The Week 10 evidence record describes the conflict and transfer checks.

At start-up, `Recover` removes temporary files, skips symbolic links and re-checks stored file content.

**Important limitation of SHA-256 at rest.** Re-checking a file's digest can detect a mismatch against trusted version metadata. It does not protect against a local attacker who can change both the file and the metadata used to verify it. The digest is an integrity check, not a substitute for access control or backups.

**Concurrent storage protection**

- Concurrent writes are serialised at commit. Hashing and streaming take place outside the storage lock; the final rename and index update take the write lock.
- Writes to the same name are also serialised by the per-name lock in the version book.
- Readers open committed files under the read lock, so they do not open a partially written replacement.
- A failed or cancelled write should not replace committed content.
- Version records, catalogue updates and the `file.added` event follow a successful storage commit.

The Week 7 storage test results and storage verification record are available at:

- `evidence/week07/test-results.txt`
- `evidence/week07/storage-verification-2026-11-30.txt`
- `evidence/week07/evidence-record.md`

The final integration evidence is recorded in `evidence/final-integration/evidence-record.md` and `evidence/final-integration/cw2-evidence-record.md`.

**Event delivery and subscriber isolation**

- Each subscriber has its own bounded queue.
- When a queue is full, the newest event is dropped for that subscriber and the drop is counted.
- Publishing is non-blocking, so a slow subscriber should not hold up other subscribers.
- Cancellation and closing must not close a queue more than once.
- Delivery is in memory and at most once per subscriber; it is not durable or exactly once.
- Duplicate peer events are dropped using the origin and event ID within a bounded window.
- A missed file-change notification can be repaired by a later anti-entropy round that compares catalogues.

**Replay**

- **Announcements:** stale or repeated sequence values are rejected using the persisted incarnation and sequence watermark. This protects membership announcements, not every possible form of replay.
- **Peer tokens:** their short lifetime and certificate binding limit the usefulness of a copied token. They are not a general token-revocation or token-ID replay system.
- **Client tokens:** can be replayed until expiry because no `jti` replay store is maintained.
- **Peer events:** duplicate events are dropped by origin and event ID within the configured deduplication window. This is bounded deduplication, not durable exactly-once delivery.

**Tampering**

- **On the network:** TLS protects secure connections against undetected modification in transit.
- **In stored files:** SHA-256 checks can detect content that does not match trusted metadata. They cannot detect an attacker who can alter both the content and its trusted metadata.
- **In identity fields:** peer identity is checked against the certificate identity.

**Denial of service**

The implementation includes limits intended to reduce resource exhaustion:

- **Request size:** JSON bodies are limited to 4 KiB, file size is limited by `MAX_FILE_BYTES`, and headers are limited to 16 KiB.
- **Timeouts:** listeners use read and write timeouts.
- **gRPC:** message sizes are limited.
- **Gossip:** announcements are limited to 64 KiB and 32 candidates.
- **Peer state:** at most 128 identities; catalogues are limited to 4,096 records and 2 MiB.
- **Concurrency:** event queues are bounded; sync uses two workers and a bounded queue; TCP connection handling is limited to 32 goroutines with a first-byte deadline.
- **Not covered:** there is no general client request rate limit.

## 10. Mitigations and known limitations

The main mitigations are summarised below.

| Area | Mitigation |
|---|---|
| Confidentiality and integrity in transit | TLS 1.3 and mutual TLS between nodes |
| Identity | Certificate URI SAN, peer allow-list and token subject bound to certificate identity |
| Authorisation | `reader` and `writer` roles; gRPC authentication interceptor; `/healthz` is the public health route |
| Data integrity | Declared SHA-256, verified storage writes, checked transfers, conflict quarantine and start-up recovery |
| Secrets | Read-only Compose file-backed secret mounts; CA private key is not mounted into nodes |
| Availability | Bounded queues, request limits and timeouts; the tested single-node failure scenario leaves the other two nodes running |
| Observability | Reader-protected `/v1/diagnostics` and logs provide operational information without intentionally exposing credentials |

**Known limitations**

- **Shared HS256 key:** a compromised node can create tokens claiming any subject or role.
- **Client token replay:** client bearer tokens can be reused until expiry; there is no `jti` replay store.
- **No revocation:** there is no general certificate or token revocation mechanism. Rotation requires generating replacement credentials and restarting the stack.
- **No rate limiting:** repeated requests or authentication failures are not controlled by a general rate limiter.
- **Enrolled nodes are trusted:** an enrolled node can publish false versions of its own files with valid digests. There is no Byzantine agreement.
- **Secrets storage:** Compose file-backed secrets are not an encrypted vault. Protection depends on host filesystem permissions, exclusion from version control and the build context, and read-only mounts. A host administrator or compromised Docker daemon is outside this protection boundary.
- **Failure detection:** membership expiry cannot distinguish a crashed node from a network-partitioned node. The tested single-node failure demonstrates continued operation and later rejoining for that scenario; it does not prove tolerance of every partition, simultaneous multi-node failure or every recovery ordering.
- **Eventual reconciliation:** file reconciliation depends on a later successful anti-entropy and transfer round.
- **Public health route:** `/healthz` is public by design and reveals node identity and readiness.
- **Legacy CW1 sockets:** the legacy TCP and UDP sockets remain unauthenticated but are bound to loopback. The cleartext `-notify` path is refused in secure mode. Loopback binding reduces remote network exposure but does not protect the sockets from other processes with access to the host.
- **Data loss:** this project does not establish an external backup and restore system. If persistent Docker volumes are deleted or the underlying storage is lost, data may be permanently lost unless a separate backup exists.

## Evidence locations

The following evidence files are present in the repository and are the references used by this document:

- `evidence/week07/evidence-record.md`
- `evidence/week07/test-results.txt`
- `evidence/week07/storage-verification-2026-11-30.txt`
- `evidence/week08/evidence-record.md`
- `evidence/week08/docker-environment.md`
- `evidence/week08/go-quality-checks.md`
- `evidence/week08/storage-recovery.md`
- `evidence/week09/evidence-record.md`
- `evidence/week10/evidence-record.md`
- `evidence/final-integration/evidence-record.md`
- `evidence/final-integration/cw2-evidence-record.md`

The evidence records describe the commands and results recorded for the corresponding coursework checkpoints. This threat model does not claim that separate raw output files exist where they are not listed above.
