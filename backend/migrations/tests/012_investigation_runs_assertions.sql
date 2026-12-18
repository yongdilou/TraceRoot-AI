-- PostgreSQL integration assertions for migration 012.
-- Run after all migrations on a fresh PostgreSQL database.
DO $traceroot_investigation_run_assertions$
DECLARE
  v_project_id UUID;
  v_run_id UUID;
  step_id UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key, name)
  VALUES ('migration-012-run-test', 'Migration 012 Run Test')
  RETURNING id INTO v_project_id;

  INSERT INTO investigations (project_id, title, problem_statement)
  VALUES (v_project_id, 'Bounded run test', 'Verify append-only tool execution records.')
  RETURNING id INTO v_run_id;

  INSERT INTO investigation_steps (
    investigation_id, step_no, tool_name, purpose, input_summary, output_summary, status, duration_ms
  ) VALUES (
    v_run_id, 1, 'LOG_SEARCH', 'Collect bounded log evidence.',
    '{"index":"app-logs","window":"explicit"}',
    '{"returned":1,"evidence_ids":[]}',
    'SUCCEEDED', 17
  ) RETURNING id INTO step_id;

  INSERT INTO investigation_events (
    investigation_id, sequence_no, event_type, actor_type, actor_id,
    request_id, correlation_id, payload, event_hash
  ) VALUES (
    v_run_id, 1, 'TOOL_STEP_SUCCEEDED', 'SYSTEM', 'bounded-orchestrator',
    '', v_run_id::text,
    '{"step_id":"' || step_id::text || '","tool_name":"LOG_SEARCH","status":"SUCCEEDED"}',
    repeat('a', 64)
  );

  IF NOT EXISTS (
    SELECT 1 FROM investigation_steps
    WHERE id = step_id AND step_no = 1 AND status = 'SUCCEEDED' AND run_id IS NOT NULL
  ) THEN
    RAISE EXCEPTION 'investigation step was not persisted';
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM investigation_events
    WHERE investigation_id = v_run_id AND event_type = 'TOOL_STEP_SUCCEEDED'
  ) THEN
    RAISE EXCEPTION 'tool-step event type was not accepted';
  END IF;

  rejected := FALSE;
  BEGIN
    UPDATE investigation_steps SET status = 'FAILED' WHERE id = step_id;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'investigation_steps allowed UPDATE';
  END IF;

  rejected := FALSE;
  BEGIN
    DELETE FROM investigation_steps WHERE id = step_id;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'investigation_steps allowed DELETE';
  END IF;
END;
$traceroot_investigation_run_assertions$;
