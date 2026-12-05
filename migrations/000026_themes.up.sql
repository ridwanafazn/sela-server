-- Themes are short subjects a user keeps writing about. Extraction is off until
-- the user turns it on, and everything the model suggests stays editable.
CREATE TABLE themes (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    name varchar(40) NOT NULL,
    normalized_name varchar(80) NOT NULL,
    sensitive boolean NOT NULL DEFAULT false,
    -- Set when the theme was merged or renamed away, so the old name keeps
    -- resolving to the theme the user chose.
    merged_into_id uuid,
    -- Set when the user deleted the theme. The name stays reserved so a later
    -- extraction does not bring it back.
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT themes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT themes_merged_into_id_fkey FOREIGN KEY (merged_into_id) REFERENCES themes (id) ON DELETE CASCADE,
    CONSTRAINT themes_user_normalized_name_key UNIQUE (user_id, normalized_name)
);

CREATE TABLE journal_themes (
    journal_id uuid NOT NULL,
    theme_id uuid NOT NULL,
    source varchar(10) NOT NULL,
    -- A removed link is kept so re-extraction after an edit cannot restore it.
    removed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT journal_themes_pkey PRIMARY KEY (journal_id, theme_id),
    CONSTRAINT journal_themes_journal_id_fkey FOREIGN KEY (journal_id) REFERENCES journals (id) ON DELETE CASCADE,
    CONSTRAINT journal_themes_theme_id_fkey FOREIGN KEY (theme_id) REFERENCES themes (id) ON DELETE CASCADE,
    CONSTRAINT journal_themes_source_check CHECK (source IN ('ai', 'user'))
);

CREATE INDEX journal_themes_theme_id_idx ON journal_themes (theme_id);

ALTER TABLE privacy_preferences
    ADD COLUMN theme_extraction_enabled boolean NOT NULL DEFAULT false;
