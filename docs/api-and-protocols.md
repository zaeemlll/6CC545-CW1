# API and Protocol Documentation

## Week 2 — JSON REST Status Resource

### Purpose

The node provides a simulated status resource at `/v1/status`.
It supports GET to read the current value and POST to change it.
The allowed values are `healthy` and `degraded`.

The existing `/healthz` endpoint remains a separate liveness check.
It reports the node identity and `ok`. The simulated status does not
automatically stop the server or prove that other nodes are reachable.

### Request and response contract

| Request | Success or error status | Meaning |
|---|---:|---|
| GET `/healthz` | 200 | Returns node identity and liveness |
| GET `/v1/status` | 200 | Returns the current simulated status |
| POST `/v1/status` with valid JSON | 200 | Updates and returns the status |
| Unsupported method | 405 | Method not allowed; includes `Allow` |
| Missing or unsupported media type | 415 | Request must use JSON |
| Malformed JSON or unknown field | 400 | Invalid request |
| JSON null, array, extra JSON value or invalid status | 400 | Request violates the API contract |
| Request body larger than 4096 bytes | 413 | Request body exceeds the limit |

### GET example

Request:

    GET /v1/status

Example response:

    HTTP 200
    Content-Type: application/json; charset=utf-8

    {"status":"healthy"}

The returned value may be `healthy` or `degraded`, depending on the
previous successful POST request.

### POST example

Request:

    POST /v1/status
    Content-Type: application/json

    {"status":"degraded"}

Example response:

    HTTP 200
    Content-Type: application/json; charset=utf-8

    {"status":"degraded"}

The handler decodes the request into a temporary value and validates it
before changing the stored status.

### JSON body rules

- The body must contain one JSON object.
- The `status` field must be `healthy` or `degraded`.
- Unknown fields are rejected.
- Malformed JSON, null, arrays and additional JSON values are rejected.
- The maximum request body size is 4096 bytes.
- A body of exactly 4096 bytes is accepted when its content is valid.
- A body larger than 4096 bytes receives HTTP 413.
- `application/json; charset=utf-8` is accepted.
- Missing or unsupported Content-Type receives HTTP 415.

### Error response format

Errors use a JSON object with an `error` field.

For example:

    HTTP 400
    Content-Type: application/json; charset=utf-8

    {"error":"invalid_json"}

The HTTP status distinguishes successful requests from rejected requests.
The error label identifies the general reason for rejection.

### State invariant

A rejected request must not change the previously stored status.
The handler performs decoding and validation before updating the state.
The tests check that rejected requests preserve the earlier value.

### Design rationale and limitations

The resource has a clear purpose: GET reads its representation and POST
updates it. This is easier to understand and test than one endpoint that
performs unrelated operations.

HTTP 200 is suitable for a successful update because the response returns
the updated representation of an existing resource. HTTP 201 would be
more suitable for an operation that creates a new resource.

The body-size limit controls how much request data is read. Server timeouts
address how long network operations may take, so they solve a different
problem.

The decoder rejects unknown fields and extra JSON values. Go's standard
JSON decoder does not automatically reject duplicate occurrences of a
known field, which remains a limitation of this implementation. This
loopback teaching service has no authentication and is not intended for
public exposure.

### Verification

The Week 2 targeted REST tests, exact-body-limit test, full Go test suite,
and `go vet` were run during development. Live requests to Node A returned
HTTP 200 for GET and a valid POST. A malformed POST returned HTTP 400,
and a subsequent GET confirmed that the status remained `degraded`.

## Week 4 — TCP and UDP Inter-Node Messaging

### Purpose

Each node exposes TCP and UDP listeners so nodes can exchange validated
messages. Accepted incoming messages are kept in a bounded in-memory inbox
and can be read through `GET /v1/messages`.

The service is intended for local coursework demonstrations. It binds to
loopback addresses in the supplied run scripts and has no authentication.

### Message format

Messages use JSON with these fields:

| Field | Meaning |
|---|---|
| `version` | Protocol version; currently `1` |
| `request_id` | Identifier for the individual request |
| `node_id` | Identifier of the sending node |
| `text` | Message text, containing 1–512 bytes of valid UTF-8 |

