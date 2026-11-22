-- Embeddings are version-aware so retrieval can never pair an old vector with
-- a newer journal version. Existing rows receive version 0 so they are
-- ineligible until re-embedded.
ALTER TABLE journal_embeddings
    ADD COLUMN journal_version integer NOT NULL DEFAULT 0,
    ADD COLUMN chunking_version varchar(100) NOT NULL DEFAULT 'chunking/v1';

ALTER TABLE journal_embeddings
    ALTER COLUMN journal_version DROP DEFAULT,
    ALTER COLUMN chunking_version DROP DEFAULT;

ALTER TABLE journal_embeddings
    ADD CONSTRAINT journal_embeddings_journal_version_check
        CHECK (journal_version >= 0),
    ADD CONSTRAINT journal_embeddings_chunking_version_check
        CHECK (chunking_version <> '');

CREATE INDEX journal_embeddings_user_model_version_idx
    ON journal_embeddings (user_id, embedding_model, journal_version);
