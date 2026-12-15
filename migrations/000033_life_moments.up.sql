-- The person's timeline: what happened, in which year, and the stage of life
-- it belongs to. They write moments, and SELA fills some in from what they
-- allow it to read.
CREATE TABLE life_moments (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    year smallint NOT NULL,
    title varchar(120) NOT NULL,
    note varchar(500),
    stage varchar(40),
    -- Set on a moment SELA filled in, until the person changes it.
    source varchar(10),
    source_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT life_moments_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT life_moments_year_check CHECK (year BETWEEN 1900 AND 2200),
    CONSTRAINT life_moments_source_check CHECK (source IN ('journal', 'message', 'memory', 'habit', 'step'))
);

CREATE INDEX life_moments_user_id_idx ON life_moments (user_id, year DESC);
