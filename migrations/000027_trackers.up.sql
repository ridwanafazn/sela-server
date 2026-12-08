-- Trackers follow a habit the user wants to stop or reduce. The data is
-- sensitive: it is deleted for real (no soft delete), cascades with the user,
-- and no AI feature reads it yet. Runs, longest run, and counts are derived
-- from the events, so there is nothing to keep in step.
CREATE TABLE trackers (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    kind varchar(20) NOT NULL,
    -- A label of the user's own. Required for kind 'other', optional otherwise.
    name varchar(40),
    goal varchar(6) NOT NULL,
    show_days boolean NOT NULL DEFAULT true,
    -- When the first run began. It may lie in the past.
    started_at timestamptz NOT NULL,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT trackers_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT trackers_kind_check CHECK (kind IN (
        'smoking', 'vaping', 'alcohol', 'gambling', 'adult_content', 'gaming',
        'social_media', 'substances', 'shopping', 'food', 'other'
    )),
    CONSTRAINT trackers_goal_check CHECK (goal IN ('quit', 'reduce')),
    CONSTRAINT trackers_other_name_check CHECK (kind <> 'other' OR name IS NOT NULL)
);

CREATE INDEX trackers_user_id_idx ON trackers (user_id, created_at);

-- A 'slip' or 'start' event begins a new run. An 'urge' or 'note' does not.
CREATE TABLE tracker_events (
    id uuid PRIMARY KEY,
    tracker_id uuid NOT NULL,
    user_id uuid NOT NULL,
    kind varchar(10) NOT NULL,
    -- When it happened, not when it reached the server.
    occurred_at timestamptz NOT NULL,
    note varchar(500),
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT tracker_events_tracker_id_fkey FOREIGN KEY (tracker_id) REFERENCES trackers (id) ON DELETE CASCADE,
    CONSTRAINT tracker_events_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT tracker_events_kind_check CHECK (kind IN ('start', 'urge', 'slip', 'note'))
);

CREATE INDEX tracker_events_tracker_time_idx ON tracker_events (tracker_id, occurred_at DESC, id DESC);
