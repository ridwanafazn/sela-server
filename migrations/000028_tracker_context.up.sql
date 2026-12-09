-- Whether the Companion may read the user's trackers. Off until the user turns
-- it on: a habit someone is trying to stop is sensitive, and it is not covered
-- by the journal and memory choice.
ALTER TABLE privacy_preferences
    ADD COLUMN tracker_context_enabled boolean NOT NULL DEFAULT false;
