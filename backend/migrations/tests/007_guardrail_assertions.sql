-- PostgreSQL integration assertions for migration 007.
-- Run after applying all migrations to a fresh PostgreSQL 16 database.
DO $traceroot_assertions$
DECLARE
    project_a UUID;
    project_b UUID;
    investigation_a UUID;
    hypothesis_a UUID;
    evidence_b UUID;
    event_a UUID;
    rejected BOOLEAN;
BEGIN
    INSERT INTO projects (key, name)
    VALUES ('migration-007-test-a', 'Migration 007 Test A')
    RETURNING id INTO project_a;

    INSERT INTO projects (key, name)
    VALUES ('migration-007-test-b', 'Migration 007 Test B')
    RETURNING id INTO project_b;

    INSERT INTO investigations (project_id, title, problem_statement)
    VALUES (project_a, 'Migration test', 'Validate project-scoped evidence constraints.')
    RETURNING id INTO investigation_a;

    INSERT INTO hypotheses (investigation_id, project_id, statement)
    VALUES (investigation_a, project_a, 'Evidence from project A belongs to this hypothesis.')
    RETURNING id INTO hypothesis_a;

    INSERT INTO evidence (project_id, evidence_type, content_hash)
    VALUES (project_b, 'TEST_EVIDENCE', repeat('b', 64))
    RETURNING id INTO evidence_b;

    INSERT INTO investigation_events (
        investigation_id, sequence_no, event_type, actor_type, actor_id, payload, event_hash
    ) VALUES (
        investigation_a, 1, 'INVESTIGATION_CREATED', 'SYSTEM', 'migration-test', '{}', repeat('a', 64)
    ) RETURNING id INTO event_a;

    rejected := FALSE;
    BEGIN
        UPDATE investigation_events SET actor_id = 'tampered' WHERE id = event_a;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'append-only trigger allowed UPDATE';
    END IF;

    rejected := FALSE;
    BEGIN
        INSERT INTO hypothesis_evidence (
            hypothesis_id, evidence_id, project_id, relation_type, assessed_by_type
        ) VALUES (
            hypothesis_a, evidence_b, project_b, 'SUPPORTS', 'SYSTEM'
        );
    EXCEPTION WHEN foreign_key_violation THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'cross-project hypothesis/evidence relation was accepted';
    END IF;
END;
$traceroot_assertions$;
