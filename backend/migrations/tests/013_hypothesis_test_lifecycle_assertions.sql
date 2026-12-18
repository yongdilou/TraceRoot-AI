-- PostgreSQL integration assertions for migration 013.
-- Run after all migrations on a fresh PostgreSQL database.
DO $traceroot_hypothesis_test_assertions$
DECLARE
  v_project_id UUID;
  v_investigation_id UUID;
  v_hypothesis_id UUID;
  v_test_id UUID;
  v_evidence_id UUID;
  v_stale_evidence_id UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key, name)
  VALUES ('migration-013-test-project', 'Migration 013 Hypothesis Test')
  RETURNING id INTO v_project_id;

  INSERT INTO investigations (project_id, title, problem_statement)
  VALUES (v_project_id, 'Hypothesis test lifecycle', 'Validate one-time test result and evidence linkage.')
  RETURNING id INTO v_investigation_id;

  INSERT INTO hypotheses (investigation_id, project_id, statement)
  VALUES (v_investigation_id, v_project_id, 'A persisted query filter is omitted for an empty identifier list.')
  RETURNING id INTO v_hypothesis_id;

  INSERT INTO hypothesis_tests (
    hypothesis_id, project_id, test_key, test_kind, proposition,
    expected_if_true, expected_if_false, method, performed_by_type
  ) VALUES (
    v_hypothesis_id, v_project_id, 'query.empty-id.filter', 'STATIC_ANALYSIS',
    'Inspect the query builder branch for the empty identifier-list condition.',
    'The identifier predicate is not added.', 'The identifier predicate is still added.',
    '{"tool":"bounded-code-reader","commit_pinned":true}'::jsonb, 'ANONYMOUS'
  ) RETURNING id INTO v_test_id;

  IF NOT EXISTS (
    SELECT 1 FROM hypothesis_tests
    WHERE id = v_test_id AND result_status = 'NOT_RUN'
      AND performed_by_type = 'ANONYMOUS' AND performed_at IS NULL
  ) THEN
    RAISE EXCEPTION 'hypothesis test was not created in NOT_RUN state with anonymous actor metadata';
  END IF;

  UPDATE hypothesis_tests
  SET result_status = 'PASS',
      result_note = 'The inspected query builder branch skips the predicate.',
      performed_by_type = 'ANONYMOUS',
      performed_by = '',
      performed_at = now()
  WHERE id = v_test_id;

  IF NOT EXISTS (
    SELECT 1 FROM hypothesis_tests
    WHERE id = v_test_id AND result_status = 'PASS'
      AND length(result_note) >= 10 AND performed_at IS NOT NULL
  ) THEN
    RAISE EXCEPTION 'hypothesis test result was not recorded';
  END IF;

  rejected := FALSE;
  BEGIN
    UPDATE hypothesis_tests SET result_status = 'FAIL',
      result_note = 'Attempted to rewrite an already recorded result.',
      performed_at = now()
    WHERE id = v_test_id;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'hypothesis test result was allowed to be overwritten';
  END IF;


  rejected := FALSE;
  BEGIN
    DELETE FROM hypothesis_tests WHERE id = v_test_id;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'hypothesis_tests allowed DELETE';
  END IF;

  INSERT INTO evidence (project_id, evidence_type, content_hash, taint_labels)
  VALUES (v_project_id, 'GIT_BLOB', repeat('d', 64), '["untrusted_repository_source"]'::jsonb)
  RETURNING id INTO v_evidence_id;

  INSERT INTO hypothesis_test_evidence (
    test_id, evidence_id, project_id, relation_type, rationale
  ) VALUES (
    v_test_id, v_evidence_id, v_project_id, 'OBSERVED_DURING',
    'This immutable source snapshot was inspected while executing the test.'
  );

  IF NOT EXISTS (
    SELECT 1 FROM hypothesis_test_evidence
    WHERE test_id = v_test_id AND evidence_id = v_evidence_id
      AND relation_type = 'OBSERVED_DURING' AND rationale <> ''
  ) THEN
    RAISE EXCEPTION 'hypothesis test evidence was not attached';
  END IF;

  rejected := FALSE;
  BEGIN
    UPDATE hypothesis_test_evidence
    SET rationale = 'Attempted to rewrite a historical test evidence link.'
    WHERE test_id = v_test_id AND evidence_id = v_evidence_id;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'hypothesis_test_evidence allowed UPDATE';
  END IF;


  INSERT INTO evidence (project_id, evidence_type, content_hash, taint_labels, lifecycle_status)
  VALUES (v_project_id, 'GIT_BLOB', repeat('f', 64), '["untrusted_repository_source"]'::jsonb, 'STALE')
  RETURNING id INTO v_stale_evidence_id;

  rejected := FALSE;
  BEGIN
    INSERT INTO hypothesis_test_evidence (
      test_id, evidence_id, project_id, relation_type, rationale
    ) VALUES (
      v_test_id, v_stale_evidence_id, v_project_id, 'CONTEXTUALIZES',
      'A stale snapshot cannot be attached as current test evidence.'
    );
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'non-active evidence was accepted for a hypothesis test';
  END IF;

  INSERT INTO investigation_events (
    investigation_id, sequence_no, event_type, actor_type, actor_id, correlation_id, payload, event_hash
  ) VALUES (
    v_investigation_id, 1, 'HYPOTHESIS_TEST_RESULT_RECORDED', 'ANONYMOUS', '',
    v_test_id::text,
    '{"hypothesis_id":"' || v_hypothesis_id::text || '","test_id":"' || v_test_id::text || '","result_status":"PASS"}',
    repeat('e', 64)
  );

  IF NOT EXISTS (
    SELECT 1 FROM investigation_events
    WHERE investigation_id = v_investigation_id
      AND event_type = 'HYPOTHESIS_TEST_RESULT_RECORDED'
  ) THEN
    RAISE EXCEPTION 'hypothesis test event type was not accepted';
  END IF;
END;
$traceroot_hypothesis_test_assertions$;
