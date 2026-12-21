DO $$
DECLARE
    index_definition TEXT;
BEGIN
    SELECT indexdef INTO index_definition
    FROM pg_indexes
    WHERE schemaname = current_schema()
      AND tablename = 'code_edges'
      AND indexname = 'idx_code_edges_reverse_resolved';

    IF index_definition IS NULL THEN
        RAISE EXCEPTION 'reverse resolved code edge index is missing';
    END IF;
    IF position('target_symbol_id' IN index_definition) = 0
       OR position('CALLS' IN index_definition) = 0
       OR position('EXECUTES_SQL' IN index_definition) = 0
       OR position('RESOLVED' IN index_definition) = 0 THEN
        RAISE EXCEPTION 'reverse resolved code edge index has unexpected definition: %', index_definition;
    END IF;
END $$;
