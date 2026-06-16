# FileVault — Architecture Reference

> Living document. Updated as services are built.
> Final documentation will be derived from this.

---

## Services Overview

| Service | Port | Status | Tests |
|---------|------|--------|-------|
| Auth | 50051 | ✅ Done | 11 |
| File | 50052 | ✅ Done | 14 |
| Version | 50053 | ✅ Done | 9 |
| Audit | 50054 | ✅ Done | 8 |
| Team | 50055 | ✅ Done | 14 |
| Permission | 50056 | ✅ Done | 15 |
| Conflict | 50057 | ✅ Done | 14 |
| Gateway | 8080 | ✅ Done | 16 |
| Nginx | 443 | ✅ Done | — |
| **Total Go tests** | | | **108** |
| **Total E2E tests** | | | **60** |

---

## Database Schema (actual columns from psql)

### users
```
id              uuid PK
username        varchar(50)
email           varchar(255) unique
password_hash   varchar(255)
created_at      timestamp
```

### teams
```
id              uuid PK
name            varchar(100)
owner_id        uuid FK → users(id)
description     text
created_at      timestamp
```

### team_members
```
team_id         uuid PK,FK
user_id         uuid PK,FK
role            varchar(20)   -- admin/editor/viewer
joined_at       timestamp
```

### files
```
id              uuid PK
name            varchar(255)
owner_id        uuid FK
team_id         uuid FK (nullable)
is_deleted      bool
created_at      timestamp
updated_at      timestamp
```

### file_versions
```
id              uuid PK
file_id         uuid FK
version_num     int
file_path       varchar(500)
file_hash       varchar(64)   -- SHA-256
size_bytes      bigint
uploaded_by     uuid FK
comment         text
created_at      timestamp
```

### permissions
```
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
```

### audit_logs
```
id              uuid PK
user_id         uuid (nullable)
action          varchar(50)
resource_id     uuid (nullable)
details         jsonb
ip_address      inet (nullable)
created_at      timestamp
```

### conflicts
```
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
```

---

## Service RPC Methods

### Auth Service (proto/auth/auth.proto)
```
Register(username, email, password)         → user_id, message
Login(email, password)                      → access_token, refresh_token, user_id
ValidateToken(token)                        → valid, user_id, email
```

### File Service (proto/file/file.proto)
```
UploadFile(filename, content, user_id, team_id, comment)
  → file_id, version, file_hash, status*, message, duplicate_of
  * status: created | new_version | duplicate | content_exists

GetFile(file_id, user_id)                   → filename, content, version
DeleteFile(file_id, user_id)                → success, message  (soft delete)
ListFiles(user_id)                          → []FileInfo
```

### Version Service (proto/version/version.proto)
```
GetHistory(file_id, user_id)                → []Version
RevertToVersion(file_id, version_num)       → success, new_version
CompareVersions(file_id, v_a, v_b)          → diff
```

### Audit Service (proto/audit/audit.proto)
```
LogAction(user_id, action, resource_id, details, ip)   → log_id, success
GetUserLogs(user_id, limit)                            → []LogEntry
GetResourceLogs(resource_id, limit)                    → []LogEntry
QueryLogs(filters)                                     → []LogEntry, total
```

### Team Service (proto/team/team.proto)
```
CreateTeam(name, description, user_id)           → Team    (creator becomes admin)
GetTeam(team_id, user_id)                        → Team    (member check)
AddMember(team_id, user_id, member_id, role)     → success (admin only)
RemoveMember(team_id, user_id, member_id)        → success (admin only)
UpdateMemberRole(team_id, user_id, member_id, new_role)  → success (admin only)
ListTeamMembers(team_id, user_id)                → []Member
ListUserTeams(user_id)                           → []Team
```

### Permission Service
```
GrantPermission(user_id, resource_id, resource_type, perms, granted_by)  → permission_id, success

RevokePermission(user_id, resource_id, granted_by)  → success

CheckPermission(user_id, resource_id, action)  → allowed (true/false)  action: "read" | "write" | "delete" | "share"

ListResourcePermissions(resource_id, requester_id)  → []Permission   (только если у requester есть can_share)

ListUserPermissions(user_id)  → []Permission   (что мне доступно)

UpdatePermission(user_id, resource_id, perms, granted_by)  → success
```

---

