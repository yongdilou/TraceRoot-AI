-- TraceRoot AI V1.9: governed negative knowledge and evidence dependency provenance.
-- Existing negative_knowledge rows remain readable but are marked LEGACY_UNAUDITED until an event exists.

ALTER TABLE negative_knowledge
  ADD COLUMN IF NOT EXISTS statement TEXT NOT NULL DEFAULT '';

ALTER TABLE negative_knowledge
  ADD CONSTRAINT negative_knowledge_statement_length_check
  CHECK (statement = '' OR length(statement) BETWEEN 10 AND 4000);

ALTER TABLE negative_knowledge
  ADD CONSTRAINT negative_knowledge_scope_object_check
  CHECK (jsonb_typeof(scope) = 'object');

ALTER TABLE negative_knowledge
  ADD CONSTRAINT negative_knowledge_conditions_object_check
  CHECK (jsonb_typeof(conditions) = 'object');

ALTER TABLE negative_knowledge
  ADD CONSTRAINT negative_knowledge_evidence_ids_array_check
  CHECK (jsonb_typeof(evidence_ids) = 'array');

ALTER TABLE negative_knowledge
  ADD CONSTRAINT negative_knowledge_invalidation_conditions_array_check
  CHECK (jsonb_typeof(invalidation_conditions) = 'array');

CREATE UNIQUE INDEX IF NOT EXISTS idx_negative_knowledge_id_project_unique
  ON negative_knowledge(id, project_id);

CREATE TABLE IF NOT EXISTS negative_knowledge_evidence (
    negative_knowledge_id UUID NOT NULL,
    project_id UUID NOT NULL REFERENCES projects(id),
    evidence_id UUID NOT NULL,
    relation_type TEXT NOT NULL DEFAULT 'SUPPORTS'
      CHECK (relation_type IN ('SUPPORTS','CONTEXTUALIZES')),
    rationale TEXT NOT NULL CHECK (length(btrim(rationale)) BETWEEN 10 AND 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (negative_knowledge_id,evidence_id,relation_type),
    FOREIGN KEY (negative_knowledge_id,project_id)
      REFERENCES negative_knowledge(id,project_id),
    FOREIGN KEY (evidence_id,project_id)
      REFERENCES evidence(id,project_id)
);

CREATE INDEX IF NOT EXISTS idx_negative_knowledge_evidence_project_record
  ON negative_knowledge_evidence(project_id,negative_knowledge_id,created_at);
CREATE INDEX IF NOT EXISTS idx_negative_knowledge_project_created
  ON negative_knowledge(project_id,created_at DESC);
CREATE INDEX IF NOT EXISTS idx_claim_evidence_project_relation
  ON claim_evidence(project_id,relation_type,claim_id,evidence_id);
CREATE INDEX IF NOT EXISTS idx_hypothesis_evidence_project_relation
  ON hypothesis_evidence(project_id,relation_type,hypothesis_id,evidence_id);
CREATE INDEX IF NOT EXISTS idx_hypothesis_test_evidence_project_relation
  ON hypothesis_test_evidence(project_id,relation_type,test_id,evidence_id);

CREATE TABLE IF NOT EXISTS negative_knowledge_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    negative_knowledge_id UUID NOT NULL,
    project_id UUID NOT NULL REFERENCES projects(id),
    sequence_no BIGINT NOT NULL CHECK (sequence_no > 0),
    event_type TEXT NOT NULL CHECK (event_type IN ('CREATED','INVALIDATED')),
    actor_type TEXT NOT NULL DEFAULT 'ANONYMOUS' CHECK (actor_type = 'ANONYMOUS'),
    actor_id TEXT NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    request_id TEXT NOT NULL DEFAULT '',
    previous_event_hash TEXT,
    event_hash TEXT NOT NULL CHECK (event_hash ~ '^[0-9a-f]{64}$'),
    UNIQUE (negative_knowledge_id,sequence_no),
    FOREIGN KEY (negative_knowledge_id,project_id)
      REFERENCES negative_knowledge(id,project_id),
    CHECK (previous_event_hash IS NULL OR previous_event_hash ~ '^[0-9a-f]{64}$')
);

CREATE INDEX IF NOT EXISTS idx_negative_knowledge_events_timeline
  ON negative_knowledge_events(negative_knowledge_id,sequence_no);

CREATE OR REPLACE FUNCTION reject_negative_knowledge_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'negative_knowledge is append-only; invalidate with a separate event';
END;
$$;

DROP TRIGGER IF EXISTS trg_negative_knowledge_no_update_delete ON negative_knowledge;
CREATE TRIGGER trg_negative_knowledge_no_update_delete
BEFORE UPDATE OR DELETE ON negative_knowledge
FOR EACH ROW EXECUTE FUNCTION reject_negative_knowledge_mutation();

CREATE OR REPLACE FUNCTION reject_negative_knowledge_child_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'negative knowledge evidence links and events are append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_negative_knowledge_evidence_no_update_delete ON negative_knowledge_evidence;
CREATE TRIGGER trg_negative_knowledge_evidence_no_update_delete
BEFORE UPDATE OR DELETE ON negative_knowledge_evidence
FOR EACH ROW EXECUTE FUNCTION reject_negative_knowledge_child_mutation();