Messages are rejected if the protocol version, identifiers, text, or encoded
size is invalid. Encoded messages are limited to 4096 bytes. JSON decoding
rejects unknown fields and additional JSON values.

### TCP framing

TCP is a byte stream, so each message is framed with a four-byte unsigned
big-endian length followed by that many bytes of JSON. The receiver reads
the full header and payload and rejects zero-length or oversized frames.
This allows the receiver to handle fragmented reads without assuming that
one network read corresponds to one complete message.

### UDP transport

UDP sends each encoded JSON message as a datagram. The receiver validates
the datagram and returns an acknowledgement when it can process the message.
UDP does not guarantee delivery, ordering, or retransmission. A sender may
time out or receive a network error if the receiver is unavailable.

### Acknowledgement

A successful acknowledgement uses these JSON fields:

| Field | Meaning |
|---|---|
| `version` | Protocol version |
| `request_id` | Request identifier being acknowledged |
| `receiver` | Identifier of the receiving node |
| `accepted` | Whether the message was accepted |

An acknowledgement indicates that the receiver accepted the message; it
does not imply durable storage. The inbox is held in memory and is lost when
the node process stops.

### HTTP inbox endpoint

`GET /v1/messages` returns the messages accepted by the node as a JSON array.
The inbox retains a bounded recent history of up to 20 messages.

Example request:

    GET /v1/messages

Example response:

    HTTP 200
    Content-Type: application/json; charset=utf-8

    [{"version":1,"request_id":"tcp-1","node_id":"node-a","text":"hello"}]

Only GET is supported by this endpoint. Other methods receive HTTP 405.

### Demonstration ports

| Node | HTTP | TCP | UDP |
|---|---|---|---|
| Node A | `127.0.0.1:8081` | `127.0.0.1:7001` | `127.0.0.1:7101` |
| Node B | `127.0.0.1:8082` | `127.0.0.1:7002` | `127.0.0.1:7102` |

### TCP and UDP comparison

TCP provides a reliable, ordered byte stream while the connection remains
usable, and this implementation adds explicit message framing. It is
appropriate when complete, ordered delivery matters, but connection setup
and stream handling add complexity.

UDP preserves datagram boundaries and has lower transport overhead, but
datagrams can be lost or duplicated and delivery is not guaranteed. This
implementation uses request identifiers, acknowledgements, and deadlines
to make outcomes observable; it does not implement automatic retries.

### Verification evidence

During the Week 4 demonstration, TCP and UDP messages were accepted in both
directions between Node A and Node B. The `GET /v1/messages` endpoint returned
HTTP 200 and showed the received messages. The targeted Week 4 IPC tests,
full Go test suite, race detector, and `go vet ./...` completed successfully.
When Node B was stopped, the TCP client reported connection refused; the UDP
client also reported connection refused while waiting for a response.

## Week 5 — gRPC Remote File Metadata

### Purpose

The node provides a gRPC service for requesting file metadata from a
remote node. The service uses Protocol Buffers to define the request,
response, and remote procedure call (RPC). This gives the client and
server a shared interface.

### Service contract

The service is defined in `api/files/v1/files.proto`.

| Item | Definition |
|---|---|
| Service | `FileService` |
| RPC method | `ListFiles` |
| Request | `ListFilesRequest` |
| Response | `ListFilesResponse` |
| Request field | `requester_id` — string |
| Response fields | `files` — repeated `FileMetadata`; `node_id` — string |

Each `FileMetadata` message contains these fields:

| Field | Type | Meaning |
|---|---|---|
| `name` | string | File name |
| `size` | int64 | File size |
| `sha256` | string | SHA-256 checksum |
| `modified_unix` | int64 | Modification time as a Unix timestamp |

### Request and response

The client calls `ListFiles` and sends a `ListFilesRequest` containing
the requester ID. The server responds with a list of file metadata and
the identity of the responding node.

The metadata describes files; it does not transfer their contents.
Protocol Buffers define the message structure, while gRPC provides the
remote call between the client and server.

### Error handling and limitations

A remote call may fail if the server is unavailable or the request is
cancelled. The client must handle these errors rather than assuming
that every call will succeed. An empty file list is also a possible
response and should be handled without treating it as a failure.

