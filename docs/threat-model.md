# Threat model (CW2, secure profile)

This threat model covers the secure deployment in `compose.secure.yaml`: three nodes (Node A, Node B and Node C, containers `node-a`, `node-b` and `node-c`) with `SECURITY_MODE=required`.

![CW2 secure architecture diagram](cw2-architecture.png)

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
| Stored files | `/data/files` in each node (with `DATA_DIR=/data`), on its own volume (`data-a`, `data-b`, `data-c`) | User data must not be read without permission or replaced without detection |
| Version records and SHA-256 digests | `/data/state/files.json` (manifest), `/data/state/file-commit.json` (commit journal) and `/data/state/versioning.json` (node identity marker) | Peers use version metadata and digests to decide what to fetch and accept |
| Membership state | Active membership in node memory; local incarnation and peer replay watermarks in `/data/state/watermarks.json` | False or stale membership information could affect peer communication |
| Node private keys | `secrets-renewed/node-*/server.key`, mounted read-only into the corresponding service | Anyone holding a node key may be able to act as that node |
| CA private key | `secrets-renewed/ca.key`, stored on the host and not mounted into a node | Anyone holding it could issue trusted certificates |
| JWT key (HS256) | `secrets-renewed/jwt.key`, mounted into every node | It verifies tokens, but its holder can also create tokens |
| Bearer tokens | Client memory and `Authorization` headers | A stolen token can be reused until it expires |
| Availability | The three node processes | Users need a working node; the tested single-node failure scenario does not cover every possible failure combination |

## 2. Trust boundaries

| Port | Listener | Protection | Reachable from |
|---|---|---|---|
| 8443 (host ports 127.0.0.1:8441, 8442 and 8443) | Client API | Server TLS (TLS 1.3 minimum) and JWT role | Host only |
| 9444 | Peer HTTPS | Mutual TLS, certificate URI identity and registered-peer checks | Compose network |
| 9443 | gRPC | Mutual TLS, unary JWT authentication and certificate/JWT identity matching | Compose network |

The four boundaries are:

- **1. Host to client API.** TLS protects the connection, with TLS 1.3 as the configured minimum. Every route except `/healthz` requires a bearer token with the appropriate role. Client users do not need a client certificate.

- **2. Node to node.** Mutual TLS is used by the peer HTTPS listener and gRPC. The peer HTTPS handlers identify callers from their verified certificate URI SAN and require the identity to exist in the node registry. The gRPC file-listing service additionally checks that the request identity and JWT subject match the certificate identity.

- **3. Host to container.** The client API is published on host loopback addresses. Secrets are supplied through Compose file-backed secrets and mounted read-only. This does not mean that the files are encrypted at rest. The container runs as user 65532 with a read-only root filesystem.

- **4. Process to disk.** Files are written under `DATA_DIR` through temporary files that are checked before being renamed. `Recover` cleans temporary files and re-checks stored files during start-up.

