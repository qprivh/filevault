-- ============================================
-- FileVault Database Schema
-- ============================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ============================================
-- USERS
-- ============================================
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(50)  UNIQUE NOT NULL,
    email         VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    is_active     BOOLEAN DEFAULT true,
    created_at    TIMESTAMP DEFAULT NOW(),
    updated_at    TIMESTAMP DEFAULT NOW()
);

-- ============================================
-- TEAMS
-- ============================================
CREATE TABLE teams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    description TEXT,
    owner_id UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- ============================================
-- TEAM MEMBERS
-- ============================================
CREATE TABLE team_members (
    team_id    UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       VARCHAR(20) NOT NULL CHECK (role IN ('admin', 'editor', 'viewer')),
    joined_at  TIMESTAMP DEFAULT NOW(),
    PRIMARY KEY (team_id, user_id)
);

-- ============================================
-- FILES (metadata only, content stored on disk)
-- ============================================
CREATE TABLE files (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(255) NOT NULL,
    owner_id    UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    is_deleted  BOOLEAN DEFAULT false,  -- soft delete
    created_at  TIMESTAMP DEFAULT NOW(),
    updated_at  TIMESTAMP DEFAULT NOW()
);

-- ============================================
-- FILE VERSIONS
-- ============================================
CREATE TABLE file_versions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    file_id     UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    version_num INTEGER NOT NULL,
    file_path   TEXT NOT NULL,
    file_hash   VARCHAR(64) NOT NULL,  -- SHA-256
    size_bytes  BIGINT NOT NULL,
    uploaded_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    comment     TEXT,
    created_at  TIMESTAMP DEFAULT NOW(),
    UNIQUE (file_id, version_num)
);

-- ============================================
-- PERMISSIONS (Unix-style)
-- ============================================
CREATE TABLE permissions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    resource_id   UUID NOT NULL,
    resource_type VARCHAR(10) NOT NULL CHECK (resource_type IN ('file', 'folder')),
    can_read      BOOLEAN DEFAULT false,
    can_write     BOOLEAN DEFAULT false,
    can_delete    BOOLEAN DEFAULT false,
    can_share     BOOLEAN DEFAULT false,
    granted_by    UUID REFERENCES users(id),
    granted_at    TIMESTAMP DEFAULT NOW(),
    UNIQUE (user_id, resource_id)
);

-- ============================================
-- AUDIT LOGS (append-only, never UPDATE/DELETE)
-- ============================================
CREATE TABLE audit_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID REFERENCES users(id) ON DELETE SET NULL,
    action      VARCHAR(50) NOT NULL,
    resource_id UUID,
    details     JSONB,
    ip_address  INET,
    created_at  TIMESTAMP DEFAULT NOW()
);



-- ============ CONFLICTS ============
-- Tracking concurrent file edits via optimistic concurrency control.
-- When user uploads based on outdated version, conflict is detected.

CREATE TABLE conflicts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    file_id             UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    based_on_version    INTEGER NOT NULL,
    current_version     INTEGER NOT NULL,
    conflicting_content BYTEA NOT NULL,
    conflicting_hash    VARCHAR(64) NOT NULL,
    status              VARCHAR(20) NOT NULL DEFAULT 'detected',
    resolution          VARCHAR(20),
    resolved_version    INTEGER,
    detected_at         TIMESTAMP NOT NULL DEFAULT now(),
    resolved_at         TIMESTAMP,

    CONSTRAINT conflicts_status_check
        CHECK (status IN ('detected', 'resolved', 'abandoned')),
    CONSTRAINT conflicts_resolution_check
        CHECK (resolution IS NULL OR resolution IN ('keep_mine', 'keep_theirs', 'merged'))
);

CREATE INDEX idx_conflicts_file_id    ON conflicts(file_id);
CREATE INDEX idx_conflicts_user_id    ON conflicts(user_id);
CREATE INDEX idx_conflicts_status     ON conflicts(status);
CREATE INDEX idx_conflicts_detected   ON conflicts(detected_at DESC);


-- ============================================
-- AUDIT OUTBOX (transactional audit pattern)
-- ============================================
-- Services write events here within their own transactions.
-- A worker in audit-service polls and transfers to audit_logs.
CREATE TABLE audit_outbox (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL,
    action       VARCHAR(50) NOT NULL,
    resource_id  UUID,
    details      JSONB,
    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    processed_at TIMESTAMP
);

CREATE INDEX idx_outbox_pending
  ON audit_outbox(created_at)
  WHERE processed_at IS NULL;


-- Reference semantics: файлы могут быть "связаны" с командами без копирования.
-- Один файл может быть прилинкован к нескольким командам.
CREATE TABLE IF NOT EXISTS team_file_links (
    team_id    UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    file_id    UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    added_by   UUID NOT NULL REFERENCES users(id),
    added_at   TIMESTAMP DEFAULT now(),
    PRIMARY KEY (team_id, file_id)
);

CREATE INDEX IF NOT EXISTS idx_tfl_team ON team_file_links(team_id);
CREATE INDEX IF NOT EXISTS idx_tfl_file ON team_file_links(file_id);

-- ============================================
-- INDEXES
-- ============================================

-- file_versions: чаще всего ищем по file_id
CREATE INDEX idx_fv_file_id     ON file_versions(file_id);
-- дедупликация: быстро найти файл по хэшу
CREATE INDEX idx_fv_hash        ON file_versions(file_hash);

-- permissions: проверка прав при каждом запросе
CREATE INDEX idx_perm_user_id   ON permissions(user_id);
CREATE INDEX idx_perm_resource  ON permissions(resource_id);

-- audit: фильтрация по юзеру, дате и action для отчётов
CREATE INDEX idx_audit_user_id  ON audit_logs(user_id);
CREATE INDEX idx_audit_created  ON audit_logs(created_at DESC);
CREATE INDEX idx_audit_action   ON audit_logs(action);

-- files: быстрый поиск файлов команды
CREATE INDEX idx_files_owner_id ON files(owner_id);
-- files: поиск по имени для пользователя (включая owner_id для уникальности)
CREATE INDEX idx_files_name_owner ON files(name, owner_id) WHERE is_deleted = false;