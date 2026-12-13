-- A deleted chat message leaves its insight evidence behind, marked as deleted
-- and pointing at nothing.
ALTER TABLE insight_evidence DROP CONSTRAINT insight_evidence_one_source_check;
ALTER TABLE insight_evidence ADD CONSTRAINT insight_evidence_one_source_check CHECK (
    (journal_id IS NOT NULL)::int +
    (message_id IS NOT NULL)::int +
    (memory_id IS NOT NULL)::int = 1
    OR (journal_id IS NULL AND message_id IS NULL AND memory_id IS NULL AND source_deleted_at IS NOT NULL)
);