**Network isolation is not identity.** The Docker bridge network controls which containers can reach the peer and gRPC ports, but it does not establish who a peer is or what it may do. Any process that joins that network can attempt a connection. Peer identity is established through mutual TLS and verified certificate identity. The peer HTTPS handlers also check that the certificate identity is registered. The gRPC file-listing service additionally matches the requester identity and JWT subject to the certificate identity.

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
| Eavesdropping or changing traffic | 1, 2 | TLS on secure communication paths (TLS 1.3 minimum); no intended cleartext fallback on secure listeners | `evidence/week09/evidence-record.md` |
| Client without a token, or with an invalid token | 1 | Authentication is required on protected routes; invalid credentials are rejected | `evidence/week09/evidence-record.md` |
| Reader attempts a write | 1 | Write operations require the `writer` role | `evidence/week09/evidence-record.md` |
| Rogue process attempts to act as a peer | 2 | Client certificate must be trusted and verified against the lab CA | `evidence/week09/evidence-record.md` |
| Unexpected node attempts to join | 2 | Peer HTTPS handlers require a CA-verified client certificate with a valid node URI SAN and an identity already present in the node registry | `evidence/week09/evidence-record.md` |
| A node claims another node's identity | 2 | Peer HTTPS handlers derive identity from the verified certificate URI SAN and check registry membership. The gRPC file-listing service also checks that `requester_id` and the JWT subject match that certificate identity | `evidence/week09/evidence-record.md` and `evidence/week10/evidence-record.md` |
| Client connects to an untrusted server | 1, 2 | Certificate chain and expected server or peer identity are verified | `evidence/week09/evidence-record.md` |
| Path traversal or unsafe file names | 4 | File names are validated and storage operations are restricted to the storage root | `evidence/week07/evidence-record.md` and `evidence/week07/test-results.txt` |
| Corrupt, truncated or oversized file transfer | 2, 4 | File size and SHA-256 are checked before the replacement is committed | `evidence/week07/storage-verification-2026-11-30.txt` and `evidence/week10/evidence-record.md` |
| Replay of an announcement | 2 | Persisted incarnation and sequence watermarks reject stale or repeated announcements | `evidence/week10/evidence-record.md` |
| Replay of a bearer token | 1, 2 | Short token lifetimes reduce the period of exposure. The gRPC file-listing service matches the JWT subject to the verified certificate identity; the peer HTTPS handlers use mutual TLS and registry checks rather than JWT authentication | Known limitation described in Section 7 |
| Secrets leaking through logs | 3 | Secrets are supplied through files and should not be written to logs or other output | `evidence/week09/evidence-record.md` and `evidence/final/acceptance-run-complete-20261211.txt` |
| Missing or incorrect security configuration | 3 | Secure configuration is validated during start-up | `evidence/week09/evidence-record.md` |
| Resource exhaustion | 1, 2, 4 | Request limits, timeouts, bounded queues and concurrency limits reduce resource use | Relevant Week 6–10 evidence records |

The evidence records above are the repository's available supporting records. They are not substitutes for raw logs or individual test-output files where those files are not present.

## 5. Authentication and authorisation

**Client API.** JWT bearer-token authentication is checked on every route except `/healthz`. Authorisation uses roles:

| Role | Allowed operations |
|---|---|
| No token | `GET /healthz` only; this reveals node identity and an `ok` status. `/readyz` requires authentication. |
| `reader` | `GET` requests to the registered `/v1` client API routes, except `GET /v1/events` |
| `writer` | All non-GET requests and `GET /v1/events`. This includes write operations; other HTTP methods may still be rejected by the individual handler. |

The middleware requires the `writer` role for `HEAD` and every other non-GET method. The handlers do not generally implement `HEAD`, so a writer-authenticated `HEAD` request can still receive `405 Method Not Allowed`.

Status codes:

- **401** means credentials are missing, malformed, expired, not yet valid, wrongly signed, or have the wrong issuer, audience or algorithm.
- **403** means the token is valid but its role does not permit the requested operation.

**Peer HTTPS listener (9444).** The private peer server registers three routes: `POST /v1/peer/announce`, `POST /v1/peer/membership` and `/v1/peer/files/`. The handlers apply these checks:

1. The client certificate must be verified against the configured CA.
2. The certificate must contain exactly one URI SAN with the `spiffe://cw2.local/<node-id>` identity format.
3. The node ID must be valid and already present in the node registry.
4. The membership handler also checks that the announced address matches the registered address. The announcement handler checks that the event origin matches the certificate identity.

These handlers do not perform JWT bearer-token authentication. There is no `/v1/peer/hello` route in the registered peer server.

**gRPC (9443).** A unary JWT authentication interceptor is configured for the gRPC server. The file-listing service also checks the peer identity:

- A verified client certificate is required when peer identity enforcement is enabled.
- The certificate must contain exactly one URI SAN matching `spiffe://cw2.local/<requester_id>`.
- A verified JWT identity must be present, and its subject must match `requester_id`.
- The gRPC authentication interceptor validates the JWT using the configured validator and reader role.

The file-listing service also checks that a supplied `requester_id` matches the authenticated identity.

## 6. TLS and certificate protection

The secure profile configures TLS 1.3 as the minimum version for its HTTPS and gRPC TLS configurations. The optional legacy CW1 TCP and UDP listeners are disabled in the secure Compose profile. If configured, address validation restricts them to loopback; they are unauthenticated and are not TLS listeners. The secure configuration must not use `InsecureSkipVerify` to accept an unverified connection.

