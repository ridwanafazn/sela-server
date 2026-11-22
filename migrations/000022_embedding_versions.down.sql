DROP INDEX IF EXISTS journal_embeddings_user_model_version_idx;

ALTER TABLE journal_embeddings
    DROP CONSTRAINT IF EXISTS journal_embeddings_chunking_version_check,
    DROP CONSTRAINT IF EXISTS journal_embeddings_journal_version_check;

ALTER TABLE journal_embeddings
    DROP COLUMN IF EXISTS chunking_version,
    DROP COLUMN IF EXISTS journal_version;
