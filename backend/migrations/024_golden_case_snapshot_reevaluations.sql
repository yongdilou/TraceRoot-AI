-- TraceRoot V5 Phase 1.4: append-only historical snapshot re-evaluations.

ALTER TABLE investigation_events
  DROP CONSTRAINT IF EXISTS investigation_events_event_type_check;
ALTER TABLE investigation_events
  ADD CONSTRAINT investigation_events_event_type_check
  CHECK (event_type IN (
    'INVESTIGATION_CREATED','STATUS_CHANGED','HYPOTHESIS_CREATED','HYPOTHESIS_STATUS_CHANGED',
    'EVIDENCE_ATTACHED','EVIDENCE_INVALIDATED','EVIDENCE_LIFECYCLE_CHANGED',
    'CONFLICT_OPENED','CONFLICT_RESOLVED','REVIEW_REQUESTED','REVIEW_DECIDED',
    'INVESTIGATION_COMPLETED','INVESTIGATION_INCONCLUSIVE','INVESTIGATION_BLOCKED',
    'INVESTIGATION_RUN_STARTED','INVESTIGATION_RUN_INCONCLUSIVE','INVESTIGATION_RUN_BLOCKED',
    'TOOL_STEP_SUCCEEDED','TOOL_STEP_SKIPPED','TOOL_STEP_BLOCKED','TOOL_STEP_FAILED','TOOL_STEP_TIMED_OUT',
    'HYPOTHESIS_TEST_CREATED','HYPOTHESIS_TEST_RESULT_RECORDED','HYPOTHESIS_TEST_EVIDENCE_ATTACHED',
    'GOLDEN_CASE_CHECK_ASSESSED','GOLDEN_CASE_EVALUATION_SNAPSHOTTED',
    'GOLDEN_CASE_SNAPSHOT_REEVALUATED'
  ));

CREATE UNIQUE INDEX IF NOT EXISTS uq_golden_case_snapshots_id_investigation_project
  ON golden_case_evaluation_snapshots(id, investigation_id, project_id);

CREATE TABLE IF NOT EXISTS golden_case_evaluation_reevaluations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL,
    project_id UUID NOT NULL,
    snapshot_id UUID NOT NULL,
    source_snapshot_sha256 TEXT NOT NULL CHECK (source_snapshot_sha256 ~ '^[a-f0-9]{64}$'),
    manifest_sha256 TEXT NOT NULL CHECK (manifest_sha256 ~ '^[a-f0-9]{64}$'),
    evaluator_version TEXT NOT NULL CHECK (length(evaluator_version) BETWEEN 1 AND 80),
    evaluation_status TEXT NOT NULL CHECK (evaluation_status IN ('READY_FOR_HUMAN_REVIEW','INCONCLUSIVE','REJECTED')),
    result_sha256 TEXT NOT NULL CHECK (result_sha256 ~ '^[a-f0-9]{64}$'),
    evaluation_result TEXT NOT NULL CHECK (jsonb_typeof(evaluation_result::jsonb) = 'object'),
    reason TEXT NOT NULL CHECK (length(reason) BETWEEN 10 AND 2000),
    actor_subject TEXT NOT NULL CHECK (length(actor_subject) BETWEEN 1 AND 256),
    request_id TEXT NOT NULL DEFAULT '' CHECK (length(request_id) <= 128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (investigation_id, project_id)
      REFERENCES investigations(id, project_id),
    FOREIGN KEY (snapshot_id, investigation_id, project_id)
      REFERENCES golden_case_evaluation_snapshots(id, investigation_id, project_id)
);

CREATE INDEX IF NOT EXISTS idx_golden_case_reevaluations_snapshot_created
  ON golden_case_evaluation_reevaluations(investigation_id, snapshot_id, created_at DESC, id DESC);

CREATE OR REPLACE FUNCTION reject_golden_case_evaluation_reevaluation_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'golden-case evaluation re-evaluations are immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_evaluation_reevaluations_no_update ON golden_case_evaluation_reevaluations;
CREATE TRIGGER trg_golden_case_evaluation_reevaluations_no_update
BEFORE UPDATE OR DELETE ON golden_case_evaluation_reevaluations
FOR EACH ROW EXECUTE FUNCTION reject_golden_case_evaluation_reevaluation_mutation();

COMMENT ON TABLE golden_case_evaluation_reevaluations IS
  'Append-only results from re-running a version-pinned evaluator against the exact manifest and report captured in an immutable source snapshot. Results are hash-addressed and linked to the source snapshot and Investigation event ledger; hashes are not digital signatures or source-authenticity proofs.';
