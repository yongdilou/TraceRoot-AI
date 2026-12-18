-- TraceRoot AI V1.1: append-only investigation event ledger and hypothesis evidence links.
-- This migration is additive: it does not change existing endpoint behavior.

CREATE TABLE IF NOT EXISTS investigation_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL REFERENCES investigations(id),
    sequence_no BIGINT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN (
      'INVESTIGATION_CREATED',
      'STATUS_CHANGED',
      'HYPOTHESIS_CREATED',
      'HYPOTHESIS_STATUS_CHANGED',
      'EVIDENCE_ATTACHED',
      'EVIDENCE_INVALIDATED',
      'CONFLICT_OPENED',
      'CONFLICT_RESOLVED',
      'REVIEW_REQUESTED',
      'REVIEW_DECIDED',
      'INVESTIGATION_COMPLETED',
      'INVESTIGATION_INCONCLUSIVE',
      'INVESTIGATION_BLOCKED'
    )),
    actor_type TEXT NOT NULL CHECK (actor_type IN ('HUMAN','AGENT','SYSTEM','CONNECTOR')),
    actor_id TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    request_id TEXT NOT NULL DEFAULT '',
    correlation_id TEXT NOT NULL DEFAULT '',
    payload TEXT NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(payload::jsonb) = 'object'),
    previous_event_hash TEXT,
    event_hash TEXT NOT NULL,
    UNIQUE(investigation_id, sequence_no),
    CHECK (event_hash ~ '^[0-9a-f]{64}$'),
    CHECK (previous_event_hash IS NULL OR previous_event_hash ~ '^[0-9a-f]{64}$')
);
CREATE INDEX IF NOT EXISTS idx_investigation_events_timeline
  ON investigation_events(investigation_id, sequence_no);
CREATE INDEX IF NOT EXISTS idx_investigation_events_type_time
  ON investigation_events(event_type, occurred_at DESC);

-- Carry the project key into hypothesis rows so relationship tables can enforce
-- tenant boundaries with composite foreign keys, not only application checks.
CREATE UNIQUE INDEX IF NOT EXISTS idx_investigations_id_project_unique
  ON investigations(id, project_id);

ALTER TABLE hypotheses ADD COLUMN IF NOT EXISTS project_id UUID;
UPDATE hypotheses h
SET project_id = i.project_id
FROM investigations i
WHERE h.investigation_id = i.id AND h.project_id IS NULL;
ALTER TABLE hypotheses ALTER COLUMN project_id SET NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_hypotheses_id_project_unique
  ON hypotheses(id, project_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_evidence_id_project_unique
  ON evidence(id, project_id);

DO $traceroot_migration$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_hypotheses_investigation_project') THEN
    ALTER TABLE hypotheses
      ADD CONSTRAINT fk_hypotheses_investigation_project
      FOREIGN KEY (investigation_id, project_id) REFERENCES investigations(id, project_id);
  END IF;
END;
$traceroot_migration$;

CREATE TABLE IF NOT EXISTS hypothesis_evidence (
    hypothesis_id UUID NOT NULL,
    evidence_id UUID NOT NULL,
    project_id UUID NOT NULL REFERENCES projects(id),
    relation_type TEXT NOT NULL CHECK (relation_type IN (
      'SUPPORTS','CONTRADICTS','QUALIFIES','CONTEXTUALIZES','DERIVED_FROM'
    )),
    rationale TEXT NOT NULL DEFAULT '',
    assessed_by_type TEXT NOT NULL CHECK (assessed_by_type IN ('HUMAN','AGENT','SYSTEM')),
    assessed_by TEXT NOT NULL DEFAULT '',
    assessment_version TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(hypothesis_id, evidence_id, relation_type),
    FOREIGN KEY (hypothesis_id, project_id) REFERENCES hypotheses(id, project_id),
    FOREIGN KEY (evidence_id, project_id) REFERENCES evidence(id, project_id)
);
CREATE INDEX IF NOT EXISTS idx_hypothesis_evidence_evidence
  ON hypothesis_evidence(evidence_id);

CREATE TABLE IF NOT EXISTS hypothesis_tests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hypothesis_id UUID NOT NULL,
    project_id UUID NOT NULL REFERENCES projects(id),
    test_key TEXT NOT NULL,
    test_kind TEXT NOT NULL CHECK (test_kind IN (
      'LOG_QUERY','TRACE_CORRELATION','SOURCE_INSPECTION','STATIC_ANALYSIS',
      'DEPLOYMENT_CHECK','REPRODUCTION','HUMAN_REVIEW','OTHER'
    )),
    proposition TEXT NOT NULL,
    expected_if_true TEXT NOT NULL DEFAULT '',
    expected_if_false TEXT NOT NULL DEFAULT '',
    result_status TEXT NOT NULL DEFAULT 'NOT_RUN' CHECK (result_status IN (
      'NOT_RUN','PASS','FAIL','INCONCLUSIVE','BLOCKED','STALE'
    )),
    method JSONB NOT NULL DEFAULT '{}'::jsonb,
    performed_by_type TEXT NOT NULL CHECK (performed_by_type IN ('HUMAN','AGENT','SYSTEM')),
    performed_by TEXT NOT NULL DEFAULT '',
    performed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(hypothesis_id, test_key),
    UNIQUE(id, project_id),
    FOREIGN KEY (hypothesis_id, project_id) REFERENCES hypotheses(id, project_id)
);
CREATE INDEX IF NOT EXISTS idx_hypothesis_tests_status
  ON hypothesis_tests(hypothesis_id, result_status);

CREATE TABLE IF NOT EXISTS hypothesis_test_evidence (
    test_id UUID NOT NULL,
    evidence_id UUID NOT NULL,
    project_id UUID NOT NULL REFERENCES projects(id),
    relation_type TEXT NOT NULL DEFAULT 'OBSERVED_DURING'
      CHECK (relation_type IN ('SUPPORTS','CONTRADICTS','CONTEXTUALIZES','OBSERVED_DURING')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(test_id, evidence_id, relation_type),
    FOREIGN KEY (test_id, project_id) REFERENCES hypothesis_tests(id, project_id),
    FOREIGN KEY (evidence_id, project_id) REFERENCES evidence(id, project_id)
);
CREATE INDEX IF NOT EXISTS idx_hypothesis_test_evidence_evidence
  ON hypothesis_test_evidence(evidence_id);

-- One logical stream per investigation. Sequence allocation and append must occur
-- in one transaction while locking the parent investigation row.
COMMENT ON TABLE investigation_events IS
  'Append-only domain event ledger. Application must serialize per-investigation appends and verify hash chains.';
COMMENT ON COLUMN investigation_events.event_hash IS
  'SHA-256 over canonical event envelope including previous_event_hash; not a database-generated signature.';
COMMENT ON TABLE hypothesis_evidence IS
  'Explicit evidence-to-hypothesis relations. Relation rows are assessments, not proof of truth.';
COMMENT ON TABLE hypothesis_tests IS
  'Falsification and discriminating checks with explicit inconclusive/blocked states.';


-- Prevent ordinary application credentials from rewriting or deleting audit history.
CREATE OR REPLACE FUNCTION reject_investigation_event_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'investigation_events is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_investigation_events_no_update ON investigation_events;
CREATE TRIGGER trg_investigation_events_no_update
BEFORE UPDATE OR DELETE ON investigation_events
FOR EACH ROW EXECUTE FUNCTION reject_investigation_event_mutation();
