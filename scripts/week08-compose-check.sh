#!/usr/bin/env bash
# Week 8 deployment check (CW2-AT3). Run from the submission root (the folder
# that contains compose.yaml and source/) with Docker running. Writes
# evidence/week08/compose-run.txt. Synthetic data only; no secrets involved.
set -uo pipefail
cd "$(dirname "$0")/.."

# Use a fresh project name for isolated reruns. Never reuse existing data volumes.
project=${CW2_COMPOSE_PROJECT:-cw2-lab}
dc() { docker compose -p "$project" "$@"; }

# Keep the original successful transcript. Reruns use a separate file by default.
out=${CW2_WEEK08_TRANSCRIPT:-evidence/week08/compose-run-rerun.txt}
if [ -e "$out" ]; then
  echo "Refusing to overwrite existing evidence: $out" >&2
  exit 1
fi
mkdir -p "$(dirname "$out")"
exec > >(tee "$out") 2>&1

step() { printf '\n$ %s\n' "$*"; }
healthy() { [ "$(dc ps --format '{{.Health}}' | grep -c '^healthy$')" -eq "$1" ]; }
wait_healthy() { for _ in $(seq 1 60); do healthy "$1" && { echo "ok: $1 healthy"; return 0; }; sleep 2; done; echo "FAILED: not healthy"; dc ps; return 1; }

echo "Date: $(date -u +%Y-%m-%dT%H:%M:%SZ)  Commit: $(git rev-parse HEAD)"
step docker version; docker version --format 'client {{.Client.Version}} server {{.Server.Version}} {{.Server.Os}}/{{.Server.Arch}}' || exit 1
step dc version; dc version || exit 1

step "refuse to reuse existing containers, networks or named volumes"
existing_containers=$(docker ps -aq --filter "label=com.docker.compose.project=$project") || exit 1
existing_networks=$(docker network ls -q --filter "label=com.docker.compose.project=$project") || exit 1
existing_volumes=$(docker volume ls -q --filter "label=com.docker.compose.project=$project") || exit 1

if [ -n "$existing_containers" ]; then
  echo "FAIL: containers already exist for project $project; inspect them before running this script."
  dc ps -a
  exit 1
fi
if [ -n "$existing_networks" ]; then
  echo "FAIL: networks already exist for project $project; inspect them before running this script."
  exit 1
fi
if [ -n "$existing_volumes" ]; then
  echo "FAIL: named volumes already exist for project $project; refusing to reuse potentially populated data."
  printf '%s\n' "$existing_volumes"
  exit 1
fi
echo "ok: project $project has no existing containers, networks or volumes"

GO_IMAGE=$(grep -E '^GO_IMAGE=' .env 2>/dev/null | cut -d= -f2); GO_IMAGE=${GO_IMAGE:-golang:1.27.3-bookworm}
RUNTIME_IMAGE=$(grep -E '^RUNTIME_IMAGE=' .env 2>/dev/null | cut -d= -f2); RUNTIME_IMAGE=${RUNTIME_IMAGE:-debian:bookworm-slim}
docker pull -q "$GO_IMAGE" >/dev/null 2>&1 || exit 1
docker pull -q "$RUNTIME_IMAGE" >/dev/null 2>&1 || exit 1
step "build images (digest if pulled from a registry, otherwise the local image ID)"
for i in "$GO_IMAGE" "$RUNTIME_IMAGE"; do echo "$i $(docker image inspect --format '{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}} (local){{end}}' "$i")"; done
docker run --rm "$GO_IMAGE" go env GOVERSION || exit 1

step "1. plumbing check with the supplied probe (APP_PACKAGE=./cmd/deploycheck) - setup evidence only"
APP_PACKAGE=./cmd/deploycheck dc up --build -d >/dev/null 2>&1 || exit 1
wait_healthy 3 || exit 1
curl -fsS http://127.0.0.1:8081/healthz || exit 1
APP_PACKAGE=./cmd/deploycheck dc down >/dev/null 2>&1 || exit 1

step "2. ordinary tests in the image (race detector, cgo build stage)"
docker build --target test -q --build-arg GO_IMAGE="$GO_IMAGE" . && echo "test target passed (go test -race ./... inside $GO_IMAGE)" || exit 1

step "3. real node: APP_PACKAGE=./cmd/node"
export APP_PACKAGE=./cmd/node
step dc config --quiet; dc config --quiet || exit 1
echo "compose file valid"
dc config | grep -E 'APP_PACKAGE|NODE_ID|PEER_SEEDS|127.0.0.1:808' || exit 1
step "dc down"; dc down >/dev/null 2>&1 || exit 1
step dc up --build -d; dc up --build -d || exit 1
wait_healthy 3 || exit 1
step dc ps; dc ps --format 'table {{.Service}}\t{{.State}}\t{{.Health}}\t{{.Ports}}' || exit 1
for p in 8081 8082 8083; do step "curl -s http://127.0.0.1:$p/healthz"; curl -fsS http://127.0.0.1:$p/healthz || exit 1; echo; done
sleep 3
step "curl -s http://127.0.0.1:8081/v1/peers   # registered from PEER_SEEDS (node-b:9090)"; curl -fsS http://127.0.0.1:8081/v1/peers || exit 1; echo
step "curl -s 'http://127.0.0.1:8081/v1/remote-files?peer_id=node-b'   # node-a -> node-b over gRPC by service name"
curl -fsS 'http://127.0.0.1:8081/v1/remote-files?peer_id=node-b' || exit 1; echo

