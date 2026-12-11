#!/usr/bin/env bash
# Final CW2 acceptance run (CW2-RT0, CW2-AT1..AT7) from ONE commit, on a
# machine with the approved Go toolchain and Docker. Run from the submission
# root. Writes evidence/final/acceptance-run.txt. Synthetic data only; new
# credentials go to a private secrets-renewed/ folder that Git ignores; tokens stay in
# a private temp folder and are never printed.
set -Eeuo pipefail
cd "$(dirname "$0")/.."
transcript=${CW2_ACCEPTANCE_TRANSCRIPT:-evidence/final/acceptance-run.txt}
project=${CW2_FINAL_PROJECT:-cw2-final-acceptance-20261211}
mkdir -p evidence/final
if [ -e "$transcript" ]; then echo "FAILED: refusing to overwrite $transcript" >&2; exit 1; fi
exec > >(tee "$transcript") 2>&1
step() { printf '\n$ %s\n' "$*"; }
dc() {
  CW2_NODE_A_HOST_PORT=18451 \
  CW2_NODE_B_HOST_PORT=18452 \
  CW2_NODE_C_HOST_PORT=18453 \
    docker compose -p "$project" -f compose.secure.yaml "$@"
}
TMPV=$(mktemp)
tmp=""
cleanup_temps() {
  [ -z "$tmp" ] || rm -rf "$tmp"
  rm -f "$TMPV"
}
trap cleanup_temps EXIT
trap 'rc=$?; printf "\nFAILED (exit %s): %s\n" "$rc" "$BASH_COMMAND" >&2' ERR

echo "Date: $(date -u +%Y-%m-%dT%H:%M:%SZ)  Commit: $(git rev-parse HEAD)  Tag(s): $(git tag --points-at HEAD | tr '\n' ' ')"
test -z "$(git status --porcelain -- . ':(exclude)evidence')" && echo "working tree clean outside evidence/ (the transcripts being written)" || { echo "WARNING: uncommitted changes outside evidence/:"; git status --porcelain -- . ':(exclude)evidence'; }

echo; echo "################ Go checks (CW2-RT0, AT1, AT2, AT4-AT7 package and node tests)"
cd source
step go version
go version
step "go env GOVERSION GOTOOLCHAIN"
go env GOVERSION GOTOOLCHAIN | tr '\n' ' '; echo
grep -E '^(go|toolchain) ' go.mod
step "go env GOOS GOARCH CGO_ENABLED CC"
go env GOOS GOARCH CGO_ENABLED CC | tr '\n' ' '; echo
step "go mod verify"
go mod verify
step "go build ./..."
go build ./...
echo ok
step "go test ./... -count=1 -timeout 60s"
go test ./... -count=1 -timeout 60s
step "go test -tags acceptance ./... -count=1 -timeout 60s"
go test -tags acceptance ./... -count=1 -timeout 60s
step "go test -race -tags acceptance ./... -count=1 -timeout 120s -v"
if go test -race -tags acceptance ./... -count=1 -timeout 120s -v > "$TMPV" 2>&1; then
  grep -E '^(ok|FAIL|panic|WARNING: DATA RACE)' "$TMPV" || true
  printf 'tests and subtests: %s passed, %s failed, %s skipped\n' \
    "$(awk '/--- PASS/ {n++} END {print n+0}' "$TMPV")" \
    "$(awk '/--- FAIL/ {n++} END {print n+0}' "$TMPV")" \
    "$(awk '/--- SKIP/ {n++} END {print n+0}' "$TMPV")"
else
  cat "$TMPV"
  exit 1
fi
step "go test -race ./internal/app -run 'Week0[6-9]|Week10' -count=1 -v"
go test -race ./internal/app -run 'Week0[6-9]|Week10' -count=1 -v
step "go test -race ./... -count=1 -timeout 120s"
go test -race ./... -count=1 -timeout 120s
step "go test -race -tags acceptance ./internal/events ./internal/storage -count=1 -v   # Week 6 bus, Week 7 store"
go test -race -tags acceptance ./internal/events ./internal/storage -count=1 -v
step "go test -race -tags acceptance ./internal/events -run 'TestTwoSubscribersAndTopics|TestSlowSubscriberDropsNewest|TestForwardDeliversThenCancels' -count=1 -v   # Week 6 event-bus behaviour"
go test -race -tags acceptance ./internal/events -run 'TestTwoSubscribersAndTopics|TestSlowSubscriberDropsNewest|TestForwardDeliversThenCancels' -count=1 -v
step "go vet ./...   # static analysis (staticcheck could not be installed here: the Go module proxy is blocked)"
go vet ./...
echo "(no findings)"
step "gofmt check for changed and new Go files"
unformatted=$(
  {
    git -C .. diff --name-only -- '*.go'
    git -C .. ls-files --others --exclude-standard -- '*.go'
  } | sort -u | while IFS= read -r file; do
    [ -f "../$file" ] && gofmt -l "../$file"
  done
)
if [ -n "$unformatted" ]; then
  printf '%s\n' "$unformatted"
  echo "FAILED: changed Go files need formatting"
  exit 1
