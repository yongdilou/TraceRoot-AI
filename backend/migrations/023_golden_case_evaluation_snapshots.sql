-- TraceRoot V5 Phase 1.4: immutable, reproducible golden-case evaluation snapshots.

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
    'GOLDEN_CASE_CHECK_ASSESSED','GOLDEN_CASE_EVALUATION_SNAPSHOTTED'
  ));

CREATE TABLE IF NOT EXISTS golden_case_evaluation_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL,
    project_id UUID NOT NULL,
    case_id TEXT NOT NULL CHECK (case_id ~ '^[a-z0-9][a-z0-9-]{2,79}$'),
    schema_version TEXT NOT NULL CHECK (length(schema_version) BETWEEN 1 AND 80),
    manifest_version TEXT NOT NULL CHECK (length(manifest_version) BETWEEN 1 AND 80),
    manifest_sha256 TEXT NOT NULL CHECK (manifest_sha256 ~ '^[a-f0-9]{64}$'),
    evaluator_version TEXT NOT NULL CHECK (length(evaluator_version) BETWEEN 1 AND 80),
    input_sha256 TEXT NOT NULL CHECK (input_sha256 ~ '^[a-f0-9]{64}$'),
    snapshot_sha256 TEXT NOT NULL CHECK (snapshot_sha256 ~ '^[a-f0-9]{64}
    assessment_revisions JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(assessment_revisions) = 'array'),
    evidence_fingerprints JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(evidence_fingerprints) = 'array'),
    actor_subject TEXT NOT NULL CHECK (length(actor_subject) BETWEEN 1 AND 256),
    request_id TEXT NOT NULL DEFAULT '' CHECK (length(request_id) <= 128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (investigation_id, project_id)
      REFERENCES investigations(id, project_id)
);

CREATE INDEX IF NOT EXISTS idx_golden_case_snapshots_investigation_case_created
  ON golden_case_evaluation_snapshots(investigation_id, case_id, created_at DESC, id DESC);

CREATE OR REPLACE FUNCTION reject_golden_case_evaluation_snapshot_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'golden-case evaluation snapshots are immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_evaluation_snapshots_no_update ON golden_case_evaluation_snapshots;
CREATE TRIGGER trg_golden_case_evaluation_snapshots_no_update
BEFORE UPDATE OR DELETE ON golden_case_evaluation_snapshots
FOR EACH ROW EXECUTE FUNCTION reject_golden_case_evaluation_snapshot_mutation();

COMMENT ON TABLE golden_case_evaluation_snapshots IS
  'Immutable, hash-addressed record of one server-derived golden-case evaluation, including the manifest, evaluator identity, input material, evidence fingerprints and assessment revision references. Hashes provide tamper-evident integrity metadata, not a digital signature or source-authenticity proof.';
),
    evaluation_status TEXT NOT NULL CHECK (evaluation_status IN ('READY_FOR_HUMAN_REVIEW','INCONCLUSIVE','REJECTED')),
    -- TEXT preserves the exact bytes covered by input_sha256/snapshot_sha256;
    -- JSONB would normalize key order/whitespace and invalidate those digests.
    input_snapshot TEXT NOT NULL CHECK (jsonb_typeof(input_snapshot::jsonb) = 'object'),
    evaluation_snapshot TEXT NOT NULL CHECK (jsonb_typeof(evaluation_snapshot::jsonb) = 'object'),
    assessment_revisions JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(assessment_revisions) = 'array'),
    evidence_fingerprints JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(evidence_fingerprints) = 'array'),
    actor_subject TEXT NOT NULL CHECK (length(actor_subject) BETWEEN 1 AND 256),
    request_id TEXT NOT NULL DEFAULT '' CHECK (length(request_id) <= 128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (investigation_id, project_id)
      REFERENCES investigations(id, project_id)
);

CREATE INDEX IF NOT EXISTS idx_golden_case_snapshots_investigation_case_created
  ON golden_case_evaluation_snapshots(investigation_id, case_id, created_at DESC, id DESC);

CREATE OR REPLACE FUNCTION reject_golden_case_evaluation_snapshot_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'golden-case evaluation snapshots are immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_evaluation_snapshots_no_update ON golden_case_evaluation_snapshots;
CREATE TRIGGER trg_golden_case_evaluation_snapshots_no_update
BEFORE UPDATE OR DELETE ON golden_case_evaluation_snapshots
FOR EACH ROW EXECUTE FUNCTION reject_golden_case_evaluation_snapshot_mutation();

COMMENT ON TABLE golden_case_evaluation_snapshots IS
  'Immutable, hash-addressed record of one server-derived golden-case evaluation, including the manifest, evaluator identity, input material, evidence fingerprints and assessment revision references. Hashes provide tamper-evident integrity metadata, not a digital signature or source-authenticity proof.';