printf 'synthetic week 8 file\n' > /tmp/w8.txt
H=$( (sha256sum /tmp/w8.txt 2>/dev/null || shasum -a 256 /tmp/w8.txt) | cut -c1-64)
step "upload to node-a (sha256 $H)"
SIZE=$(wc -c < /tmp/w8.txt | tr -d '[:space:]') || exit 1
curl -fsS -X POST \
  -H "X-File-Size: $SIZE" \
  -H "X-File-SHA256: $H" \
  --data-binary @/tmp/w8.txt \
  http://127.0.0.1:8081/v1/files/w8.txt || exit 1
echo
step "node-b file list: separate volume, no sync yet"
node_b_code=$(curl -sS -o /tmp/w8-node-b-files.json -w '%{http_code}' http://127.0.0.1:8082/v1/files) || exit 1
echo "node-b file list -> HTTP $node_b_code (expected 200)"
cat /tmp/w8-node-b-files.json
echo
[ "$node_b_code" = "200" ] || { echo "FAIL: node-b file-list request failed"; exit 1; }
node_b_compact=$(tr -d '[:space:]' < /tmp/w8-node-b-files.json) || exit 1
[ "$node_b_compact" = "[]" ] || { echo "FAIL: node-b should have no files before synchronisation"; exit 1; }
echo "node-b file list is empty before synchronisation"
step "docker volume ls"; docker volume ls --format '{{.Name}}' | grep -F "${project}_" || exit 1
step "one container per node: network alias (service name) and its own volume"
for n in node-a node-b node-c; do
  cid=$(dc ps -q "$n") || exit 1
  [ -n "$cid" ] || { echo "FAIL: container missing for $n"; exit 1; }
  docker inspect "$cid" --format '{{.Name}} aliases={{range .NetworkSettings.Networks}}{{.Aliases}}{{end}} mounts={{range .Mounts}}{{.Name}}->{{.Destination}} {{end}}' || exit 1
done

step "4. stop node-b; node-a stays healthy and the remote call fails within the timeout"
dc stop node-b || exit 1
health_code=$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:8081/healthz) || exit 1
echo "node-a /healthz -> HTTP $health_code (expected 200)"
[ "$health_code" = "200" ] || { echo "FAIL: node-a health check failed while node-b was stopped"; exit 1; }
down_code=$(curl -sS -o /tmp/w8-remote-down.json -w '%{http_code}' 'http://127.0.0.1:8081/v1/remote-files?peer_id=node-b') || exit 1
echo "stopped node-b remote request -> HTTP $down_code (expected 503)"
cat /tmp/w8-remote-down.json
echo
[ "$down_code" = "503" ] || { echo "FAIL: expected HTTP 503 when node-b is stopped"; exit 1; }
grep -q 'peer_unavailable' /tmp/w8-remote-down.json || { echo "FAIL: expected peer_unavailable response"; exit 1; }
step "restart node-b and wait for all three nodes to become healthy"
dc start node-b || exit 1; wait_healthy 3 || exit 1
curl -fsS 'http://127.0.0.1:8081/v1/remote-files?peer_id=node-b' || exit 1; echo

step "5. stop and start every container: the file and its SHA-256 survive on node-a's volume"
dc stop || exit 1; dc ps -a --format 'table {{.Service}}\t{{.State}}'
dc start || exit 1; wait_healthy 3 || exit 1
files_code=$(curl -sS -o /tmp/w8-files.json -w '%{http_code}' http://127.0.0.1:8081/v1/files) || exit 1
echo "node-a file list -> HTTP $files_code (expected 200)"
cat /tmp/w8-files.json
echo
[ "$files_code" = "200" ] || { echo "FAIL: node-a file-list request failed"; exit 1; }
actual_hash=$(curl -fsS http://127.0.0.1:8081/v1/files/w8.txt | (sha256sum 2>/dev/null || shasum -a 256) | cut -c1-64) || exit 1
echo "w8.txt from node-a after restart: $actual_hash (uploaded $H)"
[ "$actual_hash" = "$H" ] || { echo "FAIL: SHA-256 mismatch after restart"; exit 1; }
step "restart node-a alone"; dc restart node-a || exit 1; wait_healthy 3 || exit 1
files_code=$(curl -sS -o /tmp/w8-files.json -w '%{http_code}' http://127.0.0.1:8081/v1/files) || exit 1
echo "node-a file list -> HTTP $files_code (expected 200)"
cat /tmp/w8-files.json
echo
[ "$files_code" = "200" ] || { echo "FAIL: node-a file-list request failed"; exit 1; }
step "dc logs --no-color"
dc logs --no-color | tail -20 || exit 1
step dc down; dc down || exit 1
step "dc up -d; data still there after down"; dc up -d >/dev/null 2>&1 || exit 1; wait_healthy 3 || exit 1
files_code=$(curl -sS -o /tmp/w8-files.json -w '%{http_code}' http://127.0.0.1:8081/v1/files) || exit 1
echo "node-a file list -> HTTP $files_code (expected 200)"
cat /tmp/w8-files.json
echo
[ "$files_code" = "200" ] || { echo "FAIL: node-a file-list request failed"; exit 1; }
final_hash=$(curl -fsS http://127.0.0.1:8081/v1/files/w8.txt | (sha256sum 2>/dev/null || shasum -a 256) | cut -c1-64) || exit 1
echo "w8.txt after down/up: $final_hash (uploaded $H)"
[ "$final_hash" = "$H" ] || { echo "FAIL: SHA-256 mismatch after down/up"; exit 1; }
dc down || exit 1
echo "(down -v would delete the volumes; it is not part of the normal workflow)"
rm -f /tmp/w8.txt /tmp/w8-remote-down.json /tmp/w8-node-b-files.json /tmp/w8-files.json
echo done
