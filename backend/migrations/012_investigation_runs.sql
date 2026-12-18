-- TraceRoot AI V1.6: bounded investigation run events and immutable tool-step history.

ALTER TABLE investigation_events DROP CONSTRAINT IF EXISTS investigation_events_event_type_check;
ALTER TABLE investigation_events
  ADD CONSTRAINT investigation_events_event_type_check
  CHECK (event_type IN (
    'INVESTIGATION_CREATED',
    'STATUS_CHANGED',
    'HYPOTHESIS_CREATED',
    'HYPOTHESIS_STATUS_CHANGED',
    'EVIDENCE_ATTACHED',
    'EVIDENCE_INVALIDATED',
    'EVIDENCE_LIFECYCLE_CHANGED',
    'CONFLICT_OPENED',
    'CONFLICT_RESOLVED',
    'REVIEW_REQUESTED',
    'REVIEW_DECIDED',
    'INVESTIGATION_COMPLETED',
    'INVESTIGATION_INCONCLUSIVE',
    'INVESTIGATION_BLOCKED',
    'INVESTIGATION_RUN_STARTED',
    'INVESTIGATION_RUN_INCONCLUSIVE',
    'INVESTIGATION_RUN_BLOCKED',
    'TOOL_STEP_SUCCEEDED',
    'TOOL_STEP_SKIPPED',
    'TOOL_STEP_BLOCKED',
    'TOOL_STEP_FAILED',
    'TOOL_STEP_TIMED_OUT'
  ));

ALTER TABLE investigation_steps
  ADD COLUMN IF NOT EXISTS run_id UUID NOT NULL DEFAULT gen_random_uuid();

CREATE INDEX IF NOT EXISTS idx_investigation_steps_run
  ON investigation_steps(investigation_id, run_id, step_no);

CREATE OR REPLACE FUNCTION reject_investigation_step_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'investigation_steps is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_investigation_steps_no_update ON investigation_steps;
CREATE TRIGGER trg_investigation_steps_no_update
BEFORE UPDATE OR DELETE ON investigation_steps
FOR EACH ROW EXECUTE FUNCTION reject_investigation_step_mutation();

COMMENT ON TABLE investigation_steps IS
  'Append-only bounded tool execution records. Inputs and outputs are sanitized summaries, not raw connector payloads.';
COMMENT ON COLUMN investigation_steps.token_usage IS
  'Token accounting for a step. Deterministic V1.6 evidence collection records zero model tokens.';
