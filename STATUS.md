# FileVault — Architecture Reference

> Living document. Updated as services are built.
> Final documentation will be derived from this.

---

## Services Overview

| Service | Port | Status | Tests |
|---------|------|--------|-------|
| Auth | 50051 | ✅ Done | 11 |
| File | 50052 | ✅ Done | 20 |
| Version | 50053 | ✅ Done | 13 |
| Audit | 50054 | ✅ Done | 8 |
| Team | 50055 | ✅ Done | 14 |
| Permission | 50056 | ✅ Done | 15 |
| Conflict | 50057 | ✅ Done | 16 |
| Gateway | 8080 | ✅ Done | 16 |
| Nginx | 443 | ✅ Done | — |
| **Total Go unit tests** | | | **113** |
| **Total Integration tests** | | | **9** |
| **Total E2E tests** | | | **60** |
| **Grand total** | | | **182** |

---

## Network Topology

**Production** (`docker-compose.yml`):
- Exposed to host: nginx (80, 443), gateway (8080), postgres (5432)
- Internal only: all gRPC services (50051–50057) — only reachable via gateway

**Development** (`docker-compose.yml + docker-compose.dev.yml`):
- All gRPC ports also exposed to host for direct integration tests
- Never use in production

---

## Database Schema (actual columns from psql)

### users
id              uuid PK

username        varchar(50)

email           varchar(255) unique

password_hash   varchar(255)

created_at      timestamp

### teams
id              uuid PK

name            varchar(100)

owner_id        uuid FK → users(id)

description     text

created_at      timestamp

### team_members
team_id         uuid PK,FK

user_id         uuid PK,FK

role            varchar(20)   -- admin/editor/viewer

joined_at       timestamp

### team_file_links  (Etap 1.1 — reference semantics)
team_id    uuid PK,FK → teams(id) ON DELETE CASCADE
file_id    uuid PK,FK → files(id) ON DELETE CASCADE
added_by   uuid FK → users(id)
added_at   timestamp DEFAULT now()

INDEX idx_tfl_team (team_id)
INDEX idx_tfl_file (file_id)

# Reference semantics: a file always belongs to its owner (personal namespace).
# A team "sees" the file via a link row. One file can be linked to many teams.

### files
id              uuid PK

name            varchar(255)

owner_id        uuid FK

team_id         uuid FK (nullable)

is_deleted      bool

created_at      timestamp

updated_at      timestamp

### file_versions
id              uuid PK

file_id         uuid FK

version_num     int

file_path       varchar(500)

file_hash       varchar(64)   -- SHA-256

size_bytes      bigint

uploaded_by     uuid FK

comment         text

created_at      timestamp

### permissions
id              uuid PK

user_id         uuid FK → users(id) ON DELETE CASCADE

resource_id     uuid

resource_type   varchar(10)   CHECK IN ('file', 'folder')

can_read        bool DEFAULT false

can_write       bool DEFAULT false

can_delete      bool DEFAULT false

can_share       bool DEFAULT false

granted_by      uuid FK → users(id)

granted_at      timestamp DEFAULT now()
UNIQUE (user_id, resource_id)

INDEX idx_perm_resource (resource_id)

INDEX idx_perm_user_id (user_id)

### audit_logs
id              uuid PK

user_id         uuid (nullable)

action          varchar(50)

resource_id     uuid (nullable)

details         jsonb

ip_address      inet (nullable)

created_at      timestamp

### audit_outbox  (transactional audit pattern)
id              uuid PK

user_id         uuid NOT NULL

action          varchar(50) NOT NULL

resource_id     uuid (nullable)

details         jsonb

created_at      timestamp DEFAULT now()

processed_at    timestamp (nullable)   -- worker marks after transfer
INDEX idx_outbox_pending (created_at) WHERE processed_at IS NULL

### conflicts
id                    uuid PK

file_id               uuid FK → files(id) ON DELETE CASCADE

user_id               uuid FK → users(id) ON DELETE CASCADE

based_on_version      int

current_version       int

conflicting_content   bytea

conflicting_hash      varchar(64)

status                varchar(20)    CHECK IN ('detected','resolved','abandoned')  DEFAULT 'detected'

resolution            varchar(20)    CHECK IN ('keep_mine','keep_theirs','merged')  nullable

resolved_version      int            nullable

detected_at           timestamp      DEFAULT now()

resolved_at           timestamp      nullable
INDEX idx_conflicts_file_id  (file_id)

INDEX idx_conflicts_user_id  (user_id)

INDEX idx_conflicts_status   (status)

INDEX idx_conflicts_detected (detected_at DESC)

---

## Service RPC Methods

### Auth Service (proto/auth/auth.proto)
Register(username, email, password)         → user_id, message

Login(email, password)                      → access_token, refresh_token, user_id