fi
echo "(all changed and new Go files are formatted)"
step "sh scripts/check-cw2.sh race"
sh scripts/check-cw2.sh race
cd ..

echo; echo "################ CW2-AT3: Compose configurations"
step docker compose version; docker compose version
RUNTIME_IMAGE=$(grep -E '^RUNTIME_IMAGE=' .env 2>/dev/null | cut -d= -f2 || true)
GI=$(grep -E '^GO_IMAGE=' .env 2>/dev/null | cut -d= -f2 || true)
GI=${GI:-golang:1.27.3-bookworm}
RUNTIME_IMAGE=${RUNTIME_IMAGE:-debian:bookworm-slim}

for i in "$GI" "$RUNTIME_IMAGE"; do
  echo "base image $i $(docker image inspect --format '{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}} (local){{end}}' "$i" 2>/dev/null || true)"
done
docker run --rm "$GI" go env GOVERSION | sed 's/^/Go in the build image: /'

step "docker compose config --quiet   # cleartext lab profile"
docker compose config --quiet
echo valid
step "dc config --quiet   # secure three-node profile on isolated host ports"
dc config --quiet
echo valid

step "Check existing secrets-renewed credentials without regenerating them"
required_secrets=(
  secrets-renewed/ca.crt
  secrets-renewed/jwt.key
  secrets-renewed/node-a/server.crt
  secrets-renewed/node-a/server.key
  secrets-renewed/node-b/server.crt
  secrets-renewed/node-b/server.key
  secrets-renewed/node-c/server.crt
  secrets-renewed/node-c/server.key
)
test -d secrets-renewed
for f in "${required_secrets[@]}"; do
  test -s "$f" || { echo "FAILED: missing or empty credential file: $f"; exit 1; }
done
test "$(stat -f '%Lp' secrets-renewed)" = 700
echo "ok: all required credential files exist; private parent directory is mode 700"
echo "Existing credentials will be reused; no keys or certificates will be regenerated."

umask 077
tmp=$(mktemp -d)
for r in reader writer; do
  subject=student
  if [ "$r" = reader ]; then subject=node-a; fi
  (cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key -role "$r" -sub "$subject" -ttl 15m) > "$tmp/$r"
  printf 'Authorization: Bearer %s\n' "$(cat "$tmp/$r")" > "$tmp/h$r"
done
echo "(reader and writer tokens issued into a private temporary folder; not printed)"

healthy() {
  local count
  count=$(dc ps --format '{{.Health}}' | awk '$0 == "healthy" {n++} END {print n+0}')
  [ "$count" -eq "$1" ]
}
wait_healthy() {
  for _ in $(seq 1 60); do
    if healthy "$1"; then
      echo "ok: $1 containers healthy"
      return 0
    fi
    sleep 2
  done
  echo "FAILED: expected $1 healthy containers"
  dc ps
  return 1
}

step "Check or start the isolated ${project} deployment"
existing_containers=$(docker ps -aq --filter label=com.docker.compose.project=${project})
running_containers=$(docker ps -q --filter label=com.docker.compose.project=${project})
existing_volumes=$(docker volume ls -q --filter label=com.docker.compose.project=${project})
existing_networks=$(docker network ls -q --filter label=com.docker.compose.project=${project})
container_count=$(printf '%s\n' "$existing_containers" | sed '/^$/d' | wc -l | tr -d ' ')
running_count=$(printf '%s\n' "$running_containers" | sed '/^$/d' | wc -l | tr -d ' ')
volume_count=$(printf '%s\n' "$existing_volumes" | sed '/^$/d' | wc -l | tr -d ' ')
network_count=$(printf '%s\n' "$existing_networks" | sed '/^$/d' | wc -l | tr -d ' ')

