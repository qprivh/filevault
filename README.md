# FileVault

> Self-hosted file storage with team collaboration, version history, granular sharing, and live conflict resolution.

Built as a monorepo of seven Go microservices behind a single HTTPS gateway, with a vanilla-JS frontend. Designed to be one `docker-compose up` away from running. Optionally deployable on Kubernetes.

---

## Features

- **Personal & team file storage** with role-based access (admin / editor / viewer)
- **Versioning** — every upload is a new version; revert to any prior one at any time
- **Granular sharing** — per-user permissions: read / write / delete / share
- **Conflict detection & resolution** — optimistic concurrency control; if two users edit the same file in parallel, the second upload is held back and shown to the user with a side-by-side diff and four resolution options (keep mine / keep server / merge manually / abandon)
- **Deduplication** — identical content is stored once on disk regardless of how many users upload it
- **Audit log** — every mutation is recorded transactionally via an outbox pattern (at-least-once delivery, no lost events on rollback)
- **TLS by default** — Nginx terminates HTTPS with a self-signed cert (replace for production)

---

## Quick start (Docker)

**Requirements:** Docker Desktop (Windows/Mac) or Docker Engine (Linux) with `docker-compose`.

```bash
# 1. Clone and configure
git clone https://01.tomorrow-school.ai/git/atakhtan/filevault.git
cd filevault
cp .env.example .env
# Edit .env — set JWT_SECRET (any random string, min 32 chars)

# 2. Start all services
docker-compose up -d

# 3. Wait ~15 seconds for all containers to become healthy
# 4. Open https://localhost and accept the self-signed certificate
# 5. Register, create an account, log in — you're in

# ATTENTION, IF YOUR DOCKER HAS SOME ISSUES WITH VERSION THEN USE
docker compose down --remove-orphans
docker compose up -d --build
```

**To stop:** `docker-compose down`

**To wipe data:** `docker-compose down -v`

---

## Architecture

```
                            ┌───────────┐
                            │  Browser  │
                            └─────┬─────┘
                                  │ HTTPS
                            ┌─────▼─────┐
                            │   Nginx   │  :443
                            └─────┬─────┘
                                  │
                            ┌─────▼─────┐
                            │  Gateway  │  :8080  (HTTP+JWT)
                            └─────┬─────┘
                                  │  gRPC
   ┌────────┬────────┬────────────┼────────────┬────────┬────────┐
   │        │        │            │            │        │        │
┌──▼──┐  ┌──▼──┐  ┌──▼────┐  ┌────▼───┐  ┌─────▼────┐ ┌─▼────┐ ┌─▼──────┐
│Auth │  │File │  │Version│  │  Team  │  │Permission│ │Audit │ │Conflict│
│50051│  │50052│  │ 50053 │  │ 50055  │  │  50056   │ │50054 │ │ 50057  │
└──┬──┘  └──┬──┘  └──┬────┘  └────┬───┘  └─────┬────┘ └─┬────┘ └─┬──────┘
   └────────┴────────┴────────────┼────────────┴────────┴────────┘
                                  │
                            ┌─────▼─────┐
                            │ PostgreSQL │  :5432
                            └───────────┘
```

Each service owns its own RPCs, talks only to Postgres, and is authorized at the gRPC boundary (defense in depth — the gateway also enforces JWT). Audit events are written to an outbox in the same transaction as the mutation; a worker in audit-service drains the outbox into `audit_logs`.

See [STATUS.md](STATUS.md) for the full API and schema reference.

---

## Tech stack

| Layer | Tech |
|-------|------|
| Backend | Go 1.25, gRPC, protobuf |
| Database | PostgreSQL 16 |
| Reverse proxy / TLS | Nginx (Alpine) |
| Frontend | Vanilla JS, Diff2Html + jsdiff for conflict viewer |
| Orchestration | Docker Compose / Kubernetes |
| Tests | `database/sql` + sqlmock (unit), live services (integration), Playwright (E2E) |

---

## Development mode

For local development and integration tests, internal gRPC ports need to be exposed on the host machine:

```bash
docker-compose -f docker-compose.yml -f docker-compose.dev.yml up -d
```

This exposes services on ports 50051–50057, and mounts frontend as live volume (JS/CSS/HTML changes appear after hard refresh without rebuilding).

**Never use this override in production** — internal services bypass gateway authentication.

For production, use the default compose file — only ports 80, 443, 8080, and 5432 are exposed.

---

## Running the test suite

```bash
# All Go tests (unit + integration)
go test ./...

# Single service with verbose output
go test ./file-service/... -v

# Playwright E2E (requires running dev stack)
cd tests/e2e
npm install
npm test
```

---

## Kubernetes deployment (Docker Desktop)

> **Prerequisites:** Docker Desktop with Kubernetes enabled.
> В Docker Desktop встроен свой K8s — включите в Settings → Kubernetes → Enable Kubernetes.

### 1. Включить ingress-nginx

