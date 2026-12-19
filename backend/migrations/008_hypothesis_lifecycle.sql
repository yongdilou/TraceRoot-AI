-- TraceRoot AI V1.2: evidence-aware hypothesis lifecycle.
-- Existing evidence and hypothesis records are reused. No business-system write path is introduced.

ALTER TABLE hypotheses
  ADD COLUMN IF NOT EXISTS expected_if_true TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS expected_if_false TEXT NOT NULL DEFAULT '';

-- Authentication is not implemented yet. Audit records from this API must therefore
-- identify the actor as ANONYMOUS, never as a verified HUMAN or AGENT.
ALTER TABLE investigation_events
  DROP CONSTRAINT IF EXISTS investigation_events_actor_type_check;
ALTER TABLE investigation_events
  ADD CONSTRAINT investigation_events_actor_type_check
  CHECK (actor_type IN ('HUMAN','AGENT','SYSTEM','CONNECTOR','ANONYMOUS'));

ALTER TABLE hypothesis_evidence
  DROP CONSTRAINT IF EXISTS hypothesis_evidence_assessed_by_type_check;
ALTER TABLE hypothesis_evidence
  ADD CONSTRAINT hypothesis_evidence_assessed_by_type_check
  CHECK (assessed_by_type IN ('HUMAN','AGENT','SYSTEM','ANONYMOUS'));

CREATE INDEX IF NOT EXISTS idx_hypotheses_investigation_created
  ON hypotheses(investigation_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_hypothesis_evidence_hypothesis_created
  ON hypothesis_evidence(hypothesis_id, created_at);

COMMENT ON COLUMN hypotheses.expected_if_true IS
  'Expected observation if the hypothesis is true; used to define discriminating checks.';
COMMENT ON COLUMN hypotheses.expected_if_false IS
  'Expected observation if the hypothesis is false; empty means not yet specified.';
COMMENT ON CONSTRAINT investigation_events_actor_type_check ON investigation_events IS
  'ANONYMOUS means the request had no verified principal; it must not be interpreted as a human identity.';
