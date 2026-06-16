# Changelog

All notable changes to FileVault are documented in this file.
Format based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
versioning follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Versioned REST API contract under `/api/v1/...`.
- Deprecated legacy `/api/...` alias with `Deprecation` and successor-version headers.
- Shared gRPC unary client retry/backoff interceptor for transient internal service failures.
- Optional internal gRPC mTLS mode with Docker Compose TLS overlay and certificate generation script.
- Horizontal scaling overlay with Docker DNS service discovery and gRPC round_robin load balancing.
- CI workflows for Gitea and GitHub Actions covering Go tests, Compose validation, and Playwright E2E.
- Kubernetes manifest bundle with namespace, services, deployments, PVCs, and LoadBalancer entrypoint.
- gRPC client streaming upload path (`UploadFileStream`) for large files, used by gateway uploads.
- `buf`/`scripts/generate-proto.sh` workflow for protobuf regeneration.
- `RELEASE.md` with semantic versioning and release checklist.

## [0.5.0] — 2026-06-16

### Added
- `CompareVersions` RPC with SHA-256 hash and metadata diff
- REST endpoint `GET /api/v1/files/{id}/compare?version_a=&version_b=`
- Permission checks in file-service (GetFile, DeleteFile) and version-service (GetHistory, Revert)
- Conflict resolution now creates a real file version on `keep_mine` / `merged`
- Immutable audit_logs enforced via PostgreSQL rules
- Auto-apply `docs/schema.sql` on Docker PostgreSQL init
- `README.md` and `CONTRIBUTING.md` (Git Flow documentation)
- Integration tests isolated behind `-tags=integration` build tag

### Fixed
- Schema drift: `teams.created_by` renamed to `teams.owner_id` (matches team-service)
- Gateway test mocks updated for `SearchUsers` and `ListSharedFiles` RPCs
- Revert comment bug: `string(rune)` replaced with `fmt.Sprintf` for version >= 10
- `go test ./...` now passes without running services

### Changed
- conflict-service shares `files_storage` volume with file-service
- docker-compose mounts schema.sql into postgres init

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

[Unreleased]: https://01.tomorrow-school.ai/git/nkamenov/filevault/compare/v0.4.0-alpha...HEAD
[0.4.0-alpha]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.4.0-alpha
[0.3.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.3.0
[0.2.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.2.0
[0.1.0]: https://01.tomorrow-school.ai/git/nkamenov/filevault/releases/tag/v0.1.0