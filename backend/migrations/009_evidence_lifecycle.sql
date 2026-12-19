-- TraceRoot AI V1.3: append-only evidence lifecycle history.
-- Evidence is never deleted or silently reactivated. A replacement capture gets a new evidence ID.

CREATE TABLE IF NOT EXISTS evidence_lifecycle_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    evidence_id UUID NOT NULL REFERENCES evidence(id),
    sequence_no BIGINT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN (
      'MARKED_STALE','MARKED_EXPIRED','MARKED_UNAVAILABLE','INVALIDATED'
    )),
    from_status TEXT NOT NULL CHECK (from_status = 'ACTIVE'),
    to_status TEXT NOT NULL CHECK (to_status IN ('STALE','EXPIRED','UNAVAILABLE','INVALIDATED')),
    reason TEXT NOT NULL CHECK (length(reason) BETWEEN 10 AND 2000),
    actor_type TEXT NOT NULL CHECK (actor_type IN ('HUMAN','AGENT','SYSTEM','CONNECTOR','ANONYMOUS')),
    actor_id TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    transaction_id BIGINT NOT NULL DEFAULT txid_current(),
    request_id TEXT NOT NULL DEFAULT '',
    previous_event_hash TEXT,
    event_hash TEXT NOT NULL,
    UNIQUE(evidence_id, sequence_no),
    CHECK (event_hash ~ '^[0-9a-f]{64}$'),
    CHECK (previous_event_hash IS NULL OR previous_event_hash ~ '^[0-9a-f]{64}$')
);
CREATE INDEX IF NOT EXISTS idx_evidence_lifecycle_events_timeline
  ON evidence_lifecycle_events(evidence_id, sequence_no);

COMMENT ON TABLE evidence_lifecycle_events IS
  'Append-only evidence lifecycle decisions. Each event hash commits to the previous event hash; this is tamper-evident metadata, not a digital signature.';
COMMENT ON COLUMN evidence.lifecycle_status IS
  'ACTIVE evidence may be transitioned once to a terminal non-active state; corrections require a new evidence capture.';

CREATE OR REPLACE FUNCTION reject_evidence_lifecycle_event_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'evidence_lifecycle_events is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_evidence_lifecycle_events_no_update ON evidence_lifecycle_events;
CREATE TRIGGER trg_evidence_lifecycle_events_no_update
BEFORE UPDATE OR DELETE ON evidence_lifecycle_events
FOR EACH ROW EXECUTE FUNCTION reject_evidence_lifecycle_event_mutation();

-- The evidence status column may only transition when the matching lifecycle event
-- has already been appended in the same transaction.
CREATE OR REPLACE FUNCTION require_evidence_lifecycle_event()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  IF OLD.lifecycle_status IS NOT DISTINCT FROM NEW.lifecycle_status THEN
    RETURN NEW;
  END IF;

  IF OLD.lifecycle_status <> 'ACTIVE'
     OR NEW.lifecycle_status NOT IN ('STALE','EXPIRED','UNAVAILABLE','INVALIDATED') THEN
    RAISE EXCEPTION 'invalid evidence lifecycle transition: % -> %',
      OLD.lifecycle_status, NEW.lifecycle_status;
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM evidence_lifecycle_events e
    WHERE e.evidence_id = OLD.id
      AND e.from_status = OLD.lifecycle_status
      AND e.to_status = NEW.lifecycle_status
      AND e.transaction_id = txid_current()
  ) THEN
    RAISE EXCEPTION 'evidence lifecycle transition requires an appended lifecycle event';
  END IF;

  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_evidence_status_requires_event ON evidence;
CREATE TRIGGER trg_evidence_status_requires_event
BEFORE UPDATE OF lifecycle_status ON evidence
FOR EACH ROW EXECUTE FUNCTION require_evidence_lifecycle_event();
