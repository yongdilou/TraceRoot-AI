-- TraceRoot AI V1.7: hypothesis test lifecycle and evidence adjudication records.

ALTER TABLE hypothesis_tests
  DROP CONSTRAINT IF EXISTS hypothesis_tests_performed_by_type_check;
ALTER TABLE hypothesis_tests
  ADD CONSTRAINT hypothesis_tests_performed_by_type_check
  CHECK (performed_by_type IN ('HUMAN','AGENT','SYSTEM','ANONYMOUS'));

ALTER TABLE hypothesis_tests
  ADD COLUMN IF NOT EXISTS result_note TEXT NOT NULL DEFAULT '';

ALTER TABLE hypothesis_test_evidence
  ADD COLUMN IF NOT EXISTS rationale TEXT NOT NULL DEFAULT '';

ALTER TABLE investigation_events
  DROP CONSTRAINT IF EXISTS investigation_events_event_type_check;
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
    'TOOL_STEP_TIMED_OUT',
    'HYPOTHESIS_TEST_CREATED',
    'HYPOTHESIS_TEST_RESULT_RECORDED',
    'HYPOTHESIS_TEST_EVIDENCE_ATTACHED'
  ));

CREATE INDEX IF NOT EXISTS idx_hypothesis_tests_project_hypothesis_created
  ON hypothesis_tests(project_id, hypothesis_id, created_at, test_key);

CREATE INDEX IF NOT EXISTS idx_hypothesis_test_evidence_test_created
  ON hypothesis_test_evidence(test_id, created_at);

CREATE OR REPLACE FUNCTION guard_hypothesis_test_result_update()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  IF NEW.id IS DISTINCT FROM OLD.id
     OR NEW.hypothesis_id IS DISTINCT FROM OLD.hypothesis_id
     OR NEW.project_id IS DISTINCT FROM OLD.project_id
     OR NEW.test_key IS DISTINCT FROM OLD.test_key
     OR NEW.test_kind IS DISTINCT FROM OLD.test_kind
     OR NEW.proposition IS DISTINCT FROM OLD.proposition
     OR NEW.expected_if_true IS DISTINCT FROM OLD.expected_if_true
     OR NEW.expected_if_false IS DISTINCT FROM OLD.expected_if_false
     OR NEW.method IS DISTINCT FROM OLD.method
     OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
    RAISE EXCEPTION 'hypothesis test definition is immutable';
  END IF;

  IF OLD.result_status <> 'NOT_RUN' THEN
    RAISE EXCEPTION 'hypothesis test result can only be recorded once';
  END IF;
  IF NEW.result_status NOT IN ('PASS','FAIL','INCONCLUSIVE','BLOCKED','STALE') THEN
    RAISE EXCEPTION 'invalid hypothesis test result transition';
  END IF;
  IF length(btrim(NEW.result_note)) < 10 OR length(NEW.result_note) > 2000 THEN
    RAISE EXCEPTION 'hypothesis test result note must contain 10 to 2000 characters';
  END IF;
  IF NEW.performed_by_type <> 'ANONYMOUS'
     OR NEW.performed_by <> ''
     OR NEW.performed_at IS NULL THEN
    RAISE EXCEPTION 'unverified test results must use ANONYMOUS actor metadata';
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_hypothesis_test_result_once ON hypothesis_tests;
CREATE TRIGGER trg_hypothesis_test_result_once
BEFORE UPDATE ON hypothesis_tests
FOR EACH ROW EXECUTE FUNCTION guard_hypothesis_test_result_update();


CREATE OR REPLACE FUNCTION reject_hypothesis_test_delete()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'hypothesis_tests is append-only; create a new test key for a rerun or correction';
END;
$$;

DROP TRIGGER IF EXISTS trg_hypothesis_test_no_delete ON hypothesis_tests;
CREATE TRIGGER trg_hypothesis_test_no_delete
BEFORE DELETE ON hypothesis_tests
FOR EACH ROW EXECUTE FUNCTION reject_hypothesis_test_delete();


CREATE OR REPLACE FUNCTION require_active_hypothesis_test_evidence()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  current_lifecycle_status TEXT;
BEGIN
  SELECT lifecycle_status INTO current_lifecycle_status
  FROM evidence
  WHERE id = NEW.evidence_id AND project_id = NEW.project_id
  FOR SHARE;

  IF NOT FOUND OR current_lifecycle_status <> 'ACTIVE' THEN
    RAISE EXCEPTION 'hypothesis test evidence must be ACTIVE and belong to the test project';
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_hypothesis_test_evidence_active_only ON hypothesis_test_evidence;
CREATE TRIGGER trg_hypothesis_test_evidence_active_only
BEFORE INSERT ON hypothesis_test_evidence
FOR EACH ROW EXECUTE FUNCTION require_active_hypothesis_test_evidence();

CREATE OR REPLACE FUNCTION reject_hypothesis_test_evidence_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'hypothesis_test_evidence is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_hypothesis_test_evidence_no_update ON hypothesis_test_evidence;
CREATE TRIGGER trg_hypothesis_test_evidence_no_update
BEFORE UPDATE OR DELETE ON hypothesis_test_evidence
FOR EACH ROW EXECUTE FUNCTION reject_hypothesis_test_evidence_mutation();

COMMENT ON TABLE hypothesis_tests IS
  'Discriminating test definitions and single-recorded outcomes. PASS/FAIL are test observations, not automatic hypothesis or business-truth decisions.';
COMMENT ON COLUMN hypothesis_tests.performed_by_type IS
  'ANONYMOUS means the result was recorded without a verified principal; it must not be interpreted as a verified human review.';
COMMENT ON COLUMN hypothesis_tests.result_note IS
  'Required bounded explanation for a recorded result. Corrections or reruns require a new test_key.';
COMMENT ON TABLE hypothesis_test_evidence IS
  'Append-only evidence links for test execution. Relations describe the test/evidence relationship and do not auto-promote hypothesis status.';
