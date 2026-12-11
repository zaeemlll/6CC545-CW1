#!/usr/bin/env bash
# CW2-AT6: deterministic version conflict and equivocation checks.
# Uses a separate Compose project and its own volumes.
set -Eeuo pipefail

trap 'rc=$?; printf "\nFAILED (exit %s): %s\n" "$rc" "$BASH_COMMAND" >&2' ERR

cd "$(dirname "$0")/.."

CW2_TEST_BASE_PORT=${CW2_TEST_BASE_PORT:-18441}
case "$CW2_TEST_BASE_PORT" in
  ""|*[!0-9]*) echo "Invalid CW2_TEST_BASE_PORT: expected a numeric port" >&2; exit 1 ;;
esac
if [ "$CW2_TEST_BASE_PORT" -lt 1024 ] || [ "$CW2_TEST_BASE_PORT" -gt 65533 ]; then
  echo "Invalid CW2_TEST_BASE_PORT: choose a value from 1024 to 65533" >&2
  exit 1
fi
export CW2_NODE_A_HOST_PORT=$CW2_TEST_BASE_PORT
export CW2_NODE_B_HOST_PORT=$((CW2_TEST_BASE_PORT + 1))
export CW2_NODE_C_HOST_PORT=$((CW2_TEST_BASE_PORT + 2))

out=${CW2_CONFLICT_TRANSCRIPT:-evidence/week10/conflict-run-rerun.txt}
project_a=${CW2_CONFLICT_PROJECT_A:-cw2-conflict-final-acceptance-20261211-a}
project_b=${CW2_CONFLICT_PROJECT_B:-cw2-conflict-final-acceptance-20261211-b}
mkdir -p evidence/week10
if [ -e "$out" ]; then
  echo "FAILED: refusing to overwrite $out" >&2
  exit 1
fi
exec > >(tee "$out") 2>&1

step() { printf '\n$ %s\n' "$*"; }

echo "Date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "Commit: $(git rev-parse HEAD)"

test -z "$(git status --porcelain -- . ':(exclude)evidence')" \
  && echo "working tree clean outside evidence/" \
  || { echo "WARNING: uncommitted changes outside evidence:"; git status --short; }

for project in "$project_a" "$project_b"; do
  step "Check isolated $project project before using it"

  existing_containers=$(docker ps -aq --filter "label=com.docker.compose.project=$project")
  existing_volumes=$(docker volume ls -q --filter "label=com.docker.compose.project=$project")
  existing_networks=$(docker network ls -q --filter "label=com.docker.compose.project=$project")

  if [ -n "$existing_containers$existing_volumes$existing_networks" ]; then
    echo "FAILED: $project resources already exist."
    echo "Nothing has been deleted. Inspect these resources before continuing:"
    docker ps -a --filter "label=com.docker.compose.project=$project"
    docker volume ls --filter "label=com.docker.compose.project=$project"
    docker network ls --filter "label=com.docker.compose.project=$project"
    exit 1
  fi

  echo "ok: no existing containers, volumes or networks for $project"
done

step "go env GOVERSION"
(cd source && go env GOVERSION)

step "docker compose version"
docker compose version

if [ ! -d secrets-renewed ]; then
  step "Generate private test certificates"
  (cd source && go run ./cmd/devcert -out ../secrets-renewed)
  chmod 700 secrets-renewed
fi

for f in ca.crt jwt.key node-a/server.crt node-b/server.crt node-c/server.crt; do
  test -s "secrets-renewed/$f" || {
    echo "FAILED: missing secrets-renewed/$f"
    exit 1
  }
done

umask 077
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

for role in reader writer; do
  (cd source && go run ./cmd/devtoken \
    -key ../secrets-renewed/jwt.key \
    -role "$role" -sub student -ttl 15m) > "$tmp/$role"

  printf 'Authorization: Bearer %s\n' "$(cat "$tmp/$role")" > "$tmp/h$role"
done

echo "Reader and writer tokens issued privately; tokens are not printed."

CA=(--cacert secrets-renewed/ca.crt)
R=(-H "@$tmp/hreader")
W=(-H "@$tmp/hwriter")

port() {
  local base=${CW2_TEST_BASE_PORT:-18441}
  case "$1" in
    a) echo "$base" ;;
    b) echo "$((base + 1))" ;;
    c) echo "$((base + 2))" ;;
    *) echo "invalid node: $1" >&2; return 1 ;;
  esac
}

sha() {
  (sha256sum "$1" 2>/dev/null || shasum -a 256 "$1") | cut -c1-64
}

put() {
  local node=$1 name=$2 file=$3 size hash status

  size=$(wc -c < "$file" | tr -d ' ')
  hash=$(sha "$file")

  status=$(curl -sS -o "$tmp/upload-response" -w '%{http_code}' \
    "${CA[@]}" "${W[@]}" \
    -X POST \
    -H "X-File-Size: $size" \
    -H "X-File-SHA256: $hash" \
    --data-binary "@$file" \
    "https://localhost:$(port "$node")/v1/files/$name")

  printf 'POST %s on node-%s -> %s\n' "$name" "$node" "$status"

  if [ "$status" != 201 ]; then
    cat "$tmp/upload-response"
    echo "FAILED: upload did not return 201 Created"
    return 1
  fi
}

rec() {
  local node=$1

  curl -fsS "${CA[@]}" "${R[@]}" \
    "https://localhost:$(port "$node")/v1/files" |
    python3 -c '
import json,sys
files=json.load(sys.stdin)
matches=[f for f in files if f["name"]=="same.txt"]
if not matches:
    print("node-"+sys.argv[1], "same.txt absent")
else:
    f=matches[0]
    print("node-"+sys.argv[1], "same.txt",
          "version",f["version"],
          "writer",f["writer_id"],
          "sha256",f["sha256"])
' "$node"
}

