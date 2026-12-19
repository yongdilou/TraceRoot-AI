-- PostgreSQL integration assertions for migration 008.
-- Run after all migrations on a fresh PostgreSQL database.
DO $traceroot_assertions$
DECLARE
    project_a UUID;
    project_b UUID;
    investigation_a UUID;
    hypothesis_a UUID;
    evidence_a UUID;
    evidence_b UUID;
    rejected BOOLEAN;
BEGIN
    INSERT INTO projects (key, name)
    VALUES ('migration-008-test-a', 'Migration 008 Test A')
    RETURNING id INTO project_a;

    INSERT INTO projects (key, name)
    VALUES ('migration-008-test-b', 'Migration 008 Test B')
    RETURNING id INTO project_b;

    INSERT INTO investigations (project_id, title, problem_statement)
    VALUES (project_a, 'Hypothesis lifecycle test', 'Validate hypothesis and evidence relations.')
    RETURNING id INTO investigation_a;

    INSERT INTO hypotheses (
        investigation_id, project_id, statement, expected_if_true, expected_if_false
    ) VALUES (
        investigation_a, project_a, 'An empty identifier list skips a repository filter.',
        'The query has no identifier predicate.', 'The query retains an identifier predicate.'
    ) RETURNING id INTO hypothesis_a;

    INSERT INTO evidence (project_id, evidence_type, content_hash, taint_labels)
    VALUES (project_a, 'TEST_EVIDENCE', repeat('a', 64), '["test_untrusted_source"]'::jsonb)
    RETURNING id INTO evidence_a;

    INSERT INTO evidence (project_id, evidence_type, content_hash)
    VALUES (project_b, 'TEST_EVIDENCE', repeat('b', 64))
    RETURNING id INTO evidence_b;

    INSERT INTO hypothesis_evidence (
        hypothesis_id, evidence_id, project_id, relation_type,
        rationale, assessed_by_type, assessed_by, assessment_version
    ) VALUES (
        hypothesis_a, evidence_a, project_a, 'SUPPORTS',
        'Migration test only.', 'ANONYMOUS', '', 'migration-008-test'
    );

    INSERT INTO investigation_events (
        investigation_id, sequence_no, event_type, actor_type, actor_id, payload, event_hash
    ) VALUES (
        investigation_a, 1, 'HYPOTHESIS_CREATED', 'ANONYMOUS', '', '{}', repeat('c', 64)
    );

    rejected := FALSE;
    BEGIN
        INSERT INTO hypothesis_evidence (
            hypothesis_id, evidence_id, project_id, relation_type, assessed_by_type
        ) VALUES (
            hypothesis_a, evidence_b, project_b, 'CONTRADICTS', 'ANONYMOUS'
        );
    EXCEPTION WHEN foreign_key_violation THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'cross-project hypothesis/evidence relation was accepted';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM hypotheses
        WHERE id = hypothesis_a
          AND expected_if_true <> ''
          AND expected_if_false <> ''
    ) THEN
        RAISE EXCEPTION 'hypothesis expected observations were not persisted';
    END IF;
END;
$traceroot_assertions$;