The `requester_id` field is an unverified claim, not proof of identity.
This coursework service does not provide authentication through that
field. It is intended for a local teaching demonstration, not
unprotected public deployment.

### Verification

The Week 5 tests cover successful remote listing, unavailable servers,
cancelled requests, empty results, and request validation. The full Go
test suite, race detector, and `go vet ./...` also completed successfully
during development.

For submission evidence, include the actual server and client commands
and their observed output. Record any failure case and its observed
result; do not use example output as if it were a real test transcript.

## Week 6 — Event publishing and peer notification

### Purpose

Week 6 introduces a process-local event bus. Application components can
publish file metadata events without depending directly on individual
subscribers. The application creates one shared bus and gives each
subscriber an independent bounded queue.

The event system includes subscribers for audit logging, metrics and
forwarding notifications to registered peers. Events carry metadata only;
they do not contain file contents, credentials or private keys.

At this stage, event notification is best-effort. It is not a durable
message queue and does not guarantee that every subscriber or remote peer
will process every event.

### Event contract

An event is represented by the following JSON fields:

| Field | Meaning |
|---|---|
| `id` | Event identifier |
| `kind` | Event topic, such as `file.added` |
| `origin` | Identifier of the node that created the event |
| `name` | File name associated with the event |

Example:

    {
      "id": "live-001",
      "kind": "file.added",
      "origin": "node-a",
      "name": "integration-demo.txt"
    }

The event identifier must be non-empty, no longer than 128 characters,
and must not contain leading or trailing whitespace or a null character.
The topic must also be non-empty and no longer than 128 characters.
The origin must be a valid node ID. The name must be non-empty, no longer
than 128 characters, and must not contain path separators or a null
character.

### Subscription and delivery

`Subscribe(topic)` creates an independent subscription for the requested
topic. It returns a receive-only channel and a cancellation function.
Cancellation is safe to call more than once.

`Publish(event)` validates the event and attempts a non-blocking send to
each active subscriber whose topic matches the event kind. A slow
subscriber cannot block the publisher.

The application uses a queue capacity of 64 events per subscriber. If a
subscriber queue is full, the newest attempted event is dropped for that
subscriber. The `Delivery` result reports:

| Field | Meaning |
|---|---|
| `delivered` | Number of matching subscriber queues that accepted the event |
| `dropped` | Number of matching subscriber queues that were full |
| `duplicate` | Whether the event was already present in the retained duplicate history |

A delivery count records queue acceptance, not completion of subscriber
processing.

### Duplicate handling and limitations

The bus remembers up to 4096 recent event keys. The key combines the
event origin and event ID, so different nodes can use the same event ID
without being treated as the same event.

A duplicate within the retained history is not delivered again.
The history is held in memory and older entries are removed when the
limit is exceeded. An event may be lost when there are no matching
subscribers or when subscriber queues are full. The bus does not persist
events across process restarts.

This is bounded, best-effort delivery with duplicate suppression. It is
not durable exactly-once processing. An event that has been removed from
the bounded history may be accepted again.

### Peer forwarding

The forwarding worker subscribes to `file.added` events and forwards
event metadata to registered peers. The ordinary Week 6 peer endpoint is
`POST /v1/events`. Later secure deployment uses the private
`POST /v1/peer/announce` endpoint instead.

The receiving node validates and publishes the event to its own local
bus. Duplicate detection helps prevent the same event from circulating
indefinitely while its key remains in the retained history.

Forwarding is not a guarantee of eventual delivery. A peer can be
unavailable or reject a request. The forwarding adapter records an
individual peer failure and continues attempting the remaining peers
in the current snapshot. It stops early if the forwarding context is
cancelled. The bus does not provide a durable retry log or automatic
replay after a restart.

The Week 6 HTTP peer communication is unauthenticated and is intended
for the local coursework demonstration. Later security work adds
authenticated peer communication.

### HTTP event endpoint

`POST /v1/events` accepts one JSON event.

| Request or condition | HTTP status | Meaning |
|---|---:|---|
| Valid new event | 202 | Event accepted by the local bus |
| Previously seen event | 200 | Duplicate recognised |
| Invalid event or JSON | 400 | Request rejected |
| Unsupported media type | 415 | JSON content type required |
| Unsupported method | 405 | Only POST is supported |
| Closed event bus | 503 | Event service unavailable |

