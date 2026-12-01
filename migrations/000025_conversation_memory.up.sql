-- Rolling conversation summaries and message embeddings for long
-- conversations. Summaries are append-only versions; the newest row is active.
CREATE TABLE conversation_summaries (
    id uuid PRIMARY KEY,
    conversation_id uuid NOT NULL,
    user_id uuid NOT NULL,
    summary text NOT NULL,
    through_message_id uuid NOT NULL,
    through_created_at timestamptz NOT NULL,
    message_count integer NOT NULL,
    prompt_version varchar(50) NOT NULL,
    model varchar(100) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT conversation_summaries_conversation_id_fkey
        FOREIGN KEY (conversation_id) REFERENCES conversations (id) ON DELETE CASCADE,
    CONSTRAINT conversation_summaries_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT conversation_summaries_through_message_id_fkey
        FOREIGN KEY (through_message_id) REFERENCES messages (id) ON DELETE CASCADE
);

CREATE INDEX conversation_summaries_conversation_id_created_at_idx
    ON conversation_summaries (conversation_id, created_at DESC);

CREATE INDEX conversation_summaries_user_id_created_at_idx
    ON conversation_summaries (user_id, created_at DESC);

CREATE TABLE message_embeddings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    message_id uuid NOT NULL,
    embedding_model varchar(100) NOT NULL,
    content_hash varchar(32) NOT NULL,
    embedding vector(768) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT message_embeddings_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT message_embeddings_conversation_id_fkey
        FOREIGN KEY (conversation_id) REFERENCES conversations (id) ON DELETE CASCADE,
    CONSTRAINT message_embeddings_message_id_fkey
        FOREIGN KEY (message_id) REFERENCES messages (id) ON DELETE CASCADE,
    CONSTRAINT message_embeddings_message_model_key
        UNIQUE (message_id, embedding_model),
    CONSTRAINT message_embeddings_content_hash_check
        CHECK (content_hash <> '')
);

CREATE INDEX message_embeddings_user_conversation_model_idx
    ON message_embeddings (user_id, conversation_id, embedding_model);