### Conflict Service (proto/conflict/conflict.proto)
```
DetectConflict(file_id, user_id, based_on_version, current_version, content, hash)
  → conflict_id, created
GetConflict(conflict_id, user_id)               → Conflict + conflicting_content
ListUserConflicts(user_id, status?)             → []Conflict
ListFileConflicts(file_id, user_id)             → []Conflict
ResolveConflict(conflict_id, user_id, resolution, merged_content?)
  → success, resolved_version
AbandonConflict(conflict_id, user_id)           → success
```

## Gateway REST Endpoints

### Auth
```
POST   /api/v1/auth/register           → 201 user_id
POST   /api/v1/auth/login              → 200 tokens
```

### Files
```
POST   /api/v1/files/upload            → 201 file info + upload status
GET    /api/v1/files/                  → 200 []file
GET    /api/v1/files/{id}              → 200 raw content
DELETE /api/v1/files/{id}              → 200 success
GET    /api/v1/files/{id}/history      → 200 []version
POST   /api/v1/files/{id}/revert       → 200 new_version
```

### Teams
```
POST   /api/v1/teams                           → 201 team
GET    /api/v1/teams                           → 200 []team (user's)
GET    /api/v1/teams/{id}                      → 200 team
GET    /api/v1/teams/{id}/members              → 200 []member
POST   /api/v1/teams/{id}/members              → 200 success
DELETE /api/v1/teams/{id}/members/{userId}     → 200 success
PUT    /api/v1/teams/{id}/members/{userId}/role → 200 success
```
### Permissions
```
POST   /api/v1/permissions                     → 201 permission_id
GET    /api/v1/permissions/me                  → 200 []my permissions
GET    /api/v1/permissions/resource/{id}       → 200 []who has access
GET    /api/v1/permissions/check?resource=&action= → 200 { allowed }
PUT    /api/v1/permissions                     → 200 success
DELETE /api/v1/permissions?user=&resource=     → 200 success
```
### Conflicts
```
GET  /api/v1/conflicts                         → 200 []my conflicts
GET  /api/v1/conflicts?status=detected         → 200 filtered
GET  /api/v1/conflicts/{id}                    → 200 conflict + content
GET  /api/v1/conflicts/file/{fileId}           → 200 []file conflicts
POST /api/v1/conflicts/{id}/resolve            → 200 success
POST /api/v1/conflicts/{id}/abandon            → 200 success
```

---

## Cross-Service Patterns

### Audit Integration
All mutation methods log to Audit Service via fire-and-forget goroutine:
```go
s.audit.Log(userID, action, resourceID, detailsJSON)
```
Actions: `register`, `login`, `upload_created`, `upload_new_version`, 
`upload_duplicate`, `upload_dedup`, `upload_conflict`, `download`, `delete`, `revert`, 
`team_create`, `team_member_add`, `team_member_remove`, `team_role_update`,
`permission_grant`, `permission_revoke`, `permission_update`,
`conflict_detected`, `conflict_resolved`, `conflict_abandoned`

### gRPC Error → HTTP Code Mapping (Gateway)
```
InvalidArgument     → 400
Unauthenticated     → 401
PermissionDenied    → 403
NotFound            → 404
AlreadyExists       → 409
Internal            → 500
Unavailable         → 503
```

### Transactions
- File upload (insert file + insert version): wrapped in tx
- Team creation (insert team + insert admin member): wrapped in tx
- Conflict resolution: атомарное обновление статуса

---

## Test Coverage

| Layer | Count | Tool |
|-------|-------|------|
| Unit (Go) | 99 | sqlmock |
| Integration (Go) | 9 | live services |
| E2E browser (Playwright) | 31 | chromium |
| E2E API (Playwright) | 29 | request.fetch |
| **Total** | **168** | |

---

## Open Items

- [x] Audit Service
- [x] Team Service
- [x] Permission Service
- [x] Conflict Service
- [x] Frontend updates for teams/permissions/conflicts
- [x] README.md
- [x] CONTRIBUTING.md (Git Flow docs)
- [x] CompareVersions implementation
- [x] Permission enforcement across services
- [x] Conflict resolution creates file versions
- [x] Database schema auto-init in Docker
- [x] REST API versioning under /api/v1
- [x] gRPC retry/backoff for transient internal service failures
- [x] Optional internal gRPC mTLS mode via docker-compose.tls.yml
- [x] Horizontal scaling overlay with Docker DNS + gRPC round_robin
- [x] CI workflows for Go tests, Compose config, and E2E
- [x] Kubernetes manifest bundle
- [x] Streaming uploads for large files
- [x] Release management procedure (`RELEASE.md`)
- [ ] Final architecture diagrams (Mermaid)
- [ ] v1.0.0 release tag