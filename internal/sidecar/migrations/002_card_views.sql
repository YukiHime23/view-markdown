ALTER TABLE document_ui_states
    ADD COLUMN card_views_json TEXT NOT NULL DEFAULT '{}';
