#!/usr/bin/env bash
# Generates a throw-away CA and server certificate for TLS tests. Never use outside fixtures.
set -euo pipefail
d="$(cd "$(dirname "$0")/.." && pwd)/tests/fixtures/certs"; mkdir -p "$d"; cd "$d"
[ -f server.pem ] && [ "${1:-}" != "--force" ] && { echo "certs exist"; exit 0; }
openssl req -x509 -newkey rsa:2048 -nodes -days 825 -keyout ca-key.pem -out ca.pem -subj "/CN=DBNyawit Test CA" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
openssl req -newkey rsa:2048 -nodes -keyout server-key.pem -out server.csr -subj "/CN=localhost" 2>/dev/null
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca-key.pem -CAcreateserial -days 825 -out server.pem \
  -extfile <(printf "subjectAltName=DNS:localhost\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth") 2>/dev/null
# An unrelated CA, for negative tests.
openssl req -x509 -newkey rsa:2048 -nodes -days 825 -keyout /dev/null -out wrong-ca.pem -subj "/CN=Unrelated CA" 2>/dev/null
rm -f server.csr ca.srl ca-key.pem
chmod 644 ./*.pem   # container users differ from the host user; these keys are disposable
echo "certs written to $d"