Certificates are generated using the lab certificate tool:

- The CA certificate is valid for 7 days and node certificates for 48 hours.
- Node certificates carry server and client extended key usage.
- Their subject alternative names include the node name, `localhost`, `127.0.0.1` and the URI `spiffe://cw2.local/<node-id>`.
- Node identity is taken from the URI SAN, not from the Common Name or a request field.
- A node must refuse to start if its certificate identity differs from `NODE_ID` or its private key does not match its certificate.

**Certificate verification matrix**

| Connection | What is verified |
|---|---|
| Client to Node A (`127.0.0.1:8441`) | CA chain and server identity (`localhost`); TLS 1.3 minimum |
| Client to Node B (`127.0.0.1:8442`) | CA chain and server identity (`localhost`); TLS 1.3 minimum |
| Client to Node C (`127.0.0.1:8443`) | CA chain and server identity (`localhost`); TLS 1.3 minimum |
| Peer HTTPS (9444) | Server and client certificates verified against the CA; handlers validate the caller's peer URI identity and registry membership |
| gRPC (9443) | Mutual TLS; the file-listing service matches the certificate URI identity and JWT subject to `requester_id` |

Client users do not present a client certificate; they authenticate using JWTs.

**Key protection.** The CA private key stays on the host and is not mounted into a node. Each node receives its own private key and certificate, the CA certificate and the shared JWT key through read-only Compose file-backed secret mounts. The current secure Compose run uses `secrets-renewed/`; earlier Week 9 material may refer to the historical `secrets/` directory.

The current host directory has mode 0700 and the CA private key has mode 0600. The node private-key files and `jwt.key` have mode 0644, but are inside the 0700 directory, which prevents other unprivileged host users from traversing to them. The container process can read the mounted files; Compose mounts them read-only. These are Compose file-backed secrets, not an encrypted secrets vault. The generated directory must be excluded from Git and the Docker build context and must not be included in the submission archive.

## 7. JWT security

JWT validation uses `golang-jwt/jwt/v5`:

- Only HS256 is accepted.
- The issuer is `cw2-lab` and the audience is `cw2-api`.
- `exp` and `nbf` are checked.
- Subject and role claims are checked.
- Tokens longer than 8 KiB are rejected before parsing.
- The signing key must be at least 32 bytes.

Client tokens generated by `devtoken` last at most 15 minutes. During reconciliation, each node creates a 30-second reader token, with its own node ID as the subject, for outgoing gRPC metadata requests. The issuer rejects requested reader-token lifetimes above one minute. The gRPC file-listing service checks that the JWT subject matches the requester ID in the request and the verified client certificate URI identity. Peer HTTPS uses mutual TLS and registered-peer checks, not JWT bearer tokens.

**Known weaknesses**

- **Shared key.** HS256 is symmetric: the key used to verify a token can also sign one. Every node holds `jwt.key`. Therefore, a compromised node can technically create a token claiming any subject or role, including `writer`. Certificate checks still constrain direct peer connections, but they do not remove the risk created by the shared signing key. A compromised node may also publish misleading version metadata for files it controls. The system does not implement Byzantine agreement, so authenticated messages do not prove that an enrolled node is behaving honestly. A public-key signing design with a separate issuer could reduce this risk, but the supplied contract uses HS256.

- **Token replay.** No token identifier (`jti`) is recorded in a replay store. A captured client token can therefore be reused until it expires. Short lifetimes limit the exposure window but do not prevent reuse during that period. The short-lived gRPC reader token is also checked against the verified client certificate identity, but this is not a general token replay store.

## 8. Peer authentication

A node accepts another node using direct evidence over mutual TLS:

- An **announcement** is accepted only when its ID matches the certificate identity and its incarnation and sequence values are newer than the stored watermark.
- **Gossiped addresses** remain candidates until the corresponding identity announces itself directly.
- **Membership** expires after the configured member TTL (4 seconds) without an accepted announcement. Expiry does not prove that a node has permanently failed; a network partition can produce the same result. Watermarks are retained after expiry and stored in `state/watermarks.json`, so they survive a restart.
- **Transfers** use the authenticated address of a live member, HTTPS, an exact host match, no redirects and a 30-second deadline.
- **Peer events** are accepted only when their `origin` matches the sender's authenticated identity.

