-- PostgreSQL integration assertions for migration 009.
-- Run after all migrations on a fresh PostgreSQL database.
DO $traceroot_assertions$
DECLARE
    project_a UUID;
    investigation_a UUID;
    hypothesis_a UUID;
    evidence_a UUID;
    evidence_b UUID;
    evidence_c UUID;
    event_a UUID;
    rejected BOOLEAN;
BEGIN
    INSERT INTO projects (key, name)
    VALUES ('migration-009-test-a', 'Migration 009 Test A')
    RETURNING id INTO project_a;

    INSERT INTO investigations (project_id, title, problem_statement)
    VALUES (project_a, 'Evidence lifecycle test', 'Verify lifecycle audit and linked investigation event.')
    RETURNING id INTO investigation_a;

    INSERT INTO hypotheses (investigation_id, project_id, statement)
    VALUES (investigation_a, project_a, 'Captured runtime log is no longer trustworthy.')
    RETURNING id INTO hypothesis_a;

    INSERT INTO evidence (project_id, evidence_type, content_hash, taint_labels)
    VALUES (project_a, 'TEST_EVIDENCE', repeat('d', 64), '["untrusted_runtime_log"]'::jsonb)
    RETURNING id INTO evidence_a;

    INSERT INTO hypothesis_evidence (
        hypothesis_id, evidence_id, project_id, relation_type, assessed_by_type
    ) VALUES (
        hypothesis_a, evidence_a, project_a, 'SUPPORTS', 'ANONYMOUS'
    );

    INSERT INTO evidence_lifecycle_events (
        evidence_id, sequence_no, event_type, from_status, to_status,
        reason, actor_type, actor_id, previous_event_hash, event_hash
    ) VALUES (
        evidence_a, 1, 'INVALIDATED', 'ACTIVE', 'INVALIDATED',
        'The captured record was associated with a different request.',
        'ANONYMOUS', '', NULL, repeat('e', 64)
    );

    UPDATE evidence SET lifecycle_status = 'INVALIDATED' WHERE id = evidence_a;

    INSERT INTO investigation_events (
        investigation_id, sequence_no, event_type, actor_type, actor_id,
        payload, event_hash
    ) VALUES (
        investigation_a, 1, 'EVIDENCE_INVALIDATED', 'ANONYMOUS', '',
        jsonb_build_object('evidence_id', evidence_a)::text, repeat('f', 64)
    ) RETURNING id INTO event_a;

    IF NOT EXISTS (
        SELECT 1 FROM evidence_lifecycle_events
        WHERE evidence_id = evidence_a AND sequence_no = 1
          AND to_status = 'INVALIDATED'
    ) THEN
        RAISE EXCEPTION 'evidence lifecycle event was not recorded';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM investigation_events
        WHERE id = event_a AND event_type = 'EVIDENCE_INVALIDATED'
    ) THEN
        RAISE EXCEPTION 'investigation timeline did not receive evidence invalidation';
    END IF;

    rejected := FALSE;
    BEGIN
        UPDATE evidence_lifecycle_events
        SET reason = 'rewritten'
        WHERE evidence_id = evidence_a;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'evidence lifecycle ledger allowed UPDATE';
    END IF;

    rejected := FALSE;
    BEGIN
        DELETE FROM evidence_lifecycle_events WHERE evidence_id = evidence_a;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'evidence lifecycle ledger allowed DELETE';
    END IF;

    INSERT INTO evidence (project_id, evidence_type, content_hash)
    VALUES (project_a, 'TEST_EVIDENCE', repeat('1', 64))
    RETURNING id INTO evidence_b;

    rejected := FALSE;
    BEGIN
        UPDATE evidence SET lifecycle_status = 'STALE' WHERE id = evidence_b;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'evidence lifecycle status changed without an event';
    END IF;

    INSERT INTO evidence (project_id, evidence_type, content_hash)
    VALUES (project_a, 'TEST_EVIDENCE', repeat('2', 64))
    RETURNING id INTO evidence_c;

    INSERT INTO evidence_lifecycle_events (
        evidence_id, sequence_no, event_type, from_status, to_status,
        reason, actor_type, transaction_id, event_hash
    ) VALUES (
        evidence_c, 1, 'MARKED_STALE', 'ACTIVE', 'STALE',
        'This event was not recorded in the current state transition transaction.',
        'ANONYMOUS', txid_current() - 1, repeat('3', 64)
    );

    rejected := FALSE;
    BEGIN
        UPDATE evidence SET lifecycle_status = 'STALE' WHERE id = evidence_c;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'evidence lifecycle status changed using an event from another transaction';
    END IF;
END;
$traceroot_assertions$;