Example request:

    POST /v1/events
    Content-Type: application/json

    {
      "id": "live-001",
      "kind": "file.added",
      "origin": "node-a",
      "name": "integration-demo.txt"
    }

A new event returns HTTP 202 with delivery counts. A duplicate returns
HTTP 200 with `duplicate` set to true.

### Verification

The Week 6 tests cover event validation, independent subscribers,
topic filtering, full subscriber queues, duplicate handling,
cancellation, bus closure and concurrent publishing.

The two-process demonstration recorded in the Week 6 evidence showed
successful peer registration. Posting a new event to Node A returned
HTTP 202 with three local deliveries and zero drops. Node B recorded
the event through its audit and metrics consumers. Reposting the same
event returned HTTP 200 with `duplicate: true`.

The development verification also included the full Go test suite,
acceptance tests, race-enabled acceptance tests and `go vet ./...`.
The corresponding commands and observed results should be taken from
the Week 6 evidence record, rather than treating the examples in this
document as terminal transcripts.

### Limitations

The event bus and duplicate history are in-memory. Queue acceptance
does not prove that an event was processed. Events can be dropped when
queues are full, and a failed peer notification is not guaranteed to
be delivered later. Week 10 reconciliation addresses file-state
differences separately; it does not turn the event bus into durable
message storage.

---

## Week 7 — File storage and integrity

### Purpose

Week 7 adds local file-content storage. Unlike the earlier metadata-only
event and gRPC work, this stage stores actual file bytes and maintains
metadata describing each committed file.

The storage implementation validates file names, enforces a per-file
size limit, checks the declared content length and SHA-256 digest, and
uses a temporary file before committing the stored file.

### File metadata

The storage catalogue records the following information:

| Field | Meaning |
|---|---|
| `name` | Stored file name |
| `size` | Number of bytes |
| `sha256` | SHA-256 digest of the file contents |
| `modified_unix` | Modification time as a Unix timestamp |
| `version` | File version used by the later versioned storage implementation |
| `writer_id` | Node identity associated with a versioned file |

The version and writer fields support the later CW2 reconciliation
work. They should not be interpreted as proof that the original Week 7
storage stage already implemented distributed conflict resolution.

### File names and size limits

The application configures a maximum file size of 10 MiB
(10 × 1024 × 1024 bytes) per file.

File names must be between 1 and 128 characters. They must begin with
an ASCII letter or digit and may contain ASCII letters, digits, full
stops, underscores and hyphens. Names containing `..`, path separators,
a trailing full stop or reserved Windows device names are rejected.

These checks prevent a supplied file name from being used as an
arbitrary filesystem path.

### Write and integrity process

A file write uses the following checks and operations:

1. Validate the file name and storage configuration.
2. Check that the declared size is non-negative and within the configured
   maximum.
3. Require a SHA-256 value in the expected 64-character hexadecimal form.
4. Write the incoming bytes to a temporary file while calculating the
   actual SHA-256 digest.
5. Check that the received byte count matches the declared size and that
   there is no additional content.
6. Compare the calculated digest with the supplied digest.
7. Check the operation context and complete the temporary-file write.
8. Commit the file using a rename and update the in-memory catalogue.

A failed write must not be treated as a successful committed file.
The storage implementation uses temporary files so incomplete writes
are not exposed as completed files.

### Recovery after restart

At startup, the storage layer rebuilds its catalogue by examining the
configured data directory. It checks that stored entries are regular
files, rejects symbolic links and invalid entries, checks file sizes,
and calculates SHA-256 digests for recovered files.

Abandoned Week 7 temporary files are removed during recovery. The
catalogue is replaced only after the recovery scan has completed
successfully. In secure versioned mode, the later recovery path also
restores versioned storage state.

The data directory must be treated as application-owned storage.
It must not be writable by untrusted processes.

### Verification

The Week 7 evidence is stored in:

- `evidence/week07/evidence-record.md`
- `evidence/week07/storage-verification-2026-11-30.txt`
- `evidence/week07/test-results.txt`

These records contain the actual development checks and results.
They should be used as the source for any detailed claims about
individual test cases or terminal output.