```bash
kubectl apply -f https://raw.githubusercontent.com/kubernetes/ingress-nginx/controller-v1.12.0/deploy/static/provider/cloud/deploy.yaml
kubectl wait --namespace ingress-nginx --for=condition=ready pod --selector=app.kubernetes.io/component=controller --timeout=120s
```

### 2. Собрать образы

Docker Desktop K8s использует образы из локального Docker daemon. Соберите их:

```bash
docker build -f auth-service/Dockerfile          -t filevault-auth:latest .
docker build -f file-service/Dockerfile          -t filevault-files:latest .
docker build -f version-service/Dockerfile       -t filevault-versions:latest .
docker build -f audit-service/Dockerfile         -t filevault-audit:latest .
docker build -f team-service/Dockerfile          -t filevault-teams:latest .
docker build -f permission-service/Dockerfile    -t filevault-permissions:latest .
docker build -f conflict-service/Dockerfile      -t filevault-conflicts:latest .
docker build -f gateway/Dockerfile               -t filevault-gateway:latest .
docker build -f nginx/Dockerfile                 -t filevault-nginx:latest .
docker build -f docs/Dockerfile.postgres         -t filevault-db:latest .
```

### 3. Подготовить nginx конфиг

В K8s Ingress терминирует TLS, поэтому nginx должен работать в HTTP-режиме:

```bash
# Для K8s — временно заменяем конфиг
cp nginx/nginx-k8s.conf nginx/nginx.conf
docker build -f nginx/Dockerfile -t filevault-nginx:latest .
```

### 4. Деплой

```bash
kubectl apply -f k8s/00-namespace.yaml
kubectl apply -f k8s/01-secrets.yaml
kubectl apply -f k8s/03-schema-configmap.yaml
kubectl apply -f k8s/02-postgres.yaml
kubectl wait --for=condition=ready pod -l app=filevault-db -n filevault --timeout=120s
kubectl apply -f k8s/04-service-template.yaml
kubectl apply -f k8s/05-ingress.yaml
```

### 5. Настроить hosts

Добавьте в файл hosts (`C:\Windows\System32\drivers\etc\hosts` для Windows, `/etc/hosts` для Linux/Mac):

```
127.0.0.1 filevault.local
```

### 6. Открыть в браузере

```
http://filevault.local
```

### 7. Вернуть конфиг обратно для Docker

```bash
git checkout -- nginx/nginx.conf
```

### Остановка

```bash
kubectl delete namespace filevault
```

---

## Test scenarios

Each scenario assumes a fresh stack. Create two accounts via the Register UI:

- **alice** — `alice@test.com / pass123`
- **bob** — `bob@test.com / pass123`

Open the second user in an incognito window so both sessions are live at the same time.

### Scenario 1 — Personal upload + version history

**As alice:**

1. Sidebar → **Upload** → drag any text file (e.g. `notes.txt` containing `hello v1`)
2. Sidebar → **My Files** → click the file card → **FileDetails** modal opens
3. **Overview tab** → see `v1`, size, created/updated timestamps
4. Close, **Upload** the same filename with new content (`hello v2`) → backend creates `v2`
5. Open FileDetails → **History tab** → two versions listed, newest on top
6. Click **Revert** on `v1` → server creates `v3` as a copy of `v1`'s content
7. Download to verify content matches `v1`

### Scenario 2 — Share file with another user

**As alice (file owner):**

1. Click file card → FileDetails → **Sharing tab** → **+ Share with user**
2. Search for `bob` → select user
3. Tick **read** and **write** (leave delete and share off) → **Grant**
4. Sharing tab now lists Bob with his permissions

**As bob (incognito):**

5. **Shared with me** → see alice's file with permission badges
6. Open FileDetails → can read history and download, but no Delete button (no `can_delete`)
7. Click **⬆ Update file** in Overview → upload new content → succeeds (because of `can_write`)

**As alice:**

8. Open same file → History → now shows the version Bob just uploaded with his name as the author

### Scenario 3 — Team workflow

**As alice:**

1. **Teams** → **+ Create team** → name "Engineering"
2. Open the team → **Settings tab** → search `bob` → **Add as editor**
3. **Files tab** → **+ Upload to Team** → upload `architecture.md`

**As bob:**

4. **Teams** → "Engineering" appears → open it → see `architecture.md`
5. Click it → FileDetails works the same as for personal files
6. Try **⬆ Update file** with a new version → succeeds (editor role allows write)

**As alice:**

7. **Settings tab** → change Bob's role from `editor` to `viewer`

**As bob (reload):**

8. Try **Update file** again → blocked (viewer cannot write)
9. Try delete (if button shown) → blocked

### Scenario 4 — Conflict detection

Requires both windows logged in at the same time. Both users members of a team with editor role.

1. Both alice and bob open `report.txt` → both see v1
2. Alice uploads new content → v2
3. Bob (still on v1) uploads → server returns conflict
4. Bob sees the Conflict viewer with side-by-side diff
5. Bob picks "Keep mine" → conflict resolved

### Scenario 5 — Audit log

