-- Run after migration 017 in the disposable CI database.
DO $traceroot_evidence_derivation_assertions$
DECLARE
    project_key TEXT := 'taint-lineage-test-' || gen_random_uuid()::text;
    project_id UUID := gen_random_uuid();
    source_id UUID := gen_random_uuid();
    derived_id UUID := gen_random_uuid();
    downstream_id UUID := gen_random_uuid();
    labels JSONB;
BEGIN
    INSERT INTO projects(id, key, name)
    VALUES (project_id, project_key, 'Evidence taint lineage test');

    INSERT INTO evidence(id, project_id, evidence_type, content_hash, taint_labels)
    VALUES
        (source_id, project_id, 'TEST_SOURCE', repeat('a', 64), '["untrusted_source"]'::jsonb),
        (derived_id, project_id, 'DERIVED_SUMMARY', repeat('b', 64), '["model_generated"]'::jsonb),
        (downstream_id, project_id, 'DERIVED_REPORT', repeat('c', 64), '["rendered_artifact"]'::jsonb);

    INSERT INTO evidence_derivations(
        project_id, derived_evidence_id, parent_evidence_id,
        transformation_kind, transformation_version
    ) VALUES (project_id, derived_id, source_id, 'LLM_SUMMARY', 'v1');

    SELECT taint_labels INTO labels FROM evidence WHERE id = derived_id;
    IF NOT (labels @> '["untrusted_source","model_generated"]'::jsonb) THEN
        RAISE EXCEPTION 'derived evidence did not inherit parent taint: %', labels;
    END IF;

    INSERT INTO evidence_derivations(
        project_id, derived_evidence_id, parent_evidence_id,
        transformation_kind, transformation_version
    ) VALUES (project_id, downstream_id, derived_id, 'REPORT_RENDER', 'v1');

    SELECT taint_labels INTO labels FROM evidence WHERE id = downstream_id;
    IF NOT (labels @> '["untrusted_source","model_generated","rendered_artifact"]'::jsonb) THEN
        RAISE EXCEPTION 'transitive taint was not inherited: %', labels;
    END IF;

    -- A taint label discovered after derivation must flow to every descendant.
    UPDATE evidence
    SET taint_labels = taint_labels || '["late_discovered_taint"]'::jsonb
    WHERE id = source_id;

    SELECT taint_labels INTO labels FROM evidence WHERE id = downstream_id;
    IF NOT (labels @> '["late_discovered_taint"]'::jsonb) THEN
        RAISE EXCEPTION 'late taint addition did not propagate to descendants: %', labels;
    END IF;

    BEGIN
        UPDATE evidence SET taint_labels = '[]'::jsonb WHERE id = downstream_id;
        RAISE EXCEPTION 'expected evidence taint removal to be rejected';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'evidence taint labels are monotonic; labels cannot be removed' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        INSERT INTO evidence_derivations(
            project_id, derived_evidence_id, parent_evidence_id,
            transformation_kind, transformation_version
        ) VALUES (project_id, source_id, downstream_id, 'INVALID_CYCLE', 'v1');
        RAISE EXCEPTION 'expected evidence derivation cycle to be rejected';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'evidence derivation cycle is not allowed' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        UPDATE evidence_derivations
        SET description = 'attempted rewrite'
        WHERE derived_evidence_id = derived_id AND parent_evidence_id = source_id;
        RAISE EXCEPTION 'expected derivation update to be rejected';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'evidence derivations is append-only' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        DELETE FROM evidence_derivations
        WHERE derived_evidence_id = derived_id AND parent_evidence_id = source_id;
        RAISE EXCEPTION 'expected derivation delete to be rejected';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'evidence derivations is append-only' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        INSERT INTO evidence(id, project_id, evidence_type, content_hash, taint_labels)
        VALUES (gen_random_uuid(), project_id, 'TEST_INVALID_TAINT', repeat('d', 64),
                jsonb_build_array(repeat('x', 129)));
        RAISE EXCEPTION 'expected oversized taint label to be rejected';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;
END;
$traceroot_evidence_derivation_assertions$;