expected_volumes=$(printf '%s_data-a\n%s_data-b\n%s_data-c' "$project" "$project" "$project")
actual_volumes=$(printf '%s\n' "$existing_volumes" | sort)

if [ "$container_count" -eq 0 ] && [ "$running_count" -eq 0 ] &&
   [ "$volume_count" -eq 3 ] && [ "$network_count" -eq 0 ] &&
   [ "$actual_volumes" = "$expected_volumes" ]; then
  echo "ok: reusing the three retained data volumes; creating containers and network"
  step "dc up --build -d"
  dc up --build -d
  wait_healthy 3
elif [ "$container_count" -eq 0 ] && [ "$volume_count" -eq 0 ] && [ "$network_count" -eq 0 ]; then
  echo "ok: no existing resources; creating the isolated deployment"
  step "dc up --build -d"
  dc up --build -d
  wait_healthy 3
elif [ "$container_count" -eq 3 ] && [ "$running_count" -eq 3 ] && [ "$volume_count" -eq 3 ] && [ "$network_count" -eq 1 ]; then
  services=$(dc ps --format '{{.Service}}' | sort)
  expected_services=$(printf 'node-a\nnode-b\nnode-c')
  ports=$(dc ps --format '{{.Ports}}')
  if [ "$services" != "$expected_services" ] ||
     ! printf '%s\n' "$ports" | grep -Fq '127.0.0.1:18451->8443/tcp' ||
     ! printf '%s\n' "$ports" | grep -Fq '127.0.0.1:18452->8443/tcp' ||
     ! printf '%s\n' "$ports" | grep -Fq '127.0.0.1:18453->8443/tcp'; then
    echo "FAILED: existing ${project} deployment does not match expected services or ports. Nothing changed."
    dc ps
    exit 1
  fi
  wait_healthy 3
  echo "ok: reusing the three healthy nodes and preserving all existing data volumes"
else
  echo "FAILED: ${project} resources are partial or unexpected. Nothing changed."
  docker ps -a --filter label=com.docker.compose.project=${project}
  docker volume ls --filter label=com.docker.compose.project=${project}
  docker network ls --filter label=com.docker.compose.project=${project}
  exit 1
fi

step "dc ps"
dc ps --format 'table {{.Service}}\t{{.State}}\t{{.Health}}\t{{.Ports}}'

CA=(--cacert secrets-renewed/ca.crt)
R=(-H "@$tmp/hreader")
W=(-H "@$tmp/hwriter")
port() {
  case "$1" in
    a) echo 18451 ;;
    b) echo 18452 ;;
    c) echo 18453 ;;
    *) echo "unknown node: $1" >&2; return 2 ;;
  esac
}
url() { printf 'https://localhost:%s' "$(port "$1")"; }
file_hash() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}
put() {
  local node="$1" name="$2" file="$3" hash size code
  hash=$(file_hash "$file")
  size=$(wc -c < "$file" | tr -d ' ')
  code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' \
    "${CA[@]}" "${W[@]}" -X POST \
    -H "X-File-Size: $size" -H "X-File-SHA256: $hash" \
    --data-binary "@$file" "$(url "$node")/v1/files/$name")
  printf 'POST %s on node-%s -> %s\n' "$name" "$node" "$code"
  [ "$code" = 201 ] || { echo "FAILED: expected HTTP 201, got $code"; return 1; }
}
sum() {
  curl --fail --silent --show-error "${CA[@]}" "${R[@]}" \
    "$(url "$1")/v1/files/$2" | shasum -a 256 | awk '{print $1}'
}

echo; echo "################ CW2-AT4: HTTPS and JWT security"

