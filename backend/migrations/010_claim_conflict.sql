-- TraceRoot AI V1.4: project-scoped Claim relations and immutable claim history.

CREATE UNIQUE INDEX IF NOT EXISTS idx_claims_id_project_unique
  ON claims(id, project_id);

ALTER TABLE claim_evidence
  ADD COLUMN IF NOT EXISTS project_id UUID;

UPDATE claim_evidence ce
SET project_id = c.project_id
FROM claims c
WHERE ce.claim_id = c.id AND ce.project_id IS NULL;

ALTER TABLE claim_evidence
  ALTER COLUMN project_id SET NOT NULL;

DO $traceroot_claim_migration$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_claim_evidence_claim_project') THEN
    ALTER TABLE claim_evidence
      ADD CONSTRAINT fk_claim_evidence_claim_project
      FOREIGN KEY (claim_id, project_id) REFERENCES claims(id, project_id);
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_claim_evidence_evidence_project') THEN
    ALTER TABLE claim_evidence
      ADD CONSTRAINT fk_claim_evidence_evidence_project
      FOREIGN KEY (evidence_id, project_id) REFERENCES evidence(id, project_id);
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_conflicts_left_claim_project') THEN
    ALTER TABLE conflicts
      ADD CONSTRAINT fk_conflicts_left_claim_project
      FOREIGN KEY (left_claim_id, project_id) REFERENCES claims(id, project_id);
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_conflicts_right_claim_project') THEN
    ALTER TABLE conflicts
      ADD CONSTRAINT fk_conflicts_right_claim_project
      FOREIGN KEY (right_claim_id, project_id) REFERENCES claims(id, project_id);
  END IF;
END;
$traceroot_claim_migration$;

CREATE INDEX IF NOT EXISTS idx_claim_evidence_project_claim_created
  ON claim_evidence(project_id, claim_id, created_at);
CREATE INDEX IF NOT EXISTS idx_conflicts_project_status_created
  ON conflicts(project_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS claim_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    claim_id UUID NOT NULL REFERENCES claims(id),
    sequence_no BIGINT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN (
      'CLAIM_CREATED','CLAIM_EVIDENCE_ATTACHED','EPISTEMIC_STATUS_CHANGED','CONFLICT_OPENED','EVIDENCE_LIFECYCLE_CHANGED'
    )),
    actor_type TEXT NOT NULL CHECK (actor_type IN ('HUMAN','AGENT','SYSTEM','CONNECTOR','ANONYMOUS')),
    actor_id TEXT NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    request_id TEXT NOT NULL DEFAULT '',
    previous_event_hash TEXT,
    event_hash TEXT NOT NULL,
    UNIQUE(claim_id, sequence_no),
    CHECK (event_hash ~ '^[0-9a-f]{64}$'),
    CHECK (previous_event_hash IS NULL OR previous_event_hash ~ '^[0-9a-f]{64}$')
);

CREATE INDEX IF NOT EXISTS idx_claim_events_timeline
  ON claim_events(claim_id, sequence_no);

COMMENT ON TABLE claim_events IS
  'Append-only Claim event ledger. Event hashes form a per-claim tamper-evident chain and are not digital signatures.';
COMMENT ON TABLE claim_evidence IS
  'Append-only, project-scoped links from evidence to claims. A relation is an assessment, not proof of business truth.';
COMMENT ON TABLE conflicts IS
  'Project-scoped unresolved or reviewed conflicts between claims. Opening a conflict does not resolve or approve either claim.';

CREATE OR REPLACE FUNCTION reject_claim_history_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'claim history is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_claim_events_no_update ON claim_events;
CREATE TRIGGER trg_claim_events_no_update
BEFORE UPDATE OR DELETE ON claim_events
FOR EACH ROW EXECUTE FUNCTION reject_claim_history_mutation();

DROP TRIGGER IF EXISTS trg_claim_evidence_no_update ON claim_evidence;
CREATE TRIGGER trg_claim_evidence_no_update
BEFORE UPDATE OR DELETE ON claim_evidence
FOR EACH ROW EXECUTE FUNCTION reject_claim_history_mutation();
