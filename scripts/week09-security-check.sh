#!/usr/bin/env bash
# Week 9 secure deployment verification.
# Run from the submission root. Uses an isolated Docker Compose project.
set -Eeuo pipefail

cd "$(dirname "$0")/.."

OUT="${CW2_WEEK09_TRANSCRIPT:-evidence/week09/compose-secure-run-rerun.txt}"
if [ -e "$OUT" ]; then
  echo "Refusing to overwrite existing evidence: $OUT" >&2
  exit 1
fi
mkdir -p evidence/week09
exec > >(tee "$OUT") 2>&1

step() { printf '\n$ %s\n' "$*"; }
fail() { echo "FAILED: $*" >&2; exit 1; }

export CW2_NODE_A_HOST_PORT=18471
export CW2_NODE_B_HOST_PORT=18472
export CW2_NODE_C_HOST_PORT=18473

C=(docker compose -p cw2-week09-tls13-finalcheck -f compose.secure.yaml)
TMP=""
cleanup() {
  if [ -n "$TMP" ]; then rm -rf "$TMP"; fi
}
trap cleanup EXIT

echo "Week 9 secure deployment verification"
echo "Date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "Commit: $(git rev-parse HEAD)"
echo "Host ports: 18471, 18472, 18473"

step "Check Docker Compose and Go"
docker compose version
(cd source && go env GOVERSION)

step "Check isolated Week 9 Docker resources and preserve existing data volumes"
containers=$(docker ps -aq --filter label=com.docker.compose.project=cw2-week09-tls13-finalcheck)
networks=$(docker network ls -q --filter label=com.docker.compose.project=cw2-week09-tls13-finalcheck)
volumes=$(docker volume ls -q --filter label=com.docker.compose.project=cw2-week09-tls13-finalcheck)

[ -z "$containers" ] ||
  fail "Week 9 containers still exist. Inspect them before continuing."
[ -z "$networks" ] ||
  fail "Week 9 networks still exist. Inspect them before continuing."
[ -z "$volumes" ] ||
  fail "Week 9 data volumes already exist. Inspect them; this script will not reuse or delete them."

echo "No existing Week 9 containers, networks or volumes."

step "Validate and reuse the existing private certificate set"
[ -d secrets-renewed ] || fail "secrets-renewed directory is missing."
[ "$(stat -f '%Lp' secrets-renewed)" = "700" ] ||
  fail "secrets-renewed must have directory permissions 700."

for f in \
  ca.crt jwt.key \
  node-a/server.crt node-a/server.key \
  node-b/server.crt node-b/server.key \
  node-c/server.crt node-c/server.key
do
  [ -s "secrets-renewed/$f" ] ||
    fail "Required security file is missing or empty: secrets-renewed/$f"
done

openssl x509 -in secrets-renewed/ca.crt -checkend 0 -noout ||
  fail "The CA certificate is expired or invalid."

for node in node-a node-b node-c; do
  cert="secrets-renewed/$node/server.crt"
  key="secrets-renewed/$node/server.key"

  openssl x509 -in "$cert" -checkend 0 -noout ||
    fail "$node certificate is expired or invalid."

  openssl verify -CAfile secrets-renewed/ca.crt "$cert" ||
    fail "$node certificate does not verify against the lab CA."

  openssl x509 -in "$cert" -noout -text | grep -Fq "DNS:$node" ||
    fail "$node certificate is missing its DNS identity."

  openssl x509 -in "$cert" -noout -text |
    grep -Fq "URI:spiffe://cw2.local/$node" ||
    fail "$node certificate is missing its SPIFFE identity."

  openssl x509 -in "$cert" -noout -text |
    grep -Fq "TLS Web Server Authentication" ||
    fail "$node certificate lacks server authentication usage."

  openssl x509 -in "$cert" -noout -text |
    grep -Fq "TLS Web Client Authentication" ||
    fail "$node certificate lacks client authentication usage."

  cert_hash=$(openssl x509 -in "$cert" -pubkey -noout |
    openssl pkey -pubin -outform DER | shasum -a 256 | awk '{print $1}')
  key_hash=$(openssl pkey -in "$key" -pubout -outform DER |
    shasum -a 256 | awk '{print $1}')

  [ "$cert_hash" = "$key_hash" ] ||
    fail "$node certificate and private key do not match."

  echo "$node: certificate, identity, validity and key match verified."
done

echo "Existing CA and JWT key are present. No credentials were regenerated."
TMP=$(mktemp -d)
chmod 700 "$TMP"
umask 077

step "Generate reader and writer JWTs without printing them"
(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key \
  -role reader -sub node-c -ttl 10m) > "$TMP/reader"
(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key \
  -role writer -sub student -ttl 10m) > "$TMP/writer"

