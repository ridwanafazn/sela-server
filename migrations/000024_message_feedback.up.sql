-- Append-only feedback on Companion assistant messages. Feedback never stores
-- prompt or journal content; source correctness is an optional boolean.
CREATE TABLE message_feedback (
    id uuid PRIMARY KEY,
    message_id uuid NOT NULL,
    user_id uuid NOT NULL,
    helpful boolean NOT NULL,
    source_correct boolean,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT message_feedback_message_id_fkey
        FOREIGN KEY (message_id) REFERENCES messages (id) ON DELETE CASCADE,
    CONSTRAINT message_feedback_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE INDEX message_feedback_message_id_created_at_idx
    ON message_feedback (message_id, created_at DESC);

CREATE INDEX message_feedback_user_id_created_at_idx
    ON message_feedback (user_id, created_at DESC);