```bash
docker exec filevault-db psql -U postgres -d filevault \
  -c "SELECT action, created_at FROM audit_logs ORDER BY created_at DESC LIMIT 20;"
```

---

## Project structure

```
filevault/
├── docker-compose.yml           # production Docker stack
├── docker-compose.dev.yml       # dev override (ports + live frontend)
├── k8s/                         # Kubernetes manifests
├── docs/schema.sql              # auto-applied on first DB start
├── docs/migrations/             # incremental migrations
├── proto/                       # gRPC contracts
├── internal/                    # shared libraries
│   ├── audit/                   # transactional outbox client
│   ├── authz/                   # authorization checker
│   └── tls/                     # TLS configuration
├── *-service/                   # microservices (7 total)
├── gateway/                     # HTTP → gRPC proxy
├── frontend/                    # vanilla JS UI
├── nginx/                       # reverse proxy configs
│   ├── nginx.conf               # Docker (production)
│   └── nginx-k8s.conf           # K8s (no TLS, Ingress handles it)
└── tests/                       # integration + E2E
```

---

## API reference

The full REST and gRPC API surface — endpoints, methods, authorization rules, error mappings — lives in [STATUS.md](STATUS.md).

---

## Switching between Docker and K8s nginx configs

Docker Compose uses nginx to terminate HTTPS. Kubernetes uses Ingress for TLS, so nginx should run in HTTP mode.

```bash
# For Docker (default)
git checkout -- nginx/nginx.conf

# For K8s
cp nginx/nginx-k8s.conf nginx/nginx.conf
docker build -f nginx/Dockerfile -t filevault-nginx:latest .
# Then deploy to cluster

# Switch back to Docker
git checkout -- nginx/nginx.conf
```

---

## Versioning

This project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). See [CHANGELOG.md](CHANGELOG.md) for release history.

---

## Design decisions

### File storage: on disk, not as BYTEA in the database

The task brief mentions storing file content "in binary format in the SQL
database". We **deliberately chose a different approach**: file **content** is
stored on disk (`STORAGE_ROOT`), while the database holds only **metadata** —
name, size, version, owner and a SHA-256 hash ([file-service/store.go](file-service/store.go), `file_versions` table).

This is the industry-standard pattern (used by Dropbox, S3, Git LFS) and is
explicitly recommended by the PostgreSQL community for large binary objects.
Reasons:

- **The database stays small** — only lightweight metadata, not gigabytes of blobs.
- **Fast, cheap backups** — backing up the DB doesn't drag every file along.
- **Memory-friendly** — content is streamed from disk in chunks (gRPC streaming)
  instead of loading whole BYTEA values into memory.
- **Free deduplication** — identical content yields the same SHA-256 hash, so it
  is physically stored once on disk regardless of how many users upload it.
- **Scalable** — the storage backend can later be moved to object storage (S3)
  without touching the schema.

**Trade-off (acknowledged):** the disk↔DB link is not fully atomic — in theory a
metadata write could succeed while the disk write fails. Metadata operations are
wrapped in transactions, and for our use case this trade-off is acceptable. This
is a conscious engineering choice, not an oversight.

### CI/CD: GitHub Actions format on a Gitea host

The pipeline in [.github/workflows/ci.yml](.github/workflows/ci.yml) is written in
**GitHub Actions** format and covers build, `go vet`, tests (with `-race`),
`golangci-lint` and Docker image builds for all services.

The workflow exists for **both platforms** (identical logic):
[.github/workflows/ci.yml](.github/workflows/ci.yml) for GitHub and
[.gitea/workflows/ci.yml](.gitea/workflows/ci.yml) for Gitea (which looks for
workflows under `.gitea/workflows/` by default).

**`push: false` vs `push: true` — when and why to change it.**

The Docker build step currently uses `push: false`: images are **built and
validated** (so a broken Dockerfile fails CI) but **not uploaded** to a registry.

- **Keep `push: false`** for CI-only validation, and on this Gitea host — pushing
  needs **Gitea Actions runners + a registry** that only the **server
  administrator** can enable, not the project team. So `push: true` would have
  nothing to push to here.
- **Switch to `push: true`** when you have a registry and want each build on
  `main`/tags to be **automatically published** for deployment (true CD). On
  GitHub this needs one extra step — `docker/login-action` with registry
  credentials — then deployers/K8s can `pull` the image instead of building it
  locally.

In short: `false` = "just check it compiles", `true` = "publish it so it can be
deployed". It is left at `false` because this repo runs on Gitea without
team-controlled runners — a platform constraint, not an oversight.

---

## License

Internal project — no license assigned.

---

## Authors

| Name | Handle |
|------|--------|
| Alibi Takhtanov | [@atakhtan](https://01.tomorrow-school.ai/git/atakhtan) |
| Zhomart Utemissov | [@zutemiss](https://01.tomorrow-school.ai/git/zutemiss) |
| Nurly Kamenov | [@nkamenov](https://01.tomorrow-school.ai/git/nkamenov) |
| Maxat Shaimardinov | [@mshaimard](https://01.tomorrow-school.ai/git/mshaimard) |
