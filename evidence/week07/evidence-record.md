# Week 7 evidence record

**Student number:** 100874830

**Week:** Week 7 — Concurrent file storage and integrity (Tasks 7.1–7.8)

**Repository URL:** https://github.com/zaeemlll/6CC545-CW1.git

**Branch:** `cw2-development`

**Immutable tag:** `week07`

**Commit hash:** `e797246ec45224df4e1d331d1147fe0b67014955`

**Go version / OS:** `go1.27.1 darwin/amd64`

**Go environment:** `GOOS=darwin`, `GOARCH=amd64`, `CGO_ENABLED=1`, `CC=clang`.

**C compiler:** Apple Clang 16.0.0.

**Docker/Compose versions:** Not applicable to this Week 7 checkpoint.

## Commands actually executed

Commands were run from the `source/` directory unless otherwise stated.

- `go test -tags acceptance ./internal/storage -count=1 -timeout 60s -v`
- `go test ./internal/httpapi ./internal/rpcfiles ./internal/app -count=1 -timeout 60s -v`
- `go test ./... -count=1 -timeout 120s`
- `go test -tags acceptance ./... -count=1 -timeout 120s`
- `go test -race -tags acceptance ./... -count=1 -timeout 180s`
- `go build ./...`
- `go vet ./...`
- `go mod verify`
- `go version`
- `go env GOOS GOARCH CGO_ENABLED CC GOMOD`
- `cc --version`
- `git diff --check`

Additional commands executed on 30 November 2026:

- `go test ./internal/httpapi -run TestStoredFile -count=1 -v -timeout 60s`
- `go test -race -tags acceptance ./... -count=1 -timeout 180s`
- `go test ./... -count=1 -timeout 180s`
- `go build ./...`
- `go vet ./...`
- `go mod verify`

The terminal output is saved in `evidence/week07/test-results.txt`. The supplementary storage acceptance output is saved in `evidence/week07/storage-verification-2026-11-30.txt`.

## Observed results

- All 10 storage acceptance tests passed.
- Tests passed for filename validation, write/read operations, metadata consistency, failed writes, temporary-file cleanup, cancellation, missing files, concurrent same-name replacement, concurrent different-name writes, reader failure, zero-byte files, and sorted detached snapshots.
- HTTP tests passed for file upload, download, listing, invalid digest rejection, event publishing and unsupported listing methods.
- The gRPC storage catalogue adapter tests passed.
- The application integration test `TestWireStoresFilesThroughHTTP` passed. It uploaded a file through the wired application, checked the file listing, downloaded the content and observed the audit and metrics consumers receive the `file.added` event.
- The ordinary full Go test suite passed.
- The full acceptance test suite passed.
- The full race-enabled acceptance test suite passed.
- `go build ./...` completed without errors.
- `go vet ./...` reported no issues.
- `go mod verify` reported that all modules were verified.
- `git diff --check` reported no whitespace errors.
- The additional targeted HTTP tests passed on 30 November 2026.
- The additional full race-enabled acceptance suite passed on 30 November 2026. All packages with tests returned `ok`; packages without tests were reported as such.
- The ordinary full test suite also passed on 30 November 2026.
- The supplementary storage acceptance run on 30 November 2026 passed. It was run against the later working tree and included Week 8–10 recovery and versioning tests. This is supplementary verification, not evidence that those later features were part of the original Week 7 checkpoint.

## Failure case and diagnosis

`TestRejectedWritePreservesCommittedFile` tested three rejected replacements:

- An incorrect SHA-256 digest.
- More bytes than the declared size.
- A 17-byte upload against a 16-byte store limit.

After each rejection, the test reopened `safe.txt` and checked that its original content was unchanged. It also checked that the storage directory contained no leaked temporary files. Separate tests covered cancellation and source-reader failure.

The invalid-digest HTTP test confirmed that a rejected upload did not publish a `file.added` event.

The additional HTTP verification on 30 November 2026 tested that two subscribers receive the same `file.added` event, rejected upload requests publish no event, and a successful versioned upload publishes an event with the expected kind, filename, origin and non-empty ID.

The seven invalid-upload cases also passed: missing, invalid or negative size, oversized file, content-length mismatch, invalid filename and unsupported method.

The targeted HTTP run and the additional full race-enabled acceptance run were performed on the working tree, not on a clean checkout of the original Week 7 tag.

No race-detector or compiler failure occurred in the recorded test runs.

## Design decision and alternative

The Store uses a temporary file inside its storage root and verifies the received size and SHA-256 digest before committing the replacement. A lock protects the final replacement and metadata update. `Open` returns content and metadata from a consistent committed version.

The Store validates file names and expected metadata, enforces a maximum file size, verifies the actual byte count and digest, and avoids exposing incomplete writes. A failed replacement preserves the previous committed file. Snapshots are detached and sorted. The application publishes `file.added` only after a successful storage commit.

The application uses a 10 MiB maximum file size. This is an implementation decision, not a limit specified by the coursework.

The HTTP API provides POST and GET `/v1/files/{name}` for upload and download, and GET `/v1/files` for committed metadata. The gRPC service obtains metadata through an adapter to the existing file metadata model.

The `file.added` event is published after the storage commit. Event delivery is separate from storage success; a notification failure must not undo a committed file.

An alternative storage approach would be to write directly to the final destination file. The temporary-file approach avoids exposing incomplete replacement content before verification and commit.

The race-enabled tests found no data races in the executed test paths. This does not prove that every possible execution is race-free. The application integration test used an HTTP test server; it was not a separate live multi-node demonstration.

## Remaining limitations

The metadata catalogue is held in memory. Restart recovery is planned for Week 8 and is not claimed as a Week 7 feature.

Each node must own a separate storage directory. The process-local lock does not coordinate multiple processes sharing the same directory.

The temporary-file and rename approach was tested on macOS only. The tests do not establish identical rename behaviour on every operating system or filesystem, nor do they establish crash durability or power-loss persistence.

A generic source reader blocked inside `Read` cannot always be interrupted by checking its context. Network adapters need suitable read cancellation or deadlines.

The original Week 7 checkpoint and tag remain unchanged. The additional HTTP event tests and supporting evidence were verified and committed on 30 November 2026 in follow-up commit `983d02c`. Earlier tags remain unchanged.

The supplementary storage acceptance run included later Week 8–10 recovery and versioning tests. Those results should not be treated as evidence that the later features were part of the original Week 7 checkpoint.

## Sources and AI-use disclosure

I consulted the supplied Week 7 workbook, Week 7 task checklist, starter evidence template, merge instructions, final integration guide and Go documentation.

I ran the commands myself and reviewed the results recorded in this evidence.