ValidateToken(token)                        → valid, user_id, email

SearchUsers(query, limit)                   → []UserInfo

### File Service (proto/file/file.proto)
UploadFile(filename, content, user_id, team_id, comment, based_on_version)

→ file_id, version, file_hash, status*, message, duplicate_of, conflict_id

status: created | new_version | duplicate | content_exists | conflict

GetFile(file_id, user_id)                   → filename, content, version

DeleteFile(file_id, user_id)                → success, message  (soft delete)

ListFiles(user_id)                          → []FileInfo

ListSharedFiles(user_id)                    → []SharedFileInfo  (с расширенными perms)

### Version Service (proto/version/version.proto)
GetHistory(file_id, user_id)                → []Version           (read access required)

RevertToVersion(file_id, version_num, user_id)  → success, new_version  (write access required)

CompareVersions(file_id, v_a, v_b)          → diff

### Audit Service (proto/audit/audit.proto)
LogAction(user_id, action, resource_id, details, ip)   → log_id, success

GetUserLogs(user_id, limit)                            → []LogEntry

GetResourceLogs(resource_id, limit)                    → []LogEntry

QueryLogs(filters)                                     → []LogEntry, total
(LogAction is now used internally by the outbox worker, not by services)

### Team Service (proto/team/team.proto)
CreateTeam(name, description, user_id)           → Team    (creator becomes admin)

GetTeam(team_id, user_id)                        → Team    (member check)

AddMember(team_id, user_id, member_id, role)     → success (admin only)

RemoveMember(team_id, user_id, member_id)        → success (admin only)

UpdateMemberRole(team_id, user_id, member_id, new_role)  → success (admin only)

ListTeamMembers(team_id, user_id)                → []Member

ListUserTeams(user_id)                           → []Team

### Permission Service
GrantPermission(user_id, resource_id, resource_type, perms, granted_by)  → permission_id, success

RevokePermission(user_id, resource_id, granted_by)                       → success

CheckPermission(user_id, resource_id, action)                            → allowed

ListResourcePermissions(resource_id, requester_id)                       → []Permission

ListUserPermissions(user_id)                                             → []Permission

UpdatePermission(user_id, resource_id, perms, granted_by)                → success

### Conflict Service (proto/conflict/conflict.proto)
DetectConflict(file_id, user_id, based_on_version, current_version, content, hash)

→ conflict_id, created

GetConflict(conflict_id, user_id)               → Conflict + conflicting_content

ListUserConflicts(user_id, status?)             → []Conflict

ListFileConflicts(file_id, user_id)             → []Conflict   (file owner only)

ResolveConflict(conflict_id, user_id, resolution, merged_content?)

→ success, resolved_version

AbandonConflict(conflict_id, user_id)           → success

---

## Gateway REST Endpoints

### Auth
POST   /api/auth/register              → 201 user_id

POST   /api/auth/login                 → 200 tokens

GET    /api/users/search?q=...         → 200 []UserInfo

### Files
POST   /api/files/upload               → 201 file info + upload status

GET    /api/files/                     → 200 []file

GET    /api/files/shared               → 200 []shared file info

GET    /api/files/{id}                 → 200 raw content

DELETE /api/files/{id}                 → 200 success

GET    /api/files/{id}/history         → 200 []version

POST   /api/files/{id}/revert          → 200 new_version

### Teams
POST   /api/teams                              → 201 team

