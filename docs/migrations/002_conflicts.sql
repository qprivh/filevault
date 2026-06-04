-- Conflict tracking for concurrent file edits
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