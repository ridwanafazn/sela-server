-- Efforts are what an insight suggests trying. Steps are the ones a person kept,
-- asked about again after a few days. No counts, scores, or streaks.
ALTER TABLE insights ADD COLUMN efforts jsonb;

CREATE TABLE steps (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    insight_id uuid,
    text varchar(200) NOT NULL,
    status varchar(10) NOT NULL DEFAULT 'open',
    -- What happened, in the person's words.
    note varchar(500),
    check_in_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT steps_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT steps_insight_id_fkey FOREIGN KEY (insight_id) REFERENCES insights (id) ON DELETE SET NULL,
    CONSTRAINT steps_status_check CHECK (status IN ('open', 'done', 'dropped'))
);

CREATE INDEX steps_user_id_idx ON steps (user_id, created_at DESC);
-- Saving the same suggestion twice keeps one step.
CREATE UNIQUE INDEX steps_open_text_key ON steps (user_id, lower(text)) WHERE status = 'open';
