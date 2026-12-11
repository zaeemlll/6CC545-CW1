# Week 6 evidence record

**Student number:** 100874830

**Week:** Week 6 — Event publishing and peer notification

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `week06`

**Commit hash:** `8e090f4cd9fbbf2519904e580a7a87594aef8de9`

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

The following commands were executed during the Week 6 implementation and verification:

```bash
go test ./internal/events -count=1 -timeout 30s
go test -tags acceptance ./internal/events -count=1 -timeout 30s
go test -race -tags acceptance ./internal/events -count=1 -timeout 30s
go test -tags acceptance ./internal/events -run '^TestPublishWhileSubscribersJoinAndLeave$' -count=1 -v -timeout 30s
go test -race -tags acceptance ./internal/events -run '^TestPublishWhileSubscribersJoinAndLeave$' -count=1 -v -timeout 30s
go test ./internal/app -count=1 -timeout 30s
go test ./... -count=1 -timeout 90s
go test -tags acceptance ./... -count=1 -timeout 120s
go test -race -tags acceptance ./... -count=1 -timeout 180s
go test -race ./... -count=1 -timeout 120s
go build ./...
go mod verify
go vet ./...
git diff --check
go version
go env GOOS GOARCH CGO_ENABLED CC GOMOD
cc --version
```

## Observed results

**Verification scope:** The immutable `week06` tag identifies the historical checkpoint at `8e090f4cd9fbbf2519904e580a7a87594aef8de9`. The later Week 6 implementation is recorded in commit `b0b7769783804725820dfe54b7e7c1773cf93008`. The verification commands below were run on the working tree based on that later commit. At the time, `internal/httpapi/stored_file_test.go` also contained an unstaged Week 7 change, so the full-suite results describe the working tree, not a completely clean checkout of the commit.

### Test and verification results

- The targeted event package tests passed.
- The race-enabled event acceptance tests passed.
- `TestPublishWhileSubscribersJoinAndLeave` passed, both normally and with the Go race detector.
- The application package tests passed.
- The full Go test suite passed.
- The full acceptance test suite passed.
- The full race-enabled acceptance test suite passed using `-timeout 180s`.
- The ordinary race-enabled full test suite passed.
- `go mod verify` reported `all modules verified`.
- `go build ./...` completed without errors.
- `go vet ./...` completed without reporting issues.
- `git diff --check` completed without reporting whitespace errors.

### Actual command output

**1. Event package tests**

```text
$ go test ./internal/events -count=1 -timeout 30s
ok      example.edu/6cc545/cw1/internal/events  1.082s

$ go test -race -tags acceptance ./internal/events -count=1 -timeout 30s
ok      example.edu/6cc545/cw1/internal/events  1.471s

$ go test -tags acceptance ./internal/events -count=1 -timeout 30s
ok      example.edu/6cc545/cw1/internal/events  0.452s
```

**2. Subscriber join/leave acceptance test**

```text
$ go test -tags acceptance ./internal/events -run '^TestPublishWhileSubscribersJoinAndLeave$' -count=1 -v -timeout 30s
=== RUN   TestPublishWhileSubscribersJoinAndLeave
--- PASS: TestPublishWhileSubscribersJoinAndLeave (0.00s)
PASS
ok      example.edu/6cc545/cw1/internal/events  0.737s

$ go test -race -tags acceptance ./internal/events -run '^TestPublishWhileSubscribersJoinAndLeave$' -count=1 -v -timeout 30s
=== RUN   TestPublishWhileSubscribersJoinAndLeave
--- PASS: TestPublishWhileSubscribersJoinAndLeave (0.00s)
PASS
ok      example.edu/6cc545/cw1/internal/events  1.412s
```

**3. Application package tests**

```text
$ go test ./internal/app -count=1 -timeout 30s
ok      example.edu/6cc545/cw1/internal/app     0.697s
```

**4. Full Go test suite**

