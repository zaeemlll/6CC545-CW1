# Week 6 evidence record

**Student number:** 100874830

**Week:** Week 6 — Event publishing and peer notification

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `week06`

**Checkpoint commit:** `8e090f4cd9fbbf2519904e580a7a87594aef8de9`

**Go version / OS:** `go1.27.1 darwin/amd64`

**Go environment:** `GOOS=darwin`, `GOARCH=amd64`, `CGO_ENABLED=1`, `CC=clang`

**C compiler:** Apple Clang 16.0.0

## Shared event bus ownership

The application creates and owns one bounded event bus during startup using `events.New(64)`. It passes the shared bus to the HTTP events handler and creates separate subscriptions for audit logging, metrics and peer forwarding. The bus is not created separately inside request handlers.

## CW1 baseline test result

The original `final-cw1` commit was checked in a separate worktree on 29 November 2026. This is a baseline rerun; an original pre-Week 6 test transcript was not retained.

**Baseline commit:** `e4f5f141c94a9b1e66b3189d05365619f9c50466`

**Command:** `cd /tmp/6cc545-cw1-baseline/source && go test ./... -count=1 -timeout 120s`

**Observed result:** Passed. All 8 packages containing tests returned `ok`; 5 packages reported `[no test files]`. No test failures were reported.


## Commands actually executed

- `go test ./internal/events -count=1 -timeout 30s`
- `go test -race -tags acceptance ./internal/events -count=1 -timeout 60s`
- `go test -tags acceptance ./internal/events -run '^TestPublishWhileSubscribersJoinAndLeave$' -count=1 -v -timeout 30s`
- `go test -race -tags acceptance ./internal/events -run '^TestPublishWhileSubscribersJoinAndLeave$' -count=1 -v -timeout 30s`
- `go test ./internal/app -count=1 -timeout 30s`
- `go test ./... -count=1 -timeout 90s`
- `go test -tags acceptance ./... -count=1 -timeout 120s`
- `go test -race -tags acceptance ./... -count=1 -timeout 240s`
- `go mod verify`
- `go build ./...`
- `go test -race ./... -count=1 -timeout 120s`
- `go vet ./...`
- `git diff --check`
- `go version`
- `go env GOOS GOARCH CGO_ENABLED CC GOMOD`
- `cc --version`

## Observed results

**Verification scope:** The original `week06` tag identifies the historical checkpoint. The join/leave tests and the full race-enabled acceptance run on 29 November 2026 were later checks of the current working tree, which includes audit changes not present in that tag. They must not be treated as test results from the original tagged commit.

- The targeted event tests passed.
- The race-enabled event acceptance tests passed.
- `TestPublishWhileSubscribersJoinAndLeave` passed 100 subscribe/publish/cancel cycles, both normally and with the Go race detector.
- The full race-enabled acceptance suite passed with `-timeout 240s`; no race warnings or test failures were reported.
- The application package tests passed.
- The full Go test suite passed.
- The full acceptance test suite passed.
- The full race-enabled acceptance test suite passed.
- `go mod verify` reported that all modules were verified.
- `go build ./...` completed without errors.
- The ordinary race-enabled full test suite passed.
- `go vet ./...` reported no issues.
- `git diff --check` reported no whitespace errors.
- Registering Node B with Node A returned HTTP 201.
- Registering Node A with Node B returned HTTP 201.
- Posting event `live-001` to Node A returned HTTP 202 with `delivered: 3`, `dropped: 0` and `duplicate: false`.
- Node A logged the event through its audit and metrics consumers.
- Node B also logged the event through its audit and metrics consumers.
- Posting the same event to Node B again returned HTTP 200 with `delivered: 0`, `dropped: 0` and `duplicate: true`.

This demonstration used a manually submitted event through the HTTP endpoint. It demonstrated peer forwarding and duplicate detection, but did not demonstrate a file upload automatically generating the event.

At the original Week 6 checkpoint, forwarding made up to two attempts per event, with a two-second timeout per attempt. If both attempts failed, the worker reported the error and restarted its subscription. The failed event was not replayed. The original peer adapter also stopped processing its peer list at the first peer error.

## Failure case and diagnosis

The implementation uses bounded subscriber queues. When a subscriber queue is full, the newest attempted event is dropped for that subscriber. The publisher does not wait for a slow subscriber.

The bus records an event in its bounded duplicate history before attempting subscriber delivery. Therefore, an event that is dropped by every subscriber, or published when there are no subscribers, cannot simply be retried using the same event ID during the retained history period.

This is an intentional best-effort delivery policy, not guaranteed durable delivery.

## Design decision and alternative

I used Go channels to implement an in-process publish/subscribe event bus. Each subscriber has an independent bounded queue so that subscribers receive their own event rather than competing to consume from one shared channel.

The bus uses a drop-newest policy to prevent slow subscribers from blocking publishers. Cancellation and shutdown are coordinated by the bus to avoid unsafe channel closure.

A forwarding worker adapts the local event subscription to HTTP requests sent to registered peers. Event IDs and origins are preserved. The original implementation used bounded duplicate history to identify repeated event IDs while they remained in that history. This reduced duplicate forwarding but did not provide a permanent or guaranteed loop-prevention mechanism.

An alternative would be a durable external message broker. The current implementation uses Go channels because they are suitable for the local coursework eventing checkpoint, but they do not provide persistent storage or delivery guarantees.

## Remaining limitations at the Week 6 checkpoint

The following limitations describe the implementation at the Week 6 checkpoint. They are not a description of the final CW2 implementation.

- Event queues and duplicate history are held in memory.
- Delivery counts represent queue acceptance, not completed processing.
- Events can be dropped when queues are full.
- Events published without subscribers are not replayed later.
- The duplicate history retains only the most recent 4096 event keys.
- Peer forwarding uses HTTP without TLS or authentication at this checkpoint. Secure communication is addressed in later work.
- A failed forwarding operation is not guaranteed to be recovered. After the original worker's two attempts failed, the event was not replayed when the worker restarted its subscription.
- The original peer adapter stopped at the first peer error, so later peers in that snapshot might not receive the event.
- At this checkpoint, `file.added` events were published for files in the seed catalogue during application startup. A new file-registration operation did not automatically publish the event. File storage and transfer were addressed in later work.
- Durable peer reconciliation is not implemented at this checkpoint.

## Sources and AI-use disclosure

I consulted the supplied Week 6 workbook, Week 6 task instructions, final integration guidance, Go documentation on channels and concurrency, and the existing CW1 application.

ChatGPT assisted with explanations, implementation troubleshooting and documentation preparation. I ran the listed commands and live requests and checked the observed results.
