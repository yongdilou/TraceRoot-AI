-- Extend the append-only investigation ledger with a distinct test-created event.
ALTER TABLE investigation_events
  DROP CONSTRAINT IF EXISTS investigation_events_event_type_check;

ALTER TABLE investigation_events
  ADD CONSTRAINT investigation_events_event_type_check
  CHECK (event_type IN (
    'INVESTIGATION_CREATED',
    'STATUS_CHANGED',
    'HYPOTHESIS_CREATED',
    'HYPOTHESIS_STATUS_CHANGED',
    'HYPOTHESIS_TEST_CREATED',
    'EVIDENCE_ATTACHED',
    'EVIDENCE_INVALIDATED',
    'CONFLICT_OPENED',
    'CONFLICT_RESOLVED',
    'REVIEW_REQUESTED',
    'REVIEW_DECIDED',
    'INVESTIGATION_COMPLETED',
    'INVESTIGATION_INCONCLUSIVE',
    'INVESTIGATION_BLOCKED'
  ));
