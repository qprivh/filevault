# FileVault - Team File Sharing with Version Control

Internal team file-sharing system with version tracking, RBAC permissions,
optimistic concurrency conflict resolution, and immutable audit logging.

## Architecture

```
Frontend (HTML/JS) --> Nginx (TLS) --> API Gateway (REST)
                                          |
                    +---------------------+---------------------+
                    v                     v                     v
              Auth Service         File Service         Version Service
              Team Service      Permission Service    Conflict Service
              Audit Service
                    |                     |                     |
                    +---------------------+---------------------+
                                          v
                                    PostgreSQL 16
```

| Service | Port | Responsibility |
|---------|------|----------------|
| auth-service | 50051 | Registration, login, JWT |
| file-service | 50052 | Upload, download, deduplication |
| version-service | 50053 | History, revert, compare |
| audit-service | 50054 | Immutable action logging |
| team-service | 50055 | Teams, member roles |
| permission-service | 50056 | File sharing RBAC |
| conflict-service | 50057 | Concurrent edit resolution |
| gateway | 8080 | REST to gRPC translation |
| nginx | 443 | TLS termination, static frontend |

## Quick Start

### Prerequisites

- Docker and Docker Compose
- Go 1.25+ (for local development)

### Run with Docker

```bash
docker compose up --build
```

Open https://localhost in your browser (self-signed certificate).

The database schema is applied automatically on first start via
docs/schema.sql mounted into PostgreSQL init.

### Run Tests

```bash
# Unit tests (all services, no running infrastructure needed)
go test ./...

# Integration tests (requires running services)
docker compose up -d
go test -tags=integration ./tests/integration/...

# E2E browser tests (requires running stack)
cd tests/e2e && npm install && npx playwright test
```

## API Endpoints (Gateway)

The production REST contract is versioned under `/api/v1`. Legacy `/api/...`
paths are kept as deprecated aliases for backward compatibility.

### Auth
| Method | Path | Description |
|--------|------|-------------|
| POST | /api/v1/auth/register | Register user |
| POST | /api/v1/auth/login | Login, get JWT tokens |

### Files
| Method | Path | Description |
|--------|------|-------------|
| POST | /api/v1/files/upload | Upload file (multipart) |
| GET | /api/v1/files/ | List my files |
| GET | /api/v1/files/shared | List shared with me |
| GET | /api/v1/files/{id} | Download file |
| DELETE | /api/v1/files/{id} | Soft delete |
| GET | /api/v1/files/{id}/history | Version history |
| GET | /api/v1/files/{id}/compare?version_a=1&version_b=2 | Compare versions |
| POST | /api/v1/files/{id}/revert | Revert to version |

### Teams, Permissions, Conflicts
See STATUS.md for the full endpoint reference.

## Key Features

- SHA-256 deduplication - identical content stored once on disk
- Optimistic concurrency - conflict detection via based_on_version
- RBAC permissions - read/write/delete/share per file
- Immutable audit log - append-only, enforced at DB level
- Version control - full history, revert, metadata comparison

## Project Structure

```
auth-service/       Authentication microservice
file-service/         File upload/download
version-service/      Version history and revert
team-service/         Team management
permission-service/   RBAC for file sharing
conflict-service/     Concurrent edit resolution
audit-service/        Action logging
gateway/              REST API gateway
frontend/             Vanilla JS UI
proto/                gRPC protobuf definitions
docs/                 Database schema and migrations
tests/                Integration and E2E tests
```

## Contributing

See CONTRIBUTING.md for Git Flow workflow and branch naming.
