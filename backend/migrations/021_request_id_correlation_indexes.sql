-- TraceRoot AI V2.8: index exact request-ID lookups across domain event ledgers.
-- Each ledger remains independently append-only and retains its own hash chain.

CREATE INDEX IF NOT EXISTS idx_claim_events_request_id_time
    ON claim_events(request_id, occurred_at DESC, claim_id)
    WHERE request_id <> '';

CREATE INDEX IF NOT EXISTS idx_investigation_events_request_id_time
    ON investigation_events(request_id, occurred_at DESC, investigation_id)
    WHERE request_id <> '';

-- Membership event request-ID lookup is already indexed by migration 019.
