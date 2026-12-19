-- TraceRoot AI V1.5: append-only Claim revision lineage.
-- A correction creates a successor row. The previous version is never overwritten.

CREATE UNIQUE INDEX IF NOT EXISTS idx_claims_id_project_key_unique
  ON claims(id, project_id, claim_key);

DO $claim_revision_constraints$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_claims_supersedes_same_project_key') THEN
    ALTER TABLE claims
      ADD CONSTRAINT fk_claims_supersedes_same_project_key
      FOREIGN KEY (supersedes_claim_id, project_id, claim_key)
      REFERENCES claims(id, project_id, claim_key);
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ck_claim_revision_lineage') THEN
    ALTER TABLE claims
      ADD CONSTRAINT ck_claim_revision_lineage
      CHECK (
        (revision = 1 AND supersedes_claim_id IS NULL)
        OR (revision > 1 AND supersedes_claim_id IS NOT NULL)
      );
  END IF;
END;
$claim_revision_constraints$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_claims_one_successor_revision
  ON claims(supersedes_claim_id)
  WHERE supersedes_claim_id IS NOT NULL;

CREATE OR REPLACE FUNCTION validate_claim_revision_insert()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  parent_revision INTEGER;
  parent_project UUID;
  parent_key TEXT;
  parent_status TEXT;
BEGIN
  IF NEW.supersedes_claim_id IS NULL THEN
    IF NEW.revision <> 1 THEN
      RAISE EXCEPTION 'a root Claim must start at revision 1';
    END IF;
    RETURN NEW;
  END IF;

  SELECT revision, project_id, claim_key, epistemic_status
    INTO parent_revision, parent_project, parent_key, parent_status
  FROM claims
  WHERE id = NEW.supersedes_claim_id
  FOR UPDATE;

  IF NOT FOUND THEN
    RAISE EXCEPTION 'superseded Claim does not exist';
  END IF;
  IF NEW.project_id <> parent_project OR NEW.claim_key <> parent_key THEN
    RAISE EXCEPTION 'Claim revisions must retain project and key';
  END IF;
  IF NEW.revision <> parent_revision + 1 THEN
    RAISE EXCEPTION 'Claim revision must increment by exactly one';
  END IF;
  IF parent_status <> 'SUPERSEDED' THEN
    RAISE EXCEPTION 'parent Claim must be SUPERSEDED before successor insertion';
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_validate_claim_revision_insert ON claims;
CREATE TRIGGER trg_validate_claim_revision_insert
BEFORE INSERT ON claims
FOR EACH ROW EXECUTE FUNCTION validate_claim_revision_insert();

CREATE OR REPLACE FUNCTION assert_superseded_claim_has_successor()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  IF NEW.epistemic_status = 'SUPERSEDED'
     AND OLD.epistemic_status IS DISTINCT FROM NEW.epistemic_status
     AND NOT EXISTS (
       SELECT 1 FROM claims successor
       WHERE successor.supersedes_claim_id = NEW.id
         AND successor.project_id = NEW.project_id
         AND successor.claim_key = NEW.claim_key
         AND successor.revision = NEW.revision + 1
     ) THEN
    RAISE EXCEPTION 'a Claim cannot be SUPERSEDED without a successor revision';
  END IF;
  RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS trg_claim_requires_successor_when_superseded ON claims;
CREATE CONSTRAINT TRIGGER trg_claim_requires_successor_when_superseded
AFTER UPDATE OF epistemic_status ON claims
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION assert_superseded_claim_has_successor();

ALTER TABLE claim_events DROP CONSTRAINT IF EXISTS claim_events_event_type_check;
ALTER TABLE claim_events
  ADD CONSTRAINT claim_events_event_type_check
  CHECK (event_type IN (
    'CLAIM_CREATED',
    'CLAIM_EVIDENCE_ATTACHED',
    'EPISTEMIC_STATUS_CHANGED',
    'CONFLICT_OPENED',
    'EVIDENCE_LIFECYCLE_CHANGED',
    'CLAIM_SUPERSEDED',
    'CLAIM_REVISION_CREATED'
  ));

COMMENT ON COLUMN claims.supersedes_claim_id IS
  'The immediate prior revision in the same project and Claim key. Revisions are append-only successors.';
COMMENT ON INDEX idx_claims_one_successor_revision IS
  'Prevents branching Claim revision histories; each revision may have at most one successor.';
