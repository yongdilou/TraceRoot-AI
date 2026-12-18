-- PostgreSQL integration assertions for migration 010.
-- Run after all migrations on a fresh PostgreSQL database.
DO $traceroot_assertions$
DECLARE
    project_a UUID;
    project_b UUID;
    claim_a UUID;
    claim_b UUID;
    claim_foreign UUID;
    evidence_a UUID;
    conflict_a UUID;
    rejected BOOLEAN;
BEGIN
    INSERT INTO projects (key, name)
    VALUES ('migration-010-test-a', 'Migration 010 Test A')
    RETURNING id INTO project_a;

    INSERT INTO projects (key, name)
    VALUES ('migration-010-test-b', 'Migration 010 Test B')
    RETURNING id INTO project_b;

    INSERT INTO claims (project_id, claim_key, claim_type, statement)
    VALUES (project_a, 'invoice.amount.as_is', 'AS_IS_BEHAVIOR', 'The invoice UI renders the persisted total.')
    RETURNING id INTO claim_a;

    INSERT INTO claims (project_id, claim_key, claim_type, statement)
    VALUES (project_a, 'invoice.amount.expected', 'BUSINESS_RULE', 'The invoice total must equal the sum of invoice lines.')
    RETURNING id INTO claim_b;

    INSERT INTO claims (project_id, claim_key, claim_type, statement)
    VALUES (project_b, 'other.project.claim', 'UNKNOWN', 'A claim in another project.')
    RETURNING id INTO claim_foreign;

    INSERT INTO evidence (project_id, evidence_type, content_hash)
    VALUES (project_a, 'TEST_EVIDENCE', repeat('a', 64))
    RETURNING id INTO evidence_a;

    INSERT INTO claim_evidence (
        claim_id, evidence_id, project_id, relation_type, rationale
    ) VALUES (
        claim_a, evidence_a, project_a, 'SUPPORTS', 'Evidence is scoped to the same project.'
    );

    INSERT INTO claim_events (
        claim_id, sequence_no, event_type, actor_type, actor_id, payload, event_hash
    ) VALUES (
        claim_a, 1, 'CLAIM_CREATED', 'ANONYMOUS', '',
        '{"epistemic_status":"UNKNOWN","approval_status":"DRAFT","validation_status":"NOT_TESTED"}',
        repeat('b', 64)
    );

    INSERT INTO conflicts (
        project_id, conflict_type, left_claim_id, right_claim_id, description
    ) VALUES (
        project_a, 'CLAIM_CONTRADICTION', claim_a, claim_b,
        'The observed implementation and expected business rule differ.'
    ) RETURNING id INTO conflict_a;

    IF NOT EXISTS (
        SELECT 1 FROM claims
        WHERE id = claim_a AND epistemic_status = 'UNKNOWN'
          AND approval_status = 'DRAFT' AND validation_status = 'NOT_TESTED'
    ) THEN
        RAISE EXCEPTION 'new claim did not preserve independent initial states';
    END IF;

    rejected := FALSE;
    BEGIN
        INSERT INTO claim_evidence (
            claim_id, evidence_id, project_id, relation_type
        ) VALUES (
            claim_foreign, evidence_a, project_b, 'SUPPORTS'
        );
    EXCEPTION WHEN foreign_key_violation THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'cross-project claim/evidence relation was accepted';
    END IF;

    rejected := FALSE;
    BEGIN
        INSERT INTO conflicts (
            project_id, conflict_type, left_claim_id, right_claim_id, description
        ) VALUES (
            project_a, 'CLAIM_CONTRADICTION', claim_a, claim_foreign,
            'This conflict attempts to cross a project boundary.'
        );
    EXCEPTION WHEN foreign_key_violation THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'cross-project conflict was accepted';
    END IF;

    rejected := FALSE;
    BEGIN
        UPDATE claim_events SET actor_id = 'rewritten' WHERE claim_id = claim_a;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'claim event ledger allowed UPDATE';
    END IF;

    rejected := FALSE;
    BEGIN
        DELETE FROM claim_evidence WHERE claim_id = claim_a AND evidence_id = evidence_a;
    EXCEPTION WHEN raise_exception THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'claim evidence relation allowed DELETE';
    END IF;

    IF conflict_a IS NULL THEN
        RAISE EXCEPTION 'same-project conflict was not created';
    END IF;

    UPDATE claims SET epistemic_status = 'EVIDENCE_SUPPORTED' WHERE id = claim_a;
    UPDATE claims SET epistemic_status = 'UNKNOWN' WHERE id = claim_a;

    INSERT INTO claim_events (
        claim_id, sequence_no, event_type, actor_type, actor_id,
        payload, occurred_at, request_id, previous_event_hash, event_hash
    ) VALUES (
        claim_a, 2, 'EVIDENCE_LIFECYCLE_CHANGED', 'ANONYMOUS', '',
        '{"previous_epistemic_status":"EVIDENCE_SUPPORTED","epistemic_status":"UNKNOWN"}',
        now(), 'migration-010-test', repeat('b', 64), repeat('c', 64)
    );

    IF NOT EXISTS (
        SELECT 1 FROM claim_events
        WHERE claim_id = claim_a AND sequence_no = 2
          AND event_type = 'EVIDENCE_LIFECYCLE_CHANGED'
    ) THEN
        RAISE EXCEPTION 'Claim evidence lifecycle event type was not accepted';
    END IF;
END;
$traceroot_assertions$;
