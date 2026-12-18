-- Immutable redacted payloads for evidence records.
CREATE TABLE IF NOT EXISTS evidence_payloads (
    evidence_id UUID PRIMARY KEY REFERENCES evidence(id) ON DELETE CASCADE,
    payload JSONB NOT NULL,
    payload_sha256 TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_evidence_payloads_hash ON evidence_payloads(payload_sha256);
