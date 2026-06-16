# Release Management

FileVault follows [Semantic Versioning](https://semver.org/) and documents changes in `CHANGELOG.md`.

## Versioning Rules

- **MAJOR** (`x.0.0`): breaking API or deployment contract changes
- **MINOR** (`0.x.0`): backward-compatible features and production hardening
- **PATCH** (`0.0.x`): backward-compatible bug fixes

## Release Checklist

1. Ensure `develop` is green:
   - `go test ./...`
   - `docker compose -f docker-compose.yml -f docker-compose.scale.yml config`
   - `npm --prefix tests/e2e test` (with stack running)
2. Move `[Unreleased]` entries in `CHANGELOG.md` into a dated version section.
3. Create a release branch from `develop`:
   ```bash
   git checkout develop
   git pull origin develop
   git checkout -b release/0.6.0
   ```
4. Run final verification on the release branch.
5. Merge to `main` and tag:
   ```bash
   git checkout main
   git merge --no-ff release/0.6.0
   git tag -a v0.6.0 -m "Release 0.6.0"
   git push origin main --tags
   ```
6. Merge the release branch back into `develop`:
   ```bash
   git checkout develop
   git merge --no-ff release/0.6.0
   git push origin develop
   ```
7. Delete the release branch after merge.

## Production Deployment Profiles

### Default local/dev
```bash
docker compose up -d --build
```

### TLS-enabled internal gRPC
```bash
./scripts/generate-grpc-certs.sh
docker compose -f docker-compose.yml -f docker-compose.tls.yml up -d --build
```

### Horizontally scaled services
```bash
docker compose -f docker-compose.yml -f docker-compose.scale.yml up -d --build
```

### Production-like Compose stack
```bash
./scripts/generate-grpc-certs.sh
docker compose \
  -f docker-compose.yml \
  -f docker-compose.tls.yml \
  -f docker-compose.scale.yml \
  up -d --build
```

### Kubernetes
```bash
kubectl apply -f k8s/filevault.yaml
```

## Artifact Notes

- REST API contract: `/api/v1/...`
- Legacy `/api/...` remains as deprecated alias
- Internal gRPC transport defaults to insecure for local dev
- Enable mTLS with `GRPC_TLS_ENABLED=true` and mounted certs