The storage verification covers the implementation's file validation
and integrity behaviour, including invalid digests, size limits,
replacement behaviour and temporary-file cleanup. The test-results
file records the test execution for this stage.

### Limitations

The storage catalogue is local to each node. A successful local write
does not by itself replicate the file to other nodes. Distributed
metadata comparison, version selection and peer-to-peer file fetching
are later integration features.

---

## Week 8 — Docker Compose deployment configuration

### Purpose

Week 8 packages the application as three independently configured
nodes using Docker Compose. Each node uses the same application image
but has its own node identity, network addresses, peer seeds and
persistent data volume.

The services are `node-a`, `node-b` and `node-c`. They communicate
over a dedicated Docker bridge network.

### Node configuration

| Setting | Node A | Node B | Node C |
|---|---|---|---|
| Node identity | `node-a` | `node-b` | `node-c` |
| HTTP host port | 8081 | 8082 | 8083 |
| HTTP container port | 8080 | 8080 | 8080 |
| gRPC container port | 9090 | 9090 | 9090 |
| Data directory | `/data` | `/data` | `/data` |
| Docker volume | `data-a` | `data-b` | `data-c` |

Each node listens on `0.0.0.0:8080` for HTTP and
`0.0.0.0:9090` for gRPC inside its container. The host HTTP ports
are mapped to the same internal HTTP port on each service.

### Listen and advertised addresses

A listen address tells a service where to accept incoming connections.
An advertised address tells other nodes which address to use when
connecting to it.

The Compose configuration advertises the Docker service names:

| Node | HTTP advertised address | gRPC advertised address |
|---|---|---|
| Node A | `http://node-a:8080` | `node-a:9090` |
| Node B | `http://node-b:8080` | `node-b:9090` |
| Node C | `http://node-c:8080` | `node-c:9090` |

Docker's internal DNS resolves these service names on the Compose
network. DNS resolution does not itself register peers, authenticate
them or synchronise files.

### Peer seeds and storage

Each node is configured with the other two nodes as peer seeds.
For example, Node A uses `node-b:9090,node-c:9090`.

Each service has a separate named volume mounted at `/data`. This
keeps the nodes' storage separate rather than making them use one
shared directory. The application uses `DATA_DIR` to select its
local storage directory.

The named volumes are intended to preserve data when containers are
stopped and recreated. Running `docker compose down -v` removes the
Compose volumes and their stored data.

### Configuration precedence

The application supports command-line flags, environment variables
and built-in defaults. Command-line flags take precedence over
environment variables, which take precedence over defaults.

The Week 8 Compose configuration uses environment variables including:

- `NODE_ID` — node identity.
- `HTTP_ADDR` — HTTP listen address.
- `GRPC_ADDR` — gRPC listen address.
- `HTTP_ADVERTISE` — HTTP address advertised to peers.
- `GRPC_ADVERTISE` — gRPC address advertised to peers.
- `DATA_DIR` — local storage directory.
- `PEER_SEEDS` — other nodes' gRPC addresses.

Configuration is validated during startup. The `.env.example` file
provides configurable application and image settings; it should not
contain credentials or private keys.

### Health and readiness

The application provides two separate HTTP endpoints:

| Endpoint | Purpose |
|---|---|
| `GET /healthz` | Reports the node's local liveness and identity |
| `GET /readyz` | Reports the node's local readiness and identity |

Both endpoints return JSON. `/healthz` reports `status: ok`, while
`/readyz` reports `status: ready`. A successful readiness response
does not prove that other nodes are reachable or that files have
been synchronised.

The Compose health check uses the local readiness endpoint. It is
not a health check for the complete distributed system.

### Deployment verification and limitations

The Week 8 evidence records the Docker environment, Compose deployment,
Go quality checks and storage recovery checks. The three-node
deployment uses separate volumes and a private Docker network.
Consult the Week 8 evidence files for the actual build, startup,
health-check and persistence results.

The original Week 8 Compose deployment uses plaintext communication.
The separate Week 9 secure Compose configuration adds TLS and
peer authentication while retaining the Week 8 deployment.

---

## Week 9 — Secure deployment and communication

### Purpose

Week 9 introduces a separate secure deployment for the three-node
application. Public API requests use HTTPS and JWT authentication.
Communication between trusted nodes uses mutual TLS (mTLS) and
peer identity checks.