step "Plain HTTP must be rejected by the HTTPS listener"
plain_response=$(curl --silent --show-error --max-time 3 -i \
  http://127.0.0.1:18451/healthz 2>&1 || true)
if printf '%s' "$plain_response" | grep -q "400 Bad Request" &&
   printf '%s' "$plain_response" | grep -q "Client sent an HTTP request to an HTTPS server"; then
  echo "ok: HTTPS listener rejected plaintext HTTP with 400"
else
  printf '%s\n' "$plain_response"
  echo "FAILED: unexpected plaintext HTTP response"
  exit 1
fi

step "GET /v1/files without a token must return 401"
code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' \
  "${CA[@]}" "$(url a)/v1/files")
echo "HTTP $code"
test "$code" = 401

printf 'final acceptance file\n' > "$tmp/f1"
f1_hash=$(file_hash "$tmp/f1")
f1_size=$(wc -c < "$tmp/f1" | tr -d ' ')

step "Reader token attempting POST /v1/files/f1.txt must return 403"
code=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' \
  "${CA[@]}" "${R[@]}" -X POST \
  -H "X-File-Size: $f1_size" -H "X-File-SHA256: $f1_hash" \
  --data-binary "@$tmp/f1" "$(url a)/v1/files/f1.txt")
echo "HTTP $code"
test "$code" = 403

step "Writer token uploads f1.txt to node-a"
put a f1.txt "$tmp/f1"

echo; echo "################ CW2-AT5: authenticated membership"

peer_status() {
  local observer="$1" peer="$2" expected="$3"
  local response="$tmp/peers-$observer.json"
  curl --fail --silent --show-error "${CA[@]}" "${R[@]}" \
    "$(url "$observer")/v1/peers" -o "$response"
  python3 - "$response" "$peer" "$expected" <<'PYJSON'
import json, sys
from pathlib import Path
peers = json.loads(Path(sys.argv[1]).read_text())
matches = [p for p in peers if p.get("id") == sys.argv[2]]
assert len(matches) == 1, f"expected exactly one {sys.argv[2]} entry; got {matches}"
actual = matches[0].get("status")
assert actual == sys.argv[3], f"{sys.argv[2]} status was {actual!r}, expected {sys.argv[3]!r}"
print(f"ok: {sys.argv[2]} is {actual}")
PYJSON
}

step "Wait for authenticated mTLS membership announcements"
sleep 6
peer_status a node-b online
peer_status a node-c online
peer_status b node-a online
peer_status b node-c online
peer_status c node-a online
peer_status c node-b online

echo; echo "################ CW2-AT6: transfer integrity and remote metadata"

download_check() {
  local node="$1" name="$2" expected_hash="$3" expected_size="$4"
  local output="$tmp/download-$node-$name"
  local code actual_hash actual_size
  code=$(curl --silent --show-error --output "$output" --write-out '%{http_code}' \
    "${CA[@]}" "${R[@]}" "$(url "$node")/v1/files/$name")
  test "$code" = 200 || {
    echo "FAILED: node-$node download of $name returned HTTP $code"
    return 1
  }
  actual_hash=$(file_hash "$output")
  actual_size=$(wc -c < "$output" | tr -d ' ')
  test "$actual_hash" = "$expected_hash" || {
    echo "FAILED: node-$node hash mismatch for $name"
    return 1
  }
  test "$actual_size" = "$expected_size" || {
    echo "FAILED: node-$node size mismatch for $name"
    return 1
  }
  echo "ok: node-$node $name size=$actual_size sha256=$actual_hash"
}

step "Verify f1.txt replicated to all three nodes"
sleep 8
for x in a b c; do
  download_check "$x" f1.txt "$f1_hash" "$f1_size"
done

step "Verify local catalogue metadata on node-a"
curl --fail --silent --show-error "${CA[@]}" "${R[@]}" \
  "$(url a)/v1/files" -o "$tmp/catalog-a.json"
python3 - "$tmp/catalog-a.json" "$f1_hash" "$f1_size" <<'PYJSON'
import json, sys
from pathlib import Path
files = json.loads(Path(sys.argv[1]).read_text())
matches = [f for f in files if f.get("name") == "f1.txt"]
assert len(matches) == 1, f"expected one f1.txt catalogue entry; got {matches}"
f = matches[0]
assert f.get("sha256") == sys.argv[2], f"catalogue SHA-256 mismatch: {f}"
assert str(f.get("size")) == sys.argv[3], f"catalogue size mismatch: {f}"
assert f.get("version", 0) > 0, f"missing version metadata: {f}"
assert f.get("writer_id") == "node-a", f"unexpected writer metadata: {f}"
print("ok: catalogue name, size, SHA-256, version and writer ID")
PYJSON

step "Verify remote metadata from node-a for node-b"
curl --fail --silent --show-error "${CA[@]}" "${R[@]}" \
  "$(url a)/v1/remote-files?peer_id=node-b" -o "$tmp/remote-b.json"
python3 - "$tmp/remote-b.json" "$f1_hash" "$f1_size" <<'PYJSON'
import json, sys
from pathlib import Path
data = json.loads(Path(sys.argv[1]).read_text())
assert data.get("node_id") == "node-b", f"unexpected remote node: {data}"
matches = [f for f in data.get("files", []) if f.get("name") == "f1.txt"]
assert len(matches) == 1, f"remote f1.txt missing or duplicated: {matches}"
f = matches[0]
assert f.get("sha256") == sys.argv[2], f"remote hash mismatch: {f}"
assert str(f.get("size")) == sys.argv[3], f"remote size mismatch: {f}"
print("ok: node-a retrieved node-b's matching file metadata over gRPC")
PYJSON

step "Upload 1 MiB of random data to node-a"
head -c 1048576 /dev/urandom > "$tmp/big"
big_hash=$(file_hash "$tmp/big")
big_size=$(wc -c < "$tmp/big" | tr -d ' ')
test "$big_size" = 1048576
put a big.bin "$tmp/big"
sleep 10

step "Verify exact 1 MiB contents through all three HTTPS APIs"
for x in a b c; do
  download_check "$x" big.bin "$big_hash" "$big_size"
done

step "Verify exact 1 MiB contents in all three persistent Docker volumes"
for v in a b c; do
  volume="${project}_data-$v"
  result=$(docker run --rm -v "$volume:/d:ro" "$GI" sh -c \
    'test -f /d/files/big.bin && wc -c < /d/files/big.bin | tr -d " " && sha256sum /d/files/big.bin | cut -d " " -f1')
  actual_size=$(printf '%s\n' "$result" | sed -n '1p')
  actual_hash=$(printf '%s\n' "$result" | sed -n '2p')
  test "$actual_size" = "$big_size" || {
    echo "FAILED: $volume size $actual_size, expected $big_size"
    exit 1
  }
  test "$actual_hash" = "$big_hash" || {
    echo "FAILED: $volume hash mismatch"
    exit 1
  }
  echo "ok: $volume size=$actual_size sha256=$actual_hash"
done

step "Concurrent same-name writes on node-b and node-c"
printf 'copy from node-b\n' > "$tmp/cb"
printf 'copy from node-c\n' > "$tmp/cc"
cb_hash=$(file_hash "$tmp/cb")
cc_hash=$(file_hash "$tmp/cc")
cb_size=$(wc -c < "$tmp/cb" | tr -d ' ')
cc_size=$(wc -c < "$tmp/cc" | tr -d ' ')
put b same.txt "$tmp/cb" &
pb=$!
put c same.txt "$tmp/cc" &
pc=$!
wait "$pb"
wait "$pc"

step "Wait for same.txt to converge to one valid winning version"
converged=0
for attempt in $(seq 1 30); do
  hashes=()
  valid=1
  for x in a b c; do
    output="$tmp/same-$x"
    code=$(curl --silent --show-error --output "$output" --write-out '%{http_code}' \
      "${CA[@]}" "${R[@]}" "$(url "$x")/v1/files/same.txt") || valid=0
    if [ "$code" != 200 ]; then valid=0; break; fi
    hashes+=("$(file_hash "$output")")
  done
  if [ "$valid" -eq 1 ] &&
     [ "${hashes[0]}" = "${hashes[1]}" ] &&
     [ "${hashes[1]}" = "${hashes[2]}" ] &&
     { [ "${hashes[0]}" = "$cb_hash" ] || [ "${hashes[0]}" = "$cc_hash" ]; }; then
    converged=1
    echo "ok: all nodes converged to ${hashes[0]}"
    break
  fi
  sleep 2
done
test "$converged" -eq 1 || {
  echo "FAILED: same.txt did not converge to one of the submitted contents"
  exit 1
}

step "Check live diagnostics on all three nodes (at least three files, two active peers, zero failed transfers)"
for x in a b c; do
  response="$tmp/diagnostics-$x.json"
  code=$(curl --silent --show-error --output "$response" --write-out '%{http_code}' \
    "${CA[@]}" "${R[@]}" "$(url "$x")/v1/diagnostics")
  test "$code" = 200 || {
    echo "FAILED: node-$x diagnostics returned HTTP $code"
    cat "$response"
    exit 1
  }
  python3 - "$response" "node-$x" <<'PYJSON'
import json, sys
from pathlib import Path

data = json.loads(Path(sys.argv[1]).read_text())
assert data.get("node_id") == sys.argv[2], f"wrong node: {data}"
assert data.get("peers", {}).get("known") == 2, f"wrong known peer count: {data}"
assert data.get("peers", {}).get("active") == 2, f"wrong active peer count: {data}"
file_count = data.get("files", {}).get("count", 0)
assert file_count >= 3, f"expected at least three files: {data}"
assert data.get("transfers", {}).get("failed") == 0, f"failed transfers reported: {data}"
print(
    f"ok: {sys.argv[2]} peers=2/2 files={file_count} "
    f"transfers_failed=0; full snapshot: {json.dumps(data, sort_keys=True)}"
)
PYJSON
done

echo; echo "################ CW2-AT5/AT7: peer outage and recovery"

step "Stop node-a and wait for its membership lease to expire"
dc stop node-a
sleep 7
peer_status b node-a offline
peer_status c node-a offline

step "Upload a new file to node-b while node-a is stopped"
printf 'written while node-a is stopped\n' > "$tmp/f2"
f2_hash=$(file_hash "$tmp/f2")
f2_size=$(wc -c < "$tmp/f2" | tr -d ' ')
put b f2.txt "$tmp/f2"
sleep 8
download_check c f2.txt "$f2_hash" "$f2_size"

step "Restart node-a and wait for health and membership recovery"
dc start node-a
wait_healthy 3
for attempt in $(seq 1 30); do
  if peer_status b node-a online >/dev/null 2>&1 &&
     peer_status c node-a online >/dev/null 2>&1; then
    echo "ok: node-a membership recovered"
    break
  fi
  sleep 2
done
peer_status b node-a online
peer_status c node-a online
download_check a f2.txt "$f2_hash" "$f2_size"

step "Restart node-b and verify persistent data and membership"
dc restart node-b
wait_healthy 3
for attempt in $(seq 1 30); do
  if peer_status a node-b online >/dev/null 2>&1; then
    break
  fi
  sleep 2
done
peer_status a node-b online
download_check b f1.txt "$f1_hash" "$f1_size"
download_check b f2.txt "$f2_hash" "$f2_size"

echo; echo "################ CW2-AT7: logs, partial files and clean shutdown"

step "Check container logs for likely credential material"
logs=$(dc logs --no-color)
if printf '%s\n' "$logs" | grep -q -E 'eyJ[A-Za-z0-9_-]{10,}|Bearer[[:space:]]|PRIVATE KEY'; then
  echo "FAILED: possible credential material found in container logs"
  exit 1
else
  echo "ok: no likely token or private-key strings found in container logs"
fi

step "Stop all three containers cleanly"
dc stop
for n in node-a node-b node-c; do
  container_id=$(dc ps -a -q "$n")
  test -n "$container_id" || {
    echo "FAILED: Compose could not find container for $n"
    exit 1
  }
  state=$(docker inspect --format '{{.State.Status}}' "$container_id")
  exit_code=$(docker inspect --format '{{.State.ExitCode}}' "$container_id")
  oom_killed=$(docker inspect --format '{{.State.OOMKilled}}' "$container_id")
  echo "$n state=$state exit_code=$exit_code oom_killed=$oom_killed"
  test "$state" = exited
  test "$exit_code" = 0
  test "$oom_killed" = false
done

step "Check persistent volumes for leftover temporary files"
for v in data-a data-b data-c; do
  volume="${project}_$v"
  leftovers=$(docker run --rm -v "$volume:/d:ro" "$GI" \
    sh -c 'find /d -name ".tmp-*" -print')
  test -z "$leftovers" || {
    echo "FAILED: temporary files remain in $volume:"
    printf '%s\n' "$leftovers"
    exit 1
  }
  echo "ok: no .tmp-* files in $volume"
done

step "Remove final-test containers and network; retain named volumes"
dc down
remaining_volumes=$(docker volume ls -q --filter label=com.docker.compose.project=${project})
for v in data-a data-b data-c; do
  printf '%s\n' "$remaining_volumes" | grep -qx "${project}_$v" || {
    echo "FAILED: expected persistent volume ${project}_$v to remain"
    exit 1
  }
done
echo "ok: all three ${project} data volumes remain; no volume deletion requested"

echo; echo "################ CW2-AT6: conflict policy at version 5 in both arrival orders"
step "Run the separate Week 10 conflict-policy acceptance test with isolated ports and a new transcript"
CW2_CONFLICT_TRANSCRIPT="${CW2_FINAL_CONFLICT_TRANSCRIPT:-evidence/week10/conflict-run-final-acceptance-complete-20261211.txt}" CW2_TEST_BASE_PORT=18641 bash scripts/week10-conflict-check.sh
echo "Keep secrets-renewed/ private; never commit or include it in the submission archive."
