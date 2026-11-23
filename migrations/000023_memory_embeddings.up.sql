CREATE TABLE memory_embeddings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL,
    memory_id uuid NOT NULL,
    embedding_model varchar(100) NOT NULL,
    content_hash varchar(32) NOT NULL,
    embedding vector(768) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT memory_embeddings_user_id_fkey
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT memory_embeddings_memory_id_fkey
        FOREIGN KEY (memory_id) REFERENCES personal_memories (id) ON DELETE CASCADE,
    CONSTRAINT memory_embeddings_memory_model_key
        UNIQUE (memory_id, embedding_model),
    CONSTRAINT memory_embeddings_content_hash_check
        CHECK (content_hash <> '')
);

CREATE INDEX memory_embeddings_user_model_idx
    ON memory_embeddings (user_id, embedding_model);