The original Week 8 Compose deployment remains a separate
plaintext demonstration.

### Secure deployment and ports

The secure deployment is defined in `compose.secure.yaml`.

| Service | Internal port | Purpose |
|---|---:|---|
| HTTPS API | 8443 | Public application API |
| gRPC | 9443 | Remote file metadata service |
| Private peer HTTPS | 9444 | Peer announcements, membership and file transfer |

The host publishes the HTTPS API ports as follows:

| Node | Host port | Container port |
|---|---:|---:|
| Node A | 8441 | 8443 |
| Node B | 8442 | 8443 |
| Node C | 8443 | 8443 |

The gRPC and private peer HTTPS ports are internal to the Compose
network and are not published to the host by this deployment.

### HTTPS and JWT authentication

The public API uses server certificates signed by the coursework
certificate authority. Clients verify the server certificate using
the CA certificate. Required security mode does not fall back to
plaintext HTTP.

`GET /healthz` is exempt from public JWT authentication so that
liveness can be checked. Other public API routes require a valid
bearer JWT in secure mode. The token validator checks the configured
issuer and audience, token time claims, subject and role.

The roles are:

- `reader` — permits read requests.
- `writer` — permits write requests.

GET requests require the reader role, except that `POST /v1/events`
is a write operation and requires the writer role. Other non-GET
public API requests require the writer role.

A missing or invalid token is rejected with HTTP 401. A valid token
without the required role is rejected with HTTP 403. The readiness
route is not exempt from JWT authentication in secure mode.

Example liveness check:

    curl --cacert secrets-renewed/ca.crt https://localhost:8441/healthz

Protected routes also require an appropriate bearer token. Tokens,
private keys and other credentials must not be included in evidence
or committed to the repository.

### Mutual TLS between nodes

The gRPC service uses TLS client-certificate verification in secure
mode. The server checks the verified peer certificate identity.
The gRPC metadata request also uses JWT authentication. The requester
ID must match the authenticated identity rather than being accepted
as an unverified claim.

Private peer communication uses HTTPS on port 9444. Peer HTTP
addresses use HTTPS URLs on this port, rather than the public API
port or the gRPC port.

The private peer listener provides:

| Endpoint | Method | Purpose |
|---|---|---|
| `/v1/peer/announce` | POST | Receives event metadata from an authenticated peer |
| `/v1/peer/membership` | POST | Receives an authenticated membership announcement |
| `/v1/peer/files/{name}` | GET, POST | Downloads or uploads file contents between peers |

These routes are served by the private peer listener. They are not
ordinary public API routes. The handlers require a verified client
certificate and validate the peer identity against the registered
peer information.

Peer identities use a URI SAN in the form
`spiffe://cw2.local/{peerID}`. The peer announcement handler checks
that the event origin matches the authenticated peer identity.
The membership handler checks that the announced address matches
the enrolled peer address.

### gRPC metadata service

The `FileService.ListFiles` RPC returns file metadata and the identity
of the responding node. It does not transfer file contents.

In secure mode, the gRPC server checks the mTLS certificate identity
and JWT claims. The requester ID must match the authenticated peer
identity and the token subject. The RPC client sends the token as
authorization metadata.

### Development credentials and configuration

The `cmd/devcert` helper generates the coursework certificate
authority and node certificates. The `cmd/devtoken` helper creates
short-lived reader or writer tokens for testing.

The CA private key must remain on the host and must not be mounted
into application containers. Node private keys and the JWT signing
key are stored under the ignored `secrets-renewed` directory and
mounted read-only where required.

The secure deployment uses `SECURITY_MODE=required` and the
configured TLS, CA and JWT settings. Development certificates and
the shared coursework JWT signing key are for the closed coursework
environment, not production credentials.

### Verification and limitations

The Week 9 evidence record documents the secure deployment and
security checks. The recorded checks include Compose configuration
validation, image builds, secure container health, public API
authentication and role checks, private peer certificate enforcement
and remote gRPC metadata access.

The evidence also records the Go test, acceptance and race-enabled
acceptance checks. Use the evidence record for the exact commands
and observed results.

The coursework certificates and shared JWT key are development
credentials. They are not intended for deployment on an untrusted
public network.

---

