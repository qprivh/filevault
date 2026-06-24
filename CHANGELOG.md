# Changelog

All notable changes to FileVault are documented in this file.
Format based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
versioning follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.1.0] — 2026-06-22

### Added
- gRPC TLS: shared `internal/tls` package — all 8 services support TLS_ENABLED=true/false
- CI/CD pipeline: `.github/workflows/ci.yml` — build, vet, test (incl. -race), lint, Docker build
- Retry + circuit breaker in gateway: retryInterceptor (2 attempts, 100ms backoff) + circuitBreaker (5 failures → 10s open)
- Authorization shared library: `internal/authz/checker.go` — replaces duplicated checkFileAccess in file-service and version-service
- Download integrity check: GetFile verifies SHA-256 content hash before returning
- API versioning: `/api/v1/` routes added; legacy `/api/` routes preserved for backward compatibility
- CompareVersions: line-based diff via `github.com/sergi/go-diff` (replaces previous "not implemented yet" stub)
- uploader_email in version history: GetHistory JOINs users table, returns email alongside uploaded_by UUID
- CONTRIBUTING.md: Git Flow, branch naming, PR template, release procedure, test instructions
- `.env.example` with JWT_SECRET documentation
- `scripts/gen-certs.sh` for self-signed TLS certificate generation
- git tags v0.1.0, v0.2.0, v0.3.0, v0.4.0-alpha (missing versions from CHANGELOG)

### Changed
- **RevertToVersion** is now transactional: wrapped in BeginTx/Commit, audit via LogTx inside the same transaction
- **JWT_SECRET** is now required: default `"change-me-in-production"` removed; auth-service fatals if env var is empty
- **docker-compose.yml**: JWT_SECRET via `${JWT_SECRET:?}`, shared TLS_ENABLED variable, yaml anchors for service config
- **gateway Dockerfile**: now copies `internal/` directory for tls/authz packages
- **audit-service Dockerfile**: now copies `internal/` directory for tls package
- **Frontend**: API calls migrated from `/api/` to `/api/v1/` via `API_BASE = '/api/v1'`

### Fixed
- TestRevertToVersion_Success now correctly mocks BeginTx/Commit flow
- TestGetFile tests updated to include file_hash column in query expectations

## [0.4.0-alpha] — 2026-06-03

### Added
- Audit Service with 4 gRPC methods (LogAction, GetUserLogs, GetResourceLogs, QueryLogs)
- Cross-service audit integration (auth/file/version services log all actions)
- Fire-and-forget async audit logging via goroutines
- 8 unit tests for audit service

### Changed
- File upload logic: 4-case state machine (created / new_version / duplicate / content_exists)
- Frontend: multi-file upload with detailed Upload Report modal
- Gateway: 100MB upload limit via MaxBytesReader

### Fixed
- Multi-file selection from native dialog
- Drag & drop now replaces selection instead of appending
- Choose Files button click handler

## [0.3.0] — 2026-06-02

### Added
- Frontend with vanilla JS (login, register, file upload, version history)
- Nginx reverse proxy with SSL termination
- 31 Playwright E2E tests

## [0.2.0] — 2026-06-01

### Added
- File Service (upload with SHA-256 deduplication, versioning)
- Version Service (history, revert)
- API Gateway (REST → gRPC translation)
- Integration tests across services

## [0.1.0] — 2026-05-28

### Added
- Initial database schema (7 tables, 8 indexes)
- Auth Service (JWT, bcrypt, registration, login)
- Docker Compose orchestration
- TDD setup with sqlmock

[1.1.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v1.1.0
[Unreleased]: https://01.tomorrow-school.ai/git/nkamenov/filevault/compare/v1.1.0...HEAD
[0.4.0-alpha]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.4.0-alpha
[0.3.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.3.0
[0.2.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.2.0
[0.1.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.1.0