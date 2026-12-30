CREATE TABLE IF NOT EXISTS document_ui_states (
    canonical_path      TEXT PRIMARY KEY,
    last_content_hash   TEXT NOT NULL,
    active_lens         TEXT NOT NULL DEFAULT 'wysiwyg',
    kanban_heading_lv   INTEGER NOT NULL DEFAULT 0,
    section_lenses_json TEXT NOT NULL DEFAULT '{}',
    grid_views_json     TEXT NOT NULL DEFAULT '{}',
    updated_at_unix_ms  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS document_scratch_notes (
    note_id            TEXT PRIMARY KEY,
    canonical_path     TEXT NOT NULL REFERENCES document_ui_states(canonical_path) ON DELETE CASCADE ON UPDATE CASCADE,
    block_anchor       TEXT NOT NULL DEFAULT '',
    note_text          TEXT NOT NULL,
    created_at_unix_ms INTEGER NOT NULL,
    updated_at_unix_ms INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_scratch_notes_path
    ON document_scratch_notes(canonical_path);

CREATE TABLE IF NOT EXISTS recent_workspaces (
    canonical_path      TEXT PRIMARY KEY,
    entry_kind          TEXT NOT NULL CHECK (entry_kind IN ('file', 'folder')),
    last_opened_unix_ms INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_recent_workspaces_last_opened
    ON recent_workspaces(last_opened_unix_ms DESC);
