#!/usr/bin/env sh
set -eu

OUT_DIR="${1:-certs/grpc}"
SERVER_NAME="${GRPC_TLS_SERVER_NAME:-filevault.local}"

mkdir -p "$OUT_DIR"

openssl req -x509 -newkey rsa:4096 -days 3650 -nodes \
  -keyout "$OUT_DIR/ca.key" \
  -out "$OUT_DIR/ca.crt" \
  -subj "/CN=FileVault Dev gRPC CA"

openssl req -newkey rsa:2048 -nodes \
  -keyout "$OUT_DIR/service.key" \
  -out "$OUT_DIR/service.csr" \
  -subj "/CN=$SERVER_NAME"

cat > "$OUT_DIR/service.ext" <<EOF
subjectAltName=DNS:$SERVER_NAME,DNS:auth-service,DNS:file-service,DNS:version-service,DNS:audit-service,DNS:team-service,DNS:permission-service,DNS:conflict-service,DNS:gateway,DNS:filevault-auth,DNS:filevault-files,DNS:filevault-versions,DNS:filevault-audit,DNS:filevault-teams,DNS:filevault-permissions,DNS:filevault-conflicts,DNS:filevault-gateway,DNS:localhost,IP:127.0.0.1
extendedKeyUsage=serverAuth,clientAuth
EOF

openssl x509 -req -days 825 \
  -in "$OUT_DIR/service.csr" \
  -CA "$OUT_DIR/ca.crt" \
  -CAkey "$OUT_DIR/ca.key" \
  -CAcreateserial \
  -out "$OUT_DIR/service.crt" \
  -extfile "$OUT_DIR/service.ext"

rm -f "$OUT_DIR/service.csr" "$OUT_DIR/service.ext" "$OUT_DIR/ca.srl"
chmod 600 "$OUT_DIR"/*.key

printf 'Generated gRPC mTLS certificates in %s\n' "$OUT_DIR"