DROP TRIGGER IF EXISTS trg_negative_knowledge_events_no_update_delete ON negative_knowledge_events;
CREATE TRIGGER trg_negative_knowledge_events_no_update_delete
BEFORE UPDATE OR DELETE ON negative_knowledge_events
FOR EACH ROW EXECUTE FUNCTION reject_negative_knowledge_child_mutation();

CREATE OR REPLACE FUNCTION require_active_negative_knowledge_evidence()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  current_status TEXT;
  current_expiry TIMESTAMPTZ;
BEGIN
  SELECT lifecycle_status,expires_at INTO current_status,current_expiry
  FROM evidence
  WHERE id = NEW.evidence_id AND project_id = NEW.project_id
  FOR SHARE;

  IF NOT FOUND OR current_status <> 'ACTIVE' OR (current_expiry IS NOT NULL AND current_expiry <= now()) THEN
    RAISE EXCEPTION 'negative knowledge evidence must be ACTIVE, unexpired and belong to the same project';
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_negative_knowledge_evidence_active_only ON negative_knowledge_evidence;
CREATE TRIGGER trg_negative_knowledge_evidence_active_only
BEFORE INSERT ON negative_knowledge_evidence
FOR EACH ROW EXECUTE FUNCTION require_active_negative_knowledge_evidence();

CREATE OR REPLACE FUNCTION validate_negative_knowledge_event_append()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  parent_project UUID;
  expected_sequence BIGINT;
  expected_previous TEXT;
BEGIN
  SELECT project_id INTO parent_project
  FROM negative_knowledge
  WHERE id = NEW.negative_knowledge_id
  FOR UPDATE;

  IF NOT FOUND OR parent_project <> NEW.project_id THEN
    RAISE EXCEPTION 'negative knowledge event project mismatch';
  END IF;

  SELECT COALESCE(MAX(sequence_no),0)+1, COALESCE((ARRAY_AGG(event_hash ORDER BY sequence_no DESC))[1],'')
    INTO expected_sequence, expected_previous
  FROM negative_knowledge_events
  WHERE negative_knowledge_id = NEW.negative_knowledge_id;

  IF NEW.sequence_no <> expected_sequence THEN
    RAISE EXCEPTION 'negative knowledge event sequence must be contiguous';
  END IF;
  IF NEW.sequence_no = 1 AND NEW.previous_event_hash IS NOT NULL THEN
    RAISE EXCEPTION 'first negative knowledge event cannot have a previous hash';
  END IF;
  IF NEW.sequence_no > 1 AND NEW.previous_event_hash IS DISTINCT FROM expected_previous THEN
    RAISE EXCEPTION 'negative knowledge event previous hash mismatch';
  END IF;
  IF NEW.event_type = 'CREATED' AND NEW.sequence_no <> 1 THEN
    RAISE EXCEPTION 'negative knowledge CREATED event must be the first event';
  END IF;

  IF NEW.event_type = 'INVALIDATED' THEN
    IF jsonb_typeof(NEW.payload->'reason') IS DISTINCT FROM 'string'
       OR length(btrim(COALESCE(NEW.payload->>'reason',''))) NOT BETWEEN 10 AND 2000 THEN
      RAISE EXCEPTION 'negative knowledge INVALIDATED event requires a 10 to 2000 character reason';
    END IF;
    IF EXISTS (
      SELECT 1 FROM negative_knowledge_events
      WHERE negative_knowledge_id=NEW.negative_knowledge_id AND event_type='INVALIDATED'
    ) THEN
      RAISE EXCEPTION 'negative knowledge is already invalidated';
    END IF;
  END IF;

  IF NEW.event_type = 'CREATED' AND NOT EXISTS (
    SELECT 1
    FROM negative_knowledge_evidence nke
    JOIN evidence e ON e.id=nke.evidence_id AND e.project_id=nke.project_id
    WHERE nke.negative_knowledge_id=NEW.negative_knowledge_id
      AND nke.project_id=NEW.project_id
      AND e.lifecycle_status='ACTIVE'
      AND (e.expires_at IS NULL OR e.expires_at>now())
  ) THEN
    RAISE EXCEPTION 'negative knowledge creation requires at least one current ACTIVE evidence link';
  END IF;

  IF NEW.actor_type <> 'ANONYMOUS' OR NEW.actor_id <> '' THEN
    RAISE EXCEPTION 'negative knowledge API events require anonymous actor metadata';
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_negative_knowledge_event_chain_guard ON negative_knowledge_events;
CREATE TRIGGER trg_negative_knowledge_event_chain_guard
BEFORE INSERT ON negative_knowledge_events
FOR EACH ROW EXECUTE FUNCTION validate_negative_knowledge_event_append();

COMMENT ON TABLE negative_knowledge IS
  'Append-only records of scoped negative findings. Legacy rows without lifecycle events remain LEGACY_UNAUDITED; expiry and dependency freshness are derived at read time.';
COMMENT ON TABLE negative_knowledge_evidence IS
  'Append-only, same-project evidence references captured while ACTIVE. Later evidence lifecycle changes remain visible as stale dependencies.';
COMMENT ON TABLE negative_knowledge_events IS
  'Append-only, per-record hash-linked events. ANONYMOUS denotes an unverified principal and hashes are not digital signatures.';