## Week 10 — Membership, reconciliation and conflict handling

### Purpose

Week 10 integrates peer membership, versioned file metadata and
periodic reconciliation. The aim is to allow nodes to discover
current peer state and repair differences in their stored files.

Membership state and file state have different persistence and
lifecycle rules. Membership replay-protection watermarks are persisted.
The active peer registry is maintained in memory and refreshed by
authenticated announcements.

### Peer membership

Membership announcements contain:

| Field | Meaning |
|---|---|
| `id` | Announcing node identity |
| `address` | HTTPS peer address |
| `incarnation` | Node incarnation value |
| `sequence` | Announcement sequence number |

The private `/v1/peer/membership` endpoint requires a verified
client certificate. The authenticated peer must already be enrolled,
and the announced address must match the registered HTTP address.

The membership table checks that the announcement identity matches
the authenticated peer. It also checks the incarnation and sequence
values to reject stale or replayed announcements. Replay-protection
watermarks are persisted before an announcement is acknowledged.

The membership table is configured with a maximum of 128 entries
and a four-second active-peer TTL. Active peer registrations are
held in memory and expire when they are no longer refreshed.

A successful membership update returns HTTP 202. A replay is rejected
with HTTP 409. Invalid peer identity or address is rejected, and
membership capacity or update failures are reported as service
errors.

### Versioned file metadata

Secure CW2 storage enables file versioning before startup recovery.
File metadata includes the file name, size, SHA-256 digest,
modification time, version and writer ID.

The version and writer ID allow nodes to compare file revisions.
The file contents are transferred separately over the private
mTLS peer HTTPS service. The gRPC `ListFiles` operation remains
a metadata operation.

### Periodic reconciliation

In secure mode, nodes periodically compare file metadata with peers.
The reconciliation process runs every five seconds. It uses the
gRPC metadata service to discover remote file state and the private
peer file endpoint to fetch selected file contents.

The file transfer is subject to the configured 10 MiB per-file
limit and content-integrity checks. A successful metadata comparison
does not by itself mean that file contents have been transferred;
the fetch and integrity checks are separate operations.

### Network and resource bounds

The default network operation timeout is two seconds. The
`-timeout` setting can change it, but configuration validation
requires a value greater than zero and no more than 30 seconds.

Both public and private HTTP servers use the configured timeout for
`ReadHeaderTimeout`, twice that value for `ReadTimeout` and
`WriteTimeout`, and 30 seconds for `IdleTimeout`. Graceful HTTP
shutdown also uses the configured timeout before falling back to
closing the server.

The legacy TCP listener permits at most 32 concurrent connection
handlers. A connection that sends no first byte is limited by a
first-byte deadline of at most 250 milliseconds (or the configured
timeout if shorter). The complete connection operation is also
bounded by the configured timeout.

Event forwarding makes at most three attempts. Each attempt has a
two-second timeout. Reconciliation runs every five seconds, uses
two workers and a bounded work queue, and limits each reconciliation
operation to 30 seconds. These limits bound individual operations;
they do not guarantee that an unavailable peer will complete work.

### Conflict policy

The reconciliation policy uses these rules:

1. The higher file version takes precedence.
2. If versions are equal, the lexicographically higher writer ID wins.
3. If the same writer ID and version are associated with different
   content, the condition is treated as equivocation and quarantined.

This policy gives nodes a deterministic comparison rule for competing
file revisions. Quarantining equivocation avoids silently treating
different contents with the same writer and version as an ordinary
version update.

### Verification and limitations

The Week 10 evidence record documents membership, replay protection,
reconciliation, peer failure and rejoin behaviour, and file transfer
checks. Use that record for the actual commands and observed outputs.

The event and message histories remain in memory and are not a fully
replicated durable history. Membership replay-protection state is
persisted, but active peer registrations are rebuilt and refreshed
at runtime. Reconciliation repairs file-state differences; it does
not make every event or message durable.

---

## Final API and protocol reference

This table describes the routes registered by the application.
The public API routes are served by the normal HTTP listener.
The `/v1/peer/` routes are served by the separate private peer
listener when secure mode is required.

### Local health and public API