```text
$ go test ./... -count=1 -timeout 90s
?       example.edu/6cc545/cw1/api/files/v1     [no test files]
?       example.edu/6cc545/cw1/cmd/deploycheck  [no test files]
ok      example.edu/6cc545/cw1/cmd/devcert      0.509s
?       example.edu/6cc545/cw1/cmd/devtoken     [no test files]
?       example.edu/6cc545/cw1/cmd/ipcclient    [no test files]
?       example.edu/6cc545/cw1/cmd/node [no test files]
?       example.edu/6cc545/cw1/cmd/probe        [no test files]
?       example.edu/6cc545/cw1/cmd/request      [no test files]
ok      example.edu/6cc545/cw1/examples/firstfunction   0.924s
?       example.edu/6cc545/cw1/examples/jsonmodel       [no test files]
ok      example.edu/6cc545/cw1/internal/app     0.947s
ok      example.edu/6cc545/cw1/internal/config  1.218s
ok      example.edu/6cc545/cw1/internal/events  2.492s
ok      example.edu/6cc545/cw1/internal/httpapi 3.916s
ok      example.edu/6cc545/cw1/internal/ipc     2.434s
ok      example.edu/6cc545/cw1/internal/membership      1.859s
ok      example.edu/6cc545/cw1/internal/model   2.961s
ok      example.edu/6cc545/cw1/internal/peerfiles       5.578s
ok      example.edu/6cc545/cw1/internal/rpcfiles        3.939s
ok      example.edu/6cc545/cw1/internal/security        5.369s
ok      example.edu/6cc545/cw1/internal/state   4.365s
ok      example.edu/6cc545/cw1/internal/storage 9.400s
ok      example.edu/6cc545/cw1/internal/syncstate      5.387s
?       example.edu/6cc545/cw1/internal/transfer        [no test files]
```

**5. Full acceptance test suite**

```text
$ go test -tags acceptance ./... -count=1 -timeout 120s
?       example.edu/6cc545/cw1/api/files/v1     [no test files]
?       example.edu/6cc545/cw1/cmd/deploycheck  [no test files]
ok      example.edu/6cc545/cw1/cmd/devcert      1.089s
?       example.edu/6cc545/cw1/cmd/devtoken     [no test files]
?       example.edu/6cc545/cw1/cmd/ipcclient    [no test files]
?       example.edu/6cc545/cw1/cmd/node [no test files]
?       example.edu/6cc545/cw1/cmd/probe        [no test files]
?       example.edu/6cc545/cw1/cmd/request      [no test files]
ok      example.edu/6cc545/cw1/examples/firstfunction   0.599s
?       example.edu/6cc545/cw1/examples/jsonmodel       [no test files]
ok      example.edu/6cc545/cw1/internal/app     1.195s
ok      example.edu/6cc545/cw1/internal/config  1.297s
ok      example.edu/6cc545/cw1/internal/events  1.723s
ok      example.edu/6cc545/cw1/internal/httpapi 3.558s
ok      example.edu/6cc545/cw1/internal/ipc     2.457s
ok      example.edu/6cc545/cw1/internal/membership      3.761s
ok      example.edu/6cc545/cw1/internal/model   2.580s
ok      example.edu/6cc545/cw1/internal/peerfiles       5.390s
ok      example.edu/6cc545/cw1/internal/rpcfiles        4.688s
ok      example.edu/6cc545/cw1/internal/security        5.090s
ok      example.edu/6cc545/cw1/internal/state   5.457s
ok      example.edu/6cc545/cw1/internal/storage 9.740s
ok      example.edu/6cc545/cw1/internal/syncstate 5.199s
ok      example.edu/6cc545/cw1/internal/transfer 5.984s
```

**6. Full race-enabled acceptance test suite**