The Week 10 evidence record documents the membership, failure and rejoining checks carried out for the project.

## 9. File integrity, replay, tampering and denial of service

**File integrity.** An upload must declare its SHA-256 digest using `X-File-SHA256`. The secure versioned write path checks the declared size and digest while streaming into a staged file. It syncs the staged file, records a commit journal, renames the file into place, syncs the storage directory, updates the version manifest, and then removes and syncs the journal. A failed operation before the journal is written leaves the previous committed file in place and removes its staged file. If an error occurs after the journal is written, recovery is required before the store can serve normal operations.

A peer transfer uses the size and digest in the peer catalogue and verifies the received content. Corrupt, truncated or oversized content is rejected. Version metadata is updated only after the file content has been committed.

If the same writer and version are advertised with different content, reconciliation detects the equivocation (`syncstate.ErrEquivocation`) from the metadata before downloading the file. It then fetches the remote content over the authenticated peer connection and checks its size, SHA-256 digest, version and writer ID against the advertised metadata. The quarantine operation verifies and stores both the local and remote file contents, together with their metadata, in a separate quarantine directory. It does not replace the live file or modify the version manifest. Unit tests cover preservation of both sides and the live file; the Week 10 live evidence demonstrates conflict ordering and convergence, but does not independently demonstrate live quarantine.

At start-up, versioned `Recover` completes or rejects an interrupted journalled commit after validating the staged file or destination. It removes abandoned temporary files, rejects symbolic links and non-regular files, enforces the configured size limit, and checks stored file content against the version manifest.

**Important limitation of SHA-256 at rest.** Re-checking a file's digest can detect a mismatch against trusted version metadata. It does not protect against a local attacker who can change both the file and the metadata used to verify it. The digest is an integrity check, not a substitute for access control or backups.

**Concurrent storage protection**

- Concurrent writes are serialised at commit. Hashing and streaming take place outside the storage lock; the final rename and index update take the write lock.
- Reconciliation operations for the same file name are serialised by an application-layer per-name lock. Storage commits are separately protected by the storage lock.
- Readers open committed files under the read lock, so they do not open a partially written replacement.
- The write path checks cancellation before committing. Integrity-failure and stale-write tests verify that existing committed content is preserved; a dedicated cancellation-specific test was not identified.
- Version records, catalogue updates and the `file.added` event follow a successful storage commit.

The Week 7 storage test results and storage verification record are available at:

- `evidence/week07/test-results.txt`
- `evidence/week07/storage-verification-2026-11-30.txt`
- `evidence/week07/evidence-record.md`

The final integration evidence is recorded in `evidence/final-integration/cw2-evidence-record.md`. The complete final acceptance run is recorded in `evidence/final/acceptance-run-complete-20261211.txt`, with its conflict checks in `evidence/week10/conflict-run-final-acceptance-complete-20261211.txt`. The earlier `acceptance-run-rerun-20261211.txt` is retained as a historical, incomplete run.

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
- **gRPC reader tokens:** their short lifetime and the match between JWT subject and verified client certificate identity constrain their use. They are not a general token-revocation or token-ID replay system. Peer HTTPS does not use bearer tokens.
- **Client tokens:** can be replayed until expiry because no `jti` replay store is maintained.
- **Peer events:** duplicate events are dropped by origin and event ID within the configured deduplication window. This is bounded deduplication, not durable exactly-once delivery.

**Tampering**

- **On the network:** TLS protects secure connections against undetected modification in transit.
- **In stored files:** SHA-256 checks can detect content that does not match trusted metadata. They cannot detect an attacker who can alter both the content and its trusted metadata.
- **In identity fields:** peer identity is checked against the certificate identity.

**Denial of service**

The implementation includes limits intended to reduce resource exhaustion:

- **Request size:** JSON request bodies are limited to 4 KiB; stored files are limited to 10 MiB by `maxStoredFileBytes`.
- **Timeouts:** the default network timeout is 2 seconds and configuration permits values greater than zero up to 30 seconds. Public and private HTTP servers use that value for header reads, twice that value for read and write timeouts, and a 30-second idle timeout. Graceful HTTP shutdown uses the configured timeout before forced close. Legacy TCP connections have a first-byte deadline of at most 250 ms and a full connection deadline bounded by the configured timeout. Event forwarding makes at most three attempts, each with a 2-second timeout. Reconciliation is triggered every 5 seconds; peer file downloads and quarantine transfers use a 30-second timeout.
- **gRPC:** server message limits are 4 KiB for receive and 64 KiB for send; client call limits use the corresponding send and receive limits.
- **Peer state:** membership is limited to 128 identities, persisted membership state to 32 KiB, and version catalogues to 4,096 records and 2 MiB.
- **Concurrency:** application event subscribers have queues of 64 events each; a full queue drops the newest event for that subscriber. Reconciliation uses two workers and a bounded work queue. Legacy TCP handling is limited to 32 concurrent connection handlers.
- **Gossip limits:** there are no separate configured 64 KiB announcement or 32-candidate limits.
- **Not covered:** there is no general client request rate limit.

## 10. Mitigations and known limitations

The main mitigations are summarised below.

| Area | Mitigation |
|---|---|
| Confidentiality and integrity in transit | TLS with a 1.3 minimum; mutual TLS on peer HTTPS and gRPC |
| Identity | Verified certificate URI SAN and registry membership for peer HTTPS; gRPC additionally matches requester_id and JWT subject |
| Authorisation | `reader` and `writer` roles; gRPC authentication interceptor; `/healthz` is the public health route |
| Data integrity | Declared SHA-256, verified storage writes, checked transfers, conflict quarantine and start-up recovery |
| Secrets | Read-only Compose file-backed secret mounts; CA private key is not mounted into nodes |
| Availability | Bounded queues, request limits and timeouts; the tested single-node failure scenario leaves the other two nodes running |
| Observability | Container logs record operational events; reviewed log statements do not explicitly print bearer tokens or signing keys, although error details are included in some messages |

**Known limitations**

- **Shared HS256 key:** a compromised node can create tokens claiming any subject or role.
- **Client token replay:** client bearer tokens can be reused until expiry; there is no `jti` replay store.
- **No revocation or automatic renewal:** there is no general certificate or token revocation mechanism, scheduled renewal, or live TLS credential reload. The certificate generator creates a new CA, node certificates and keys, and JWT signing key in a new directory; it refuses to overwrite an existing credential directory. Rotation therefore requires generating and securely deploying a replacement credential set, updating the Compose-mounted files, and restarting the stack so the services load the replacements.
- **No rate limiting:** repeated requests or authentication failures are not controlled by a general rate limiter.
- **Enrolled nodes are trusted:** an enrolled node can publish false versions of its own files with valid digests. There is no Byzantine agreement.
- **Secrets storage:** Compose file-backed secrets are not an encrypted vault. Protection depends on host filesystem permissions, exclusion from version control and the build context, and read-only mounts. A host administrator or compromised Docker daemon is outside this protection boundary.
- **Failure detection:** membership expiry cannot distinguish a crashed node from a network-partitioned node. The tested single-node failure demonstrates continued operation and later rejoining for that scenario; it does not prove tolerance of every partition, simultaneous multi-node failure or every recovery ordering.
- **Eventual reconciliation:** file reconciliation depends on a later successful anti-entropy and transfer round.
- **Public health route:** `/healthz` is public by design and reveals node identity and an `ok` status.
- **Legacy CW1 sockets:** the optional TCP and UDP listeners are disabled in the secure Compose profile. If configured, address validation restricts them to loopback, but they remain unauthenticated. The cleartext `-notify` path is refused in secure mode. Loopback binding reduces remote network exposure but does not protect the sockets from other processes with access to the host.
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
- `evidence/final-integration/cw2-evidence-record.md`

The evidence records describe the commands and results recorded for the corresponding coursework checkpoints. This threat model does not claim that separate raw output files exist where they are not listed above.
