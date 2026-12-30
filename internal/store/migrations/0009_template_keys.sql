-- Key layouts in named templates and templates per extension.

-- The model a template is laid out for (only used for the number of keys
-- shown in the editor; the template works on every model).
ALTER TABLE config_templates ADD COLUMN model TEXT NOT NULL DEFAULT '';

-- Programmable keys of a named template. The keys of an extension override
-- them position by position.
CREATE TABLE template_keys (
    id            INTEGER PRIMARY KEY,
    template_id   INTEGER NOT NULL REFERENCES config_templates(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL,
    type          TEXT NOT NULL,
    value         TEXT NOT NULL DEFAULT '',
    label         TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    UNIQUE(template_id, position)
);

-- A template can follow a person: every phone assigned to the extension gets it.
ALTER TABLE extensions ADD COLUMN template_id INTEGER REFERENCES config_templates(id) ON DELETE SET NULL;