```text
$ go test -race -tags acceptance ./... -count=1 -timeout 180s
?       example.edu/6cc545/cw1/api/files/v1     [no test files]
?       example.edu/6cc545/cw1/cmd/deploycheck  [no test files]
ok      example.edu/6cc545/cw1/cmd/devcert      2.745s
?       example.edu/6cc545/cw1/cmd/devtoken     [no test files]
?       example.edu/6cc545/cw1/cmd/ipcclient    [no test files]
?       example.edu/6cc545/cw1/cmd/node [no test files]
?       example.edu/6cc545/cw1/cmd/probe        [no test files]
?       example.edu/6cc545/cw1/cmd/request      [no test files]
ok      example.edu/6cc545/cw1/examples/firstfunction   2.262s
?       example.edu/6cc545/cw1/examples/jsonmodel       [no test files]
ok      example.edu/6cc545/cw1/internal/app     3.570s
ok      example.edu/6cc545/cw1/internal/config  2.657s
ok      example.edu/6cc545/cw1/internal/events  4.020s
ok      example.edu/6cc545/cw1/internal/httpapi 5.520s
ok      example.edu/6cc545/cw1/internal/ipc     3.954s
ok      example.edu/6cc545/cw1/internal/membership      4.700s
ok      example.edu/6cc545/cw1/internal/model   5.512s
ok      example.edu/6cc545/cw1/internal/peerfiles       7.423s
ok      example.edu/6cc545/cw1/internal/rpcfiles        7.357s
ok      example.edu/6cc545/cw1/internal/security        6.537s
ok      example.edu/6cc545/cw1/internal/state   5.875s
ok      example.edu/6cc545/cw1/internal/storage 10.082s
ok      example.edu/6cc545/cw1/internal/syncstate 5.977s
ok      example.edu/6cc545/cw1/internal/transfer 5.877s
```

**7. Full ordinary race-enabled test suite**

```text
$ go test -race ./... -count=1 -timeout 120s
?       example.edu/6cc545/cw1/api/files/v1     [no test files]
?       example.edu/6cc545/cw1/cmd/deploycheck  [no test files]
ok      example.edu/6cc545/cw1/cmd/devcert      1.542s
?       example.edu/6cc545/cw1/cmd/devtoken     [no test files]
?       example.edu/6cc545/cw1/cmd/ipcclient    [no test files]
?       example.edu/6cc545/cw1/cmd/node [no test files]
?       example.edu/6cc545/cw1/cmd/probe        [no test files]
?       example.edu/6cc545/cw1/cmd/request      [no test files]
ok      example.edu/6cc545/cw1/examples/firstfunction   1.987s
?       example.edu/6cc545/cw1/examples/jsonmodel       [no test files]
ok      example.edu/6cc545/cw1/internal/app     3.334s
ok      example.edu/6cc545/cw1/internal/config  2.039s
ok      example.edu/6cc545/cw1/internal/events  2.544s
ok      example.edu/6cc545/cw1/internal/httpapi 4.570s
ok      example.edu/6cc545/cw1/internal/ipc     4.892s
ok      example.edu/6cc545/cw1/internal/membership 3.732s
ok      example.edu/6cc545/cw1/internal/model 5.013s
ok      example.edu/6cc545/cw1/internal/peerfiles 6.102s
ok      example.edu/6cc545/cw1/internal/rpcfiles 5.920s
ok      example.edu/6cc545/cw1/internal/security 6.433s
ok      example.edu/6cc545/cw1/internal/state 5.924s
ok      example.edu/6cc545/cw1/internal/storage 10.012s
ok      example.edu/6cc545/cw1/internal/syncstate 5.954s
?       example.edu/6cc545/cw1/internal/transfer [no test files]
```

**8. Build, module and static checks**

```text
$ go build ./...
[Returned to the shell prompt with no output]

$ go mod verify
all modules verified

$ go vet ./...
[Returned to the shell prompt with no output]

$ git diff --check
[Returned to the shell prompt with no output]
```

**9. Environment details**

```text
$ go version
go version go1.27.1 darwin/amd64

$ go env GOOS GOARCH CGO_ENABLED CC GOMOD
darwin
amd64
1
clang
/Users/xami/Downloads/6CC545-CW1/source/go.mod

$ cc --version
Apple clang version 16.0.0 (clang-1600.0.26.6)
Target: x86_64-apple-darwin23.5.0
Thread model: posix
InstalledDir: /Library/Developer/CommandLineTools/usr/bin
```

### Changes after the original Week 6 checkpoint

**Later implementation commit:** `b0b7769783804725820dfe54b7e7c1773cf93008` — Complete Week 6 event forwarding and acceptance tests.

The original `week06` tag remains at the historical checkpoint. The later implementation was committed to `cw2-development`; the historical tag was not moved.

