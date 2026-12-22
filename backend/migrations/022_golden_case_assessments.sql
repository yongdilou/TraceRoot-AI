-- TraceRoot V5 Phase 1.2: append-only, actor-attributed case-check assessments.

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
    'GOLDEN_CASE_CHECK_ASSESSED'
  ));

ALTER TABLE investigation_events
  DROP CONSTRAINT IF EXISTS investigation_events_actor_type_check;
ALTER TABLE investigation_events
  ADD CONSTRAINT investigation_events_actor_type_check
  CHECK (actor_type IN (
    'HUMAN','AGENT','SYSTEM','CONNECTOR','ANONYMOUS','AUTHENTICATED_PRINCIPAL'
  ));

CREATE TABLE IF NOT EXISTS golden_case_check_assessments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL,
    project_id UUID NOT NULL,
    case_id TEXT NOT NULL CHECK (case_id ~ '^[a-z0-9][a-z0-9-]{2,79}$'),
    check_id TEXT NOT NULL CHECK (check_id ~ '^[a-z][a-z0-9_]{1,79}$'),
    revision_no INTEGER NOT NULL CHECK (revision_no > 0),
    supersedes_assessment_id UUID,
    status TEXT NOT NULL CHECK (status IN ('PASS','FAIL','UNKNOWN','BLOCKED')),
    rationale TEXT NOT NULL CHECK (length(btrim(rationale)) BETWEEN 10 AND 2000),
    actor_subject TEXT NOT NULL CHECK (length(actor_subject) BETWEEN 1 AND 256),
    request_id TEXT NOT NULL DEFAULT '' CHECK (length(request_id) <= 128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(investigation_id, case_id, check_id, revision_no),
    UNIQUE(id, project_id),
    UNIQUE(id, project_id, investigation_id, case_id, check_id),
    FOREIGN KEY (investigation_id, project_id)
      REFERENCES investigations(id, project_id),
    FOREIGN KEY (supersedes_assessment_id, project_id, investigation_id, case_id, check_id)
      REFERENCES golden_case_check_assessments(id, project_id, investigation_id, case_id, check_id),
    CHECK (
      (revision_no = 1 AND supersedes_assessment_id IS NULL) OR
      (revision_no > 1 AND supersedes_assessment_id IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_golden_case_assessments_latest
  ON golden_case_check_assessments(investigation_id, case_id, check_id, revision_no DESC);

CREATE TABLE IF NOT EXISTS golden_case_check_assessment_evidence (
    assessment_id UUID NOT NULL,
    project_id UUID NOT NULL,
    evidence_id UUID NOT NULL,
    relation_type TEXT NOT NULL CHECK (relation_type IN (
      'SUPPORTS','CONTRADICTS','QUALIFIES','CONTEXTUALIZES','DERIVED_FROM'
    )),
    rationale TEXT NOT NULL CHECK (length(btrim(rationale)) BETWEEN 10 AND 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (assessment_id, evidence_id),
    FOREIGN KEY (assessment_id, project_id)
      REFERENCES golden_case_check_assessments(id, project_id),
    FOREIGN KEY (evidence_id, project_id)
      REFERENCES evidence(id, project_id)
);

CREATE INDEX IF NOT EXISTS idx_golden_case_assessment_evidence_evidence
  ON golden_case_check_assessment_evidence(project_id, evidence_id);

CREATE OR REPLACE FUNCTION guard_golden_case_check_assessment_revision()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  latest_id UUID;
  latest_revision INTEGER;
BEGIN
  -- Serialize the revision stream with the investigation row. This also makes
  -- the first revision race-safe when two callers submit concurrently.
  PERFORM 1 FROM investigations
  WHERE id = NEW.investigation_id AND project_id = NEW.project_id
  FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'investigation/project scope does not exist';
  END IF;

  SELECT id, revision_no
    INTO latest_id, latest_revision
  FROM golden_case_check_assessments
  WHERE investigation_id = NEW.investigation_id
    AND case_id = NEW.case_id
    AND check_id = NEW.check_id
  ORDER BY revision_no DESC
  LIMIT 1;

  IF NOT FOUND THEN
    IF NEW.revision_no <> 1 OR NEW.supersedes_assessment_id IS NOT NULL THEN
      RAISE EXCEPTION 'first case-check assessment must start at revision 1';
    END IF;
  ELSE
    IF NEW.revision_no <> latest_revision + 1
       OR NEW.supersedes_assessment_id IS DISTINCT FROM latest_id THEN
      RAISE EXCEPTION 'case-check assessment must supersede the latest revision';
    END IF;
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_assessment_revision_guard ON golden_case_check_assessments;
CREATE TRIGGER trg_golden_case_assessment_revision_guard
BEFORE INSERT ON golden_case_check_assessments
FOR EACH ROW EXECUTE FUNCTION guard_golden_case_check_assessment_revision();

CREATE OR REPLACE FUNCTION reject_golden_case_assessment_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'golden-case assessment history is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_assessments_no_update ON golden_case_check_assessments;
CREATE TRIGGER trg_golden_case_assessments_no_update
BEFORE UPDATE OR DELETE ON golden_case_check_assessments
FOR EACH ROW EXECUTE FUNCTION reject_golden_case_assessment_mutation();

DROP TRIGGER IF EXISTS trg_golden_case_assessment_evidence_no_update ON golden_case_check_assessment_evidence;
CREATE TRIGGER trg_golden_case_assessment_evidence_no_update
BEFORE UPDATE OR DELETE ON golden_case_check_assessment_evidence
FOR EACH ROW EXECUTE FUNCTION reject_golden_case_assessment_mutation();

CREATE OR REPLACE FUNCTION require_active_golden_case_assessment_evidence()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  current_lifecycle_status TEXT;
BEGIN
  SELECT lifecycle_status
    INTO current_lifecycle_status
  FROM evidence
  WHERE id = NEW.evidence_id AND project_id = NEW.project_id
  FOR SHARE;

  IF NOT FOUND OR current_lifecycle_status <> 'ACTIVE' THEN
    RAISE EXCEPTION 'golden-case assessment evidence must be ACTIVE and belong to the same project';
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_assessment_evidence_active_only ON golden_case_check_assessment_evidence;
CREATE TRIGGER trg_golden_case_assessment_evidence_active_only
BEFORE INSERT ON golden_case_check_assessment_evidence
FOR EACH ROW EXECUTE FUNCTION require_active_golden_case_assessment_evidence();

COMMENT ON TABLE golden_case_check_assessments IS
  'Append-only, authenticated-principal assessments of a manifest check. Corrections create a new superseding revision; a PASS is a recorded assessment, not root-cause proof.';
COMMENT ON TABLE golden_case_check_assessment_evidence IS
  'Append-only project-scoped evidence references attached to one case-check assessment. Current evidence lifecycle is re-read when reports are built.';

CREATE OR REPLACE FUNCTION require_evidence_for_golden_case_assessment_status()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  IF NEW.status = 'PASS' AND NOT EXISTS (
    SELECT 1
    FROM golden_case_check_assessment_evidence
    WHERE assessment_id = NEW.id AND relation_type = 'SUPPORTS'
  ) THEN
    RAISE EXCEPTION 'PASS case-check assessment requires at least one SUPPORTS evidence link';
  END IF;
  IF NEW.status = 'FAIL' AND NOT EXISTS (
    SELECT 1
    FROM golden_case_check_assessment_evidence
    WHERE assessment_id = NEW.id
  ) THEN
    RAISE EXCEPTION 'FAIL case-check assessment requires at least one evidence link';
  END IF;
  RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_assessment_requires_evidence ON golden_case_check_assessments;
CREATE CONSTRAINT TRIGGER trg_golden_case_assessment_requires_evidence
AFTER INSERT ON golden_case_check_assessments
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION require_evidence_for_golden_case_assessment_status();