GET    /api/teams                              → 200 []team (user's)

GET    /api/teams/{id}                         → 200 team

GET    /api/teams/{id}/members                 → 200 []member

POST   /api/teams/{id}/members                 → 200 success

DELETE /api/teams/{id}/members/{userId}        → 200 success

PUT    /api/teams/{id}/members/{userId}/role   → 200 success

### Permissions
POST   /api/permissions                        → 201 permission_id

GET    /api/permissions/me                     → 200 []my permissions

GET    /api/permissions/resource/{id}          → 200 []who has access

GET    /api/permissions/check?resource=&action= → 200 { allowed }

PUT    /api/permissions                        → 200 success

DELETE /api/permissions?user=&resource=        → 200 success

### Conflicts
GET  /api/conflicts                            → 200 []my conflicts

GET  /api/conflicts?status=detected            → 200 filtered

GET  /api/conflicts/{id}                       → 200 conflict + content

GET  /api/conflicts/file/{fileId}              → 200 []file conflicts (owner only)

POST /api/conflicts/{id}/resolve               → 200 success

POST /api/conflicts/{id}/abandon               → 200 success

---

## Security Model (post-Etap 0)

### Authorization Matrix

A user has access to a file if **any** of these is true:
1. They are the file owner (full access)
2. The file is linked to a team they are a member of — role determines what they can do
3. They have an explicit permission row for this file

| Operation | Who can do it |
|-----------|---------------|
| Upload to own files | owner |
| Upload to shared file | owner OR user with `can_write` permission |
| Upload to team | team `admin` or `editor` (NOT viewer, NOT non-member) |
| Read file (download, history) | owner OR team member (any role) OR `can_read` permission |
| Write (new version, revert) | owner OR team `admin`/`editor` OR `can_write` permission |
| List file conflicts | file owner only |
| Delete file | owner OR team `admin` |
| Manage team members | team admin only |
| List file's teams (`/files/:id/teams`) | anyone who can read the file |

The check picks the **highest role** the user has across all teams the file is linked to (admin > editor > viewer).

### Authentication Flow
1. `POST /api/auth/login` → JWT (HS256, 24h)
2. Gateway middleware validates JWT on every request
3. JWT contains user_id, propagated to downstream services as field in gRPC request
4. Each service performs its own authorization checks (defense in depth)

### Upload Transactional Guarantees
- All file uploads run in a single Postgres transaction (BEGIN/COMMIT)
- Advisory lock on hash(owner_id || filename) prevents race conditions
- Orphan disk file cleanup on rollback
- Conflict detection is **fail-closed**: if conflict-service is unreachable, upload returns 503 instead of silently overwriting

---

## Cross-Service Patterns

### Audit Integration (Transactional Outbox)

All mutation methods write audit events to `audit_outbox` (same DB, same transaction as the operation):

```go
// Inside a transaction:
s.audit.LogTx(ctx, tx, userID, action, resourceID, detailsJSON)

// Outside any transaction:
s.audit.Log(ctx, s.db, userID, action, resourceID, detailsJSON)
```

A worker in audit-service polls outbox every 2s (batch=100, `FOR UPDATE SKIP LOCKED`)
and transfers rows to `audit_logs`, marking `processed_at`. Guarantees at-least-once
delivery — if a transaction rolls back, the event is rolled back too.

**Actions** (alphabetical):
- `conflict_abandoned`, `conflict_detected`, `conflict_resolved`
- `delete`, `download`
- `login`, `register`
- `permission_grant`, `permission_revoke`, `permission_update`
- `revert`
- `team_create`, `team_member_add`, `team_member_remove`, `team_role_update`
- `upload_conflict`, `upload_created`, `upload_dedup`, `upload_duplicate`, `upload_new_version`

### gRPC Error → HTTP Code Mapping (Gateway)
InvalidArgument     → 400

Unauthenticated     → 401

PermissionDenied    → 403

NotFound            → 404

AlreadyExists       → 409

Internal            → 500

Unavailable         → 503

### Transactions
- **File upload**: BEGIN → advisory_lock → SELECTs → INSERT files/versions → audit outbox → COMMIT.
  On rollback: tx undoes everything + orphan disk file is deleted.
- **File delete**: BEGIN → UPDATE soft delete → audit outbox → COMMIT.
- **Team creation**: insert team + insert admin member wrapped in tx.
- **Conflict resolution**: atomic UPDATE on conflicts row.

---

## Test Coverage

| Layer | Count | Tool |
|-------|-------|------|
| Unit (Go) | 113 | sqlmock |
| Integration (Go) | 9 | live services via dev override |
| E2E browser (Playwright) | 31 | chromium |
| E2E API (Playwright) | 29 | request.fetch |
| **Total** | **182** | |

---

## Open Items

- [x] Audit Service
- [x] Team Service
- [x] Permission Service
- [x] Conflict Service
- [x] Security audit (Etap 0): transactional uploads, fail-closed conflict, version/conflict authorization, hidden internal ports, team checks, audit outbox, schema auto-apply
- [x] Teams Files (Etap 1.1): reference semantics via team_file_links — members see linked files by their role
- [x] FileDetails modal (Etap 1.2): single modal with Overview / History / Sharing tabs; Sharing shows direct permissions (with username/email) and teams the file is linked to
- [x] Conflict diff/merge viewer (Etap 1.3): side-by-side diff via Diff2Html, Update file flow with optimistic concurrency (based_on_version), explicit file_id targeting to disambiguate same-named files; SVG icon set across all file actions
- [ ] Folders (real table with parent_id)
- [ ] AI service (Ollama + pgvector + RAG)
- [ ] K8s production (healthchecks, Helm, HPA, k6 load testing)
- [ ] CONTRIBUTING.md (Git Flow docs)
- [x] README.md polish
- [ ] v1.0.0 release tag

## Technical debt

- Add `file_hash` field to `proto/version/version.proto VersionInfo` so Overview tab can display SHA-256
- Drop `files.team_id` column entirely (now always NULL — replaced by team_file_links)
- K8s schema init Job (currently relying on docker-entrypoint-initdb.d)
- Consolidate duplicate `audit_client.go` across 5 services into a shared internal package