In the later implementation, the forwarding worker uses a drop handler after its bounded retry attempts. It records a failed event and continues processing later events instead of restarting its subscription. The peer forwarding adapter also continues trying the remaining peers when one peer fails and checks for context cancellation. These changes were covered by additional Week 6 tests.

### Live peer-forwarding demonstration — 29 November 2026

A manually submitted event was sent to Node A using the HTTP events endpoint.

**Event:** `week06-live-002`

**Node A submission response:**

```text
HTTP/1.1 202 Accepted
Content-Type: application/json; charset=utf-8
X-Content-Type-Options: nosniff
Date: Sun, 29 Nov 2026 18:24:38 GMT
Content-Length: 46

{"delivered":3,"dropped":0,"duplicate":false}
```

**Node A audit and metrics output:**

```text
2026/11/29 23:24:38 event audit id=week06-live-002 kind=file.added origin=node-a name=forward-check-2.txt
2026/11/29 23:24:38 event metrics kind=file.added total=3
```

**Node B audit and metrics output:**

```text
2026/11/29 23:24:38 event metrics kind=file.added total=4
2026/11/29 23:24:38 event audit id=week06-live-002 kind=file.added origin=node-a name=forward-check-2.txt
```

The same event was then submitted to Node B again.

**Node B duplicate response:**

```text
HTTP/1.1 200 OK
Content-Type: application/json; charset=utf-8
X-Content-Type-Options: nosniff
Date: Sun, 29 Nov 2026 18:24:53 GMT
Content-Length: 45

{"delivered":0,"dropped":0,"duplicate":true}
```

The output confirms that Node A accepted the event, Node B received and processed it, and Node B recognised the repeated event ID as a duplicate without delivering it again.

This was a manually submitted HTTP event. It did not demonstrate automatic event publication following a file upload.

The earlier live demonstration used event ID `week06-live-001`. Node A and Node B both logged that event at `21:32:24` on 29 November 2026.

The CW1 baseline test was also rerun separately using the original `final-cw1` commit. It passed: all eight packages containing tests returned `ok`, while five packages reported `[no test files]`. An original pre-Week 6 test transcript was not retained, so this baseline result is recorded as a summary rather than a raw transcript.

## Failure case and diagnosis

The event bus uses bounded queues for each subscriber. If a subscriber's queue is full, the new event is dropped for that subscriber rather than blocking the publisher. This prevents a slow subscriber from delaying other subscribers.

The bus records an event ID in its bounded duplicate history before attempting delivery. As a result, an event dropped by every subscriber, or published when there are no subscribers, may still be recognised as a duplicate if it is submitted again with the same ID while that ID remains in the history.

This means that the event bus provides best-effort in-memory delivery rather than durable message delivery. A dropped event is not automatically stored for later replay.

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

## Supplementary event-bus verification — 11 December 2026

A later verification was run against the working tree based on commit
`ec602d6c3102edc22dcefbe15561f7977ce623cf`. It is supplementary evidence
and does not change the original `week06` tag or claim that these tests
were run at the original Week 6 checkpoint.

The following acceptance tests passed, both normally and with the Go
race detector:

- `TestTwoSubscribersAndTopics`
- `TestSlowSubscriberDropsNewest`
- `TestCancelAndCloseAreIdempotent`
- `TestPublishCancelCloseConcurrent`
- `TestBufferedEventsDrainAfterCancelAndClose`
- `TestTwentyEventsFastAndSlowSubscribers`

The slow-subscriber test and the twenty-event fast/slow subscriber test
passed. The latter verifies that the fast subscribers received all 20
events while the slow subscriber received 4 and dropped 16. Cancellation,
shutdown and buffered-event draining tests also passed.

The actual command output and Go environment are retained in
`evidence/week06/event-bus-supplementary-2026-12-11.txt`.

This was automated supplementary verification, not a separate live
two-subscriber demonstration. It does not replace the historical
Week 6 evidence or establish durable event delivery.

## Sources and AI-use disclosure

I consulted the supplied Week 6 workbook, Week 6 task instructions, final integration guidance, Go documentation on channels and concurrency, and the existing CW1 application.