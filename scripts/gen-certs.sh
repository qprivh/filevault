#!/bin/sh
# gen-certs.sh — generate self-signed TLS certificates for internal gRPC services.
# Usage: ./scripts/gen-certs.sh [output-dir]
# Default output: ./certs/

set -e

OUT="${1:-certs}"
mkdir -p "$OUT"

# Generate CA key and certificate
openssl genrsa -out "$OUT/ca.key" 2048 2>/dev/null
openssl req -x509 -new -nodes -key "$OUT/ca.key" -sha256 -days 3650 \
  -subj "/CN=FileVault Internal CA" \
  -out "$OUT/ca.crt"

SERVICES="auth-service file-service version-service audit-service team-service permission-service conflict-service gateway"

for SVC in $SERVICES; do
  NAME="${SVC}-grpc"
  # Generate server key and CSR
  openssl genrsa -out "$OUT/${NAME}.key" 2048 2>/dev/null
  openssl req -new -key "$OUT/${NAME}.key" \
    -subj "/CN=${SVC}" \
    -out "$OUT/${NAME}.csr"

  # SAN config: service container name + localhost
  SAN="DNS:${SVC},DNS:filevault-${SVC%%-*},DNS:localhost,IP:127.0.0.1"
  cat > "$OUT/${NAME}.cnf" <<EOF
[req]
distinguished_name = req_distinguished_name
req_extensions = v3_req
[req_distinguished_name]
[v3_req]
basicConstraints = CA:FALSE
keyUsage = nonRepudiation, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth, clientAuth
subjectAltName = ${SAN}
EOF

  # Sign with CA
  openssl x509 -req -in "$OUT/${NAME}.csr" \
    -CA "$OUT/ca.crt" -CAkey "$OUT/ca.key" -CAcreateserial \
    -out "$OUT/${NAME}.crt" -days 365 -sha256 \
    -extensions v3_req -extfile "$OUT/${NAME}.cnf"

  # Clean up temp files
  rm -f "$OUT/${NAME}.csr" "$OUT/${NAME}.cnf"

  echo "  ✓ $SVC → $OUT/${NAME}.crt"
done

# Generate a combined cert+key for services that need it
# Also generate client cert for the gateway
cp "$OUT/ca.crt" "$OUT/ca.pem"

echo ""
echo "Done. Certificates in $OUT/"
echo "Set env vars:"
echo "  TLS_ENABLED=true"
echo "  TLS_CERT_FILE=/certs/<service>-grpc.crt"
echo "  TLS_KEY_FILE=/certs/<service>-grpc.key"
