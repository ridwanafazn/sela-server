-- What SELA has already put on a timeline, so a moment the person removed or
-- reworded is not put back.
CREATE TABLE life_moment_suggestions (
    user_id uuid NOT NULL,
    title varchar(120) NOT NULL,
    year smallint NOT NULL,
    -- The writing it was read from, so a later run does not read it again
    -- under another wording.
    source_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT life_moment_suggestions_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX life_moment_suggestions_title_key ON life_moment_suggestions (user_id, lower(title));

-- What the weekly filling may read, on top of the privacy settings.
CREATE TABLE life_moment_fill_settings (
    user_id uuid PRIMARY KEY,
    journals boolean NOT NULL DEFAULT true,
    chats boolean NOT NULL DEFAULT true,
    habits boolean NOT NULL DEFAULT false,
    last_run_at timestamptz,

    CONSTRAINT life_moment_fill_settings_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