printf 'Authorization: Bearer %s\n' "$(cat "$TMP/reader")" > "$TMP/reader.h"
printf 'Authorization: Bearer %s\n' "$(cat "$TMP/writer")" > "$TMP/writer.h"
echo "Reader and writer tokens created in a private temporary directory."

step "Validate secure Compose configuration"
"${C[@]}" config --quiet
"${C[@]}" config | grep -E 'SECURITY_MODE|127.0.0.1:1846' || true

step "Build and start the isolated three-node deployment"
"${C[@]}" up --build -d

healthy() {
  [ "$("${C[@]}" ps --format '{{.Health}}' | grep -c '^healthy$' || true)" -eq "$1" ]
}
wait_healthy() {
  for _ in $(seq 1 60); do
    if healthy 3; then
      echo "All three nodes are healthy."
      return 0
    fi
    sleep 2
  done
  "${C[@]}" ps
  fail "The three nodes did not all become healthy."
}
wait_healthy
"${C[@]}" ps

expect_http() {
  expected="$1"
  label="$2"
  shift 2
  actual=$(curl -sS -o "$TMP/body" -w '%{http_code}' "$@") ||
    fail "$label: curl could not complete the request"
  echo "$label: HTTP $actual (expected $expected)"
  [ "$actual" = "$expected" ] || {
    cat "$TMP/body"
    fail "$label returned HTTP $actual instead of $expected"
  }
  cat "$TMP/body"
  echo
}

expect_curl_failure() {
  label="$1"
  shift
  if curl -sS -o "$TMP/failure-body" "$@"; then
    fail "$label unexpectedly succeeded"
  else
    code=$?
    echo "$label: rejected by curl (exit $code)"
  fi
}

CA=(--cacert secrets-renewed/ca.crt)

step "Verify HTTPS health and node identities"
for item in "18471 node-a" "18472 node-b" "18473 node-c"; do
  read -r port node <<< "$item"
  expect_http 200 "Health $node" "${CA[@]}" "https://localhost:$port/healthz"
  grep -q "\"node_id\":\"$node\"" "$TMP/body" ||
    fail "Health response did not identify $node"
done

step "Verify plaintext HTTP is rejected on the HTTPS listener"
PLAIN_STATUS=$(curl -sS -o "$TMP/plaintext-body" -w '%{http_code}' \
  http://localhost:18471/healthz) ||
  fail "Plain HTTP rejection request could not complete."

echo "Plain HTTP response: HTTP $PLAIN_STATUS (expected 400)"
[ "$PLAIN_STATUS" = "400" ] ||
  fail "Plain HTTP returned HTTP $PLAIN_STATUS instead of 400."

grep -Fq "Client sent an HTTP request to an HTTPS server." "$TMP/plaintext-body" ||
  fail "Plain HTTP response did not contain the expected TLS rejection message."

echo "Plain HTTP was rejected by the HTTPS listener."

step "Verify the public API rejects an untrusted server certificate"
expect_curl_failure "Request without the lab CA" \
  https://localhost:18471/healthz

step "Verify missing JWT is rejected"
expect_http 401 "Unauthenticated file-list request" \
  "${CA[@]}" https://localhost:18471/v1/files

printf 'synthetic Week 9 security test file\n' > "$TMP/file"
SIZE=$(wc -c < "$TMP/file" | tr -d '[:space:]')
HASH=$( (sha256sum "$TMP/file" 2>/dev/null || shasum -a 256 "$TMP/file") | awk '{print $1}' )

step "Verify reader role cannot upload"
expect_http 403 "Reader upload" "${CA[@]}" \
  -H @"$TMP/reader.h" -X POST \
  -H "X-File-Size: $SIZE" -H "X-File-SHA256: $HASH" \
  --data-binary @"$TMP/file" \
  https://localhost:18471/v1/files/w9.txt

step "Verify writer role can upload"
expect_http 201 "Writer upload" "${CA[@]}" \
  -H @"$TMP/writer.h" -X POST \
  -H "X-File-Size: $SIZE" -H "X-File-SHA256: $HASH" \
  --data-binary @"$TMP/file" \
  https://localhost:18471/v1/files/w9.txt

step "Verify reader access to protected peer metadata"
for port in 18471 18472 18473; do
  expect_http 200 "Peer list on port $port" "${CA[@]}" \
    -H @"$TMP/reader.h" "https://localhost:$port/v1/peers"
done

step "Verify remote metadata request"
expect_http 200 "Remote file metadata" "${CA[@]}" \
  -H @"$TMP/reader.h" \
  'https://localhost:18473/v1/remote-files?peer_id=node-a'

step "Verify the private peer HTTPS port is not published to the host"
if "${C[@]}" port node-a 9444 >/dev/null 2>&1; then
  fail "Peer HTTPS port 9444 is unexpectedly published."
fi
echo "Peer HTTPS port 9444 is not published."

step "Create a separate untrusted certificate authority"
(cd source && go run ./cmd/devcert -out "$TMP/rogue" -ca-name "CW2 unrelated test CA")

step "Verify the public API rejects the rogue CA"
if curl -sS --cacert "$TMP/rogue/ca.crt" \
  -o "$TMP/rogue-body" https://localhost:18471/healthz \
  2>"$TMP/rogue-curl-error"; then
  fail "Rogue CA unexpectedly established a trusted HTTPS connection."
else
  ROGUE_CURL_STATUS=$?
fi
[[ "$ROGUE_CURL_STATUS" -eq 60 ]] ||
  fail "Expected curl exit 60 for an untrusted CA; received $ROGUE_CURL_STATUS."
grep -qi "unable to get local issuer certificate" "$TMP/rogue-curl-error" ||
  fail "Curl did not report the expected untrusted-issuer error."
echo "Rogue CA rejected: curl exit 60 (untrusted issuer)."

step "Verify the public API rejects a hostname mismatch"
expect_curl_failure "Hostname mismatch" \
  "${CA[@]}" --resolve wrong-name.test:18471:127.0.0.1 \
  https://wrong-name.test:18471/healthz

step "Verify TLS 1.3 is accepted"
TLS_RESULT=$(docker run --rm \
  --network cw2-week09-tls13-finalcheck_peers \
  -v "$PWD/secrets-renewed/ca.crt:/certs/ca.crt:ro" \
  curlimages/curl:8.12.1 \
  --connect-timeout 5 --cacert /certs/ca.crt \
  --tlsv1.3 --tls-max 1.3 -sS -o /dev/null \
  -w 'HTTP %{http_code}' https://node-a:8443/healthz) ||
  fail "TLS 1.3 connection failed."
echo "$TLS_RESULT"
[[ "$TLS_RESULT" == "HTTP 200" ]] ||
  fail "TLS 1.3 request did not return HTTP 200."

step "Verify TLS 1.2 is rejected"
if docker run --rm \
  --network cw2-week09-tls13-finalcheck_peers \
  -v "$PWD/secrets-renewed/ca.crt:/certs/ca.crt:ro" \
  curlimages/curl:8.12.1 \
  --connect-timeout 5 --cacert /certs/ca.crt \
  --tlsv1.2 --tls-max 1.2 -sS -o /dev/null \
  https://node-a:8443/healthz; then
  fail "TLS 1.2 unexpectedly connected."
fi
echo "TLS 1.2 rejected as required."

step "Verify node-a's registered certificate is accepted by node-b"
peer_curl() {
  docker run --rm \
    --network cw2-week09-tls13-finalcheck_peers \
    -v "$PWD/secrets-renewed/ca.crt:/certs/ca.crt:ro" \
    -v "$PWD/secrets-renewed/node-a/server.crt:/certs/node.crt:ro" \
    -v "$PWD/secrets-renewed/node-a/server.key:/certs/node.key:ro" \
    -v "$TMP:/tmp/cw2:ro" \
    curlimages/curl:8.12.1 \
    --connect-timeout 5 --cacert /certs/ca.crt "$@" \
    https://node-b:9444/v1/peer/files/w9.txt
}

PEER_STATUS=""
for _ in $(seq 1 30); do
  if PEER_STATUS=$(peer_curl \
    --cert /certs/node.crt --key /certs/node.key \
    -sS -o /dev/null -w '%{http_code}'); then
    case "$PEER_STATUS" in
      200|404) break ;;
      401) sleep 1 ;; # TLS succeeded; wait for node-a to register with node-b.
      *) fail "Unexpected peer response: HTTP $PEER_STATUS" ;;
    esac
  else
    fail "The node-a certificate could not complete the peer TLS request."
  fi
done
echo "Peer response: HTTP $PEER_STATUS"
case "$PEER_STATUS" in
  200|404) echo "Registered node-a peer identity accepted." ;;
  *) fail "Node-a was not registered with node-b within 30 seconds." ;;
esac

step "Verify node-b rejects a connection without a client certificate"
if PEER_ERROR=$(peer_curl -v -o /dev/null 2>&1); then
  fail "Node-b unexpectedly accepted a connection without a client certificate."
else
  PEER_CURL_STATUS=$?
  echo "$PEER_ERROR" | grep -Eqi \
    'alert|certificate required|handshake failure|certificate unknown|bad certificate' ||
    fail "Missing-client-certificate request failed for an unexpected reason."
  echo "Missing client certificate rejected during TLS handshake (curl exit $PEER_CURL_STATUS)."
fi

step "Verify node-b rejects a client certificate from the rogue CA"
if PEER_ERROR=$(peer_curl -v -o /dev/null \
  --cert /tmp/cw2/rogue/node-a/server.crt \
  --key /tmp/cw2/rogue/node-a/server.key 2>&1); then
  fail "Node-b unexpectedly accepted a client certificate from the rogue CA."
else
  PEER_CURL_STATUS=$?
  echo "$PEER_ERROR" | grep -Eqi \
    'alert|certificate required|handshake failure|certificate unknown|bad certificate' ||
    fail "Rogue-client-certificate request failed for an unexpected reason."
  echo "Untrusted client certificate rejected during TLS handshake (curl exit $PEER_CURL_STATUS)."
fi

step "Generate invalid JWT cases"
head -c 48 /dev/urandom > "$TMP/forged.key"
(cd source && go run ./cmd/devtoken -key "$TMP/forged.key" \
  -role writer -sub student -ttl 10m) > "$TMP/forged"
(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key \
  -role reader -sub student -ttl 1s) > "$TMP/expired"
(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key \
  -role reader -sub student -ttl 10m -aud other-api) > "$TMP/audience"
(cd source && go run ./cmd/devtoken -key ../secrets-renewed/jwt.key \
  -role reader -sub student -ttl 10m -iss someone-else) > "$TMP/issuer"
sleep 2

token_status() {
  curl -sS -o /dev/null -w '%{http_code}' "${CA[@]}" \
    -H "Authorization: Bearer $1" https://localhost:18471/v1/files
}
expect_token_status() {
  label="$1"
  token="$2"
  status=$(token_status "$token") || fail "$label request failed."
  echo "$label: HTTP $status (expected 401)"
  [ "$status" = 401 ] || fail "$label was not rejected."
}

step "Verify valid reader token is accepted"
expect_http 200 "Valid reader token" "${CA[@]}" \
  -H @"$TMP/reader.h" https://localhost:18471/v1/files

step "Verify invalid tokens are rejected"
expect_token_status "Forged signature" "$(cat "$TMP/forged")"
expect_token_status "Expired token" "$(cat "$TMP/expired")"
expect_token_status "Wrong audience" "$(cat "$TMP/audience")"
expect_token_status "Wrong issuer" "$(cat "$TMP/issuer")"
expect_token_status "Malformed token" "not-a-jwt"

BASIC_STATUS=$(curl -sS -o /dev/null -w '%{http_code}' "${CA[@]}" \
  -H 'Authorization: Basic c3R1ZGVudDpwYXNz' \
  https://localhost:18471/v1/files)
echo "Basic authentication: HTTP $BASIC_STATUS (expected 401)"
[ "$BASIC_STATUS" = 401 ] || fail "Basic authentication was not rejected."

step "Verify required security settings cannot be omitted"
refuse_start() {
  label="$1"
  expected_error="$2"
  shift 2

  if output=$("${C[@]}" run --rm --no-deps "$@" node-a 2>&1); then
    printf '%s\n' "$output"
    fail "$label: node unexpectedly started."
  else
    code=$?
    echo "$label: node refused to start (exit $code)"
    if ! printf '%s\n' "$output" | grep -Fq "$expected_error"; then
      echo "Unexpected startup failure; expected error: $expected_error"
      printf '%s\n' "$output"
      fail "$label: startup failed for an unexpected reason."
    fi
    printf '%s\n' "$output" | grep -F "$expected_error"
    echo "PASS: expected configuration error confirmed."
  fi
}

refuse_start "Missing JWT key" "JWT_KEY_FILE is required" -e JWT_KEY_FILE=
refuse_start "Missing TLS certificate" "TLS_CERT_FILE is required" -e TLS_CERT_FILE=
refuse_start "Missing TLS private key" "TLS_KEY_FILE is required" -e TLS_KEY_FILE=
refuse_start "Missing CA" "CA_FILE is required" -e CA_FILE=
refuse_start "Missing JWT issuer" "JWT_ISSUER is required" -e JWT_ISSUER=
refuse_start "Missing JWT audience" "JWT_AUDIENCE is required" -e JWT_AUDIENCE=

step "Verify container logs do not contain tokens or private keys"
LOGS=$("${C[@]}" logs --no-color)
if printf '%s\n' "$LOGS" | grep -Eiq 'eyJ[A-Za-z0-9_-]{10,}|Bearer[[:space:]]|PRIVATE KEY'; then
  fail "Potential credential material found in container logs."
fi
echo "No matching credential material found in container logs."

step "Stop the isolated Week 9 services without deleting volumes"
"${C[@]}" stop
"${C[@]}" logs --no-color | grep -E 'stopped cleanly' | tail -3 || true
"${C[@]}" down

echo
echo "Week 9 secure deployment checks completed."
echo "The Week 9 Docker project was stopped and removed without deleting volumes."
echo "Keep secrets-renewed/ private and out of Git and submission archives."