| Endpoint | Method | Purpose | Secure-mode access |
|---|---|---|---|
| `/healthz` | GET | Local liveness and node identity | Public; JWT-exempt |
| `/readyz` | GET | Local readiness and node identity | Reader JWT required |
| `/v1/status` | GET, POST | Read or update simulated status | Reader for GET; writer for POST |
| `/v1/peers` | GET, POST | List or register peer information | Reader for GET; writer for POST |
| `/v1/files` | GET | List local file metadata | Reader JWT |
| `/v1/files/{name}` | GET, POST | Download or upload a local file | Reader for GET; writer for POST |
| `/v1/messages` | GET | Read the recent in-memory message inbox | Reader JWT |
| `/v1/remote-files?peer_id={id}` | GET | Retrieve file metadata from a selected peer | Reader JWT |
| `/v1/events` | POST | Publish event metadata to the local event bus | Writer JWT |
| `/v1/diagnostics` | GET | Return node, peer, file, event, transfer and membership statistics | Reader JWT |

In non-secure coursework stages, the JWT requirements in this table
do not apply. In secure mode, the public API uses HTTPS and JWT
authentication as described in Week 9.

### Private peer API

| Endpoint | Method | Purpose | Access control |
|---|---|---|---|
| `/v1/peer/announce` | POST | Receive peer event metadata | mTLS and registered peer identity |
| `/v1/peer/membership` | POST | Receive peer membership announcements | mTLS, enrolled identity and replay checks |
| `/v1/peer/files/{name}` | GET, POST | Transfer file contents between peers | mTLS and registered peer identity |

These routes are available through the private peer listener in
secure mode. They are not public API routes.

### File upload and download headers

The public file upload endpoint and private peer file upload endpoint
use the following headers:

| Header | Purpose |
|---|---|
| `X-File-Size` | Declared number of file bytes |
| `X-File-SHA256` | Expected SHA-256 digest |

Versioned private peer transfers also use:

| Header | Purpose |
|---|---|
| `X-File-Version` | Positive file version |
| `X-File-Writer-ID` | Valid writer node identity |

The receiving node checks the declared size and digest against the
received content. The configured maximum file size is 10 MiB.

### Common HTTP error behaviour

JSON API errors use an object with an `error` field. Examples include
`invalid_json`, `method_not_allowed`, `file_not_found`,
`file_too_large` and `file_integrity_failed`.

The exact status depends on the endpoint and failure:

| HTTP status | General meaning |
|---:|---|
| 400 | Invalid request, input or JSON |
| 401 | Authentication or verified certificate required |
| 403 | Authenticated identity or role is not authorised |
| 404 | Resource or registered peer not found |
| 405 | Method not supported; an `Allow` header is provided |
| 409 | Duplicate registration, replay or version conflict |
| 413 | Request or file exceeds its size limit |
| 415 | Unsupported or missing JSON media type |
| 422 | File integrity check failed |
| 500 | Internal storage or server error |
| 502 | Remote request failed |
| 503 | Service or peer unavailable |
| 504 | Remote request timed out or was cancelled |

Not every endpoint returns every status in this table. Refer to the
relevant week section for the endpoint-specific behaviour.

### Protocol summary

| Protocol | Use in the project | Important distinction |
|---|---|---|
| HTTP/HTTPS | REST API, event notification and peer file transfer | HTTPS protects secure-mode HTTP traffic |
| TCP | Week 4 inter-node message transport | Uses a four-byte unsigned big-endian length prefix |
| UDP | Week 4 datagram messaging | Delivery is not guaranteed |
| gRPC | Remote file metadata listing | Returns metadata, not file contents |
| Protocol Buffers | Defines gRPC request and response messages | Provides the shared message schema |
| JWT | Public API and secure gRPC authorisation | Carries the validated subject and role |
| mTLS | Authenticated communication between nodes | Verifies peer certificates and identities |

### Documentation and evidence note

This document describes the implemented application interfaces and
their development stages. Example requests and responses illustrate
the contract; they are not substitutes for terminal evidence.

The actual commands, environment details, test results and observed
failures belong in the corresponding evidence records under
`evidence/week06` through `evidence/week10` and
`evidence/final-integration`.

The route list above is based on the application route registrations.
The diagnostics endpoint returns a live operational snapshot. The
application does not register `/v1/membership` or `/v1/peer/hello`.
