-- Runtime OTLP span evidence and conservative source/symbol linkage.
CREATE TABLE IF NOT EXISTS runtime_trace_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    evidence_id UUID NOT NULL UNIQUE REFERENCES evidence(id) ON DELETE CASCADE,
    protocol TEXT NOT NULL CHECK (protocol = 'OTLP_HTTP_JSON'),
    span_count INTEGER NOT NULL CHECK (span_count > 0 AND span_count <= 500),
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_runtime_trace_batches_project_received
    ON runtime_trace_batches(project_id, received_at DESC);

CREATE TABLE IF NOT EXISTS runtime_spans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES runtime_trace_batches(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id),
    trace_id TEXT NOT NULL CHECK (trace_id ~ '^[0-9a-f]{32}$'),
    span_id TEXT NOT NULL CHECK (span_id ~ '^[0-9a-f]{16}$'),
    parent_span_id TEXT NOT NULL DEFAULT '' CHECK (parent_span_id = '' OR parent_span_id ~ '^[0-9a-f]{16}$'),
    service_name TEXT NOT NULL,
    service_namespace TEXT NOT NULL DEFAULT '',
    service_version TEXT NOT NULL DEFAULT '',
    deployment_id TEXT NOT NULL DEFAULT '',
    environment TEXT NOT NULL DEFAULT '',
    commit_sha TEXT NOT NULL DEFAULT '' CHECK (commit_sha = '' OR commit_sha ~ '^[0-9a-f]{40}$|^[0-9a-f]{64}$'),
    operation_name TEXT NOT NULL,
    span_kind SMALLINT NOT NULL CHECK (span_kind BETWEEN 0 AND 5),
    status_code SMALLINT NOT NULL CHECK (status_code BETWEEN 0 AND 2),
    start_time TIMESTAMPTZ NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    duration_ns BIGINT NOT NULL CHECK (duration_ns >= 0),
    attributes JSONB NOT NULL DEFAULT '{}'::jsonb,
    snapshot_id UUID REFERENCES source_snapshots(id) ON DELETE SET NULL,
    snapshot_match_status TEXT NOT NULL DEFAULT 'UNRESOLVED'
      CHECK (snapshot_match_status IN ('RESOLVED','UNRESOLVED','AMBIGUOUS')),
    symbol_id UUID REFERENCES code_symbols(id) ON DELETE SET NULL,
    symbol_match_status TEXT NOT NULL DEFAULT 'UNRESOLVED'
      CHECK (symbol_match_status IN ('RESOLVED','UNRESOLVED','AMBIGUOUS')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(batch_id, trace_id, span_id),
    CHECK (end_time >= start_time)
);
CREATE INDEX IF NOT EXISTS idx_runtime_spans_project_trace_start
    ON runtime_spans(project_id, trace_id, start_time DESC);
CREATE INDEX IF NOT EXISTS idx_runtime_spans_project_service_start
    ON runtime_spans(project_id, service_name, start_time DESC);
CREATE INDEX IF NOT EXISTS idx_runtime_spans_snapshot
    ON runtime_spans(snapshot_id, symbol_match_status);