body_hash() {
  curl -fsS "${CA[@]}" "${R[@]}" \
    "https://localhost:$(port "$1")/v1/files/same.txt" |
    (sha256sum 2>/dev/null || shasum -a 256) |
    cut -c1-64
}

body() {
  printf 'node-%s content: ' "$1"
  curl -fsS "${CA[@]}" "${R[@]}" \
    "https://localhost:$(port "$1")/v1/files/same.txt"
  echo
}

healthy_n() {
  "${C[@]}" ps --format '{{.Service}} {{.Health}}' |
    grep -c ' healthy$' || true
}

wait_healthy() {
  local expected=$1

  for _ in $(seq 1 60); do
    if [ "$(healthy_n)" -eq "$expected" ]; then
      echo "ok: $expected node(s) healthy"
      return 0
    fi
    sleep 2
  done

  echo "FAILED: expected $expected healthy node(s)"
  "${C[@]}" ps
  return 1
}

assert_copy() {
  local node=$1 expected_writer=$2 expected_sha=$3

  curl -fsS "${CA[@]}" "${R[@]}" \
    "https://localhost:$(port "$node")/v1/files" |
    python3 -c '
import json,sys
files=json.load(sys.stdin)
matches=[f for f in files if f["name"]=="same.txt"]
assert len(matches)==1, "same.txt missing or duplicated"
f=matches[0]
assert f["version"]==5, "wrong version: {}".format(f["version"])
assert f["writer_id"]==sys.argv[1], "wrong writer: {}".format(f["writer_id"])
assert f["sha256"]==sys.argv[2], "wrong SHA-256"
print("PASS: node-{} has version 5, writer {}, expected SHA-256".format(
    sys.argv[3], sys.argv[1]))
' "$expected_writer" "$expected_sha" "$node"
}

assert_winner() {
  assert_copy "$1" node-c "$SC"
}

wait_all_c() {
  for _ in $(seq 1 30); do
    local ok=0

    for node in a b c; do
      if [ "$(body_hash "$node")" = "$SC" ]; then
        ok=$((ok + 1))
      fi
    done

    if [ "$ok" -eq 3 ]; then
      for node in a b c; do
        assert_winner "$node"
      done
      echo "PASS: all three nodes contain node-c's version-5 copy"
      return 0
    fi

    sleep 2
  done

  echo "FAILED: nodes did not converge on node-c's copy"
  return 1
}

printf 'content written by node-b at version 5\n' > "$tmp/b5"
SB=$(sha "$tmp/b5")

printf 'content written by node-c at version 5\n' > "$tmp/c5"
SC=$(sha "$tmp/c5")

echo
echo "node-b version-5 SHA-256: $SB"
echo "node-c version-5 SHA-256: $SC"
echo "Expected winner: version 5, writer node-c"

isolated_writes() {
  local node=$1 final_file=$2

  step "Start node-$node alone"
  "${C[@]}" up -d "node-$node"
  wait_healthy 1

  for i in 1 2 3 4; do
    printf 'node-%s draft %d\n' "$node" "$i" > "$tmp/draft"
    put "$node" same.txt "$tmp/draft"
  done

  put "$node" same.txt "$final_file"

  step "Check isolated node-$node metadata"
  rec "$node"
  if [ "$node" = b ]; then
    assert_copy "$node" node-b "$SB"
  else
    assert_copy "$node" node-c "$SC"
  fi

  step "Stop isolated node-$node"
  "${C[@]}" stop "node-$node"
}

for run in "A b c $project_a" "B c b $project_b"; do
  read -r name first second project <<< "$run"
  C=(docker compose -p "$project" -f compose.secure.yaml)

  echo
  echo "################ Run $name: arrival order node-$first then node-$second"

  step "Validate Compose configuration for $project"
  "${C[@]}" config --quiet
  echo "valid"

  step "Build the three-node image for $project"
  "${C[@]}" build -q
  echo "built"

  isolated_writes b "$tmp/b5"
  isolated_writes c "$tmp/c5"

  step "Start empty node-a"
  "${C[@]}" up -d node-a
  wait_healthy 1
  rec a

  step "Start node-$first first"
  "${C[@]}" start "node-$first"
  wait_healthy 2
  sleep 12
  rec a
  body a

  step "Start node-$second second"
  "${C[@]}" start "node-$second"
  wait_healthy 3

  step "Wait for all nodes to converge on node-c's version-5 copy"
  wait_all_c

  step "Verify metadata and content on every node"
  for node in a b c; do
    rec "$node"
    assert_winner "$node"
    body "$node"
  done

  step "Allow two more anti-entropy rounds"
  sleep 12
  wait_all_c

  step "Stop this run"
  "${C[@]}" stop
  "${C[@]}" down
done

echo
echo "################ Equivocation and deterministic conflict unit tests"

step "Run the actual version-selection and equivocation tests"
(
  cd source
  go test ./internal/syncstate \
    -run 'TestPlanSelectsHigherVersionAndWriterID|TestPlanRejectsEquivocation' \
    -count=1 -v
)

echo
echo "PASS: both arrival orders selected node-c at version 5."
echo "PASS: equal-version equivocation test passed."
echo "Conflict-check containers and networks were removed; named data volumes were retained."
echo "Credentials in secrets-renewed/ remain private; do not commit or archive them."
