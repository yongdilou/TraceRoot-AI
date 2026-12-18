-- Commit-scoped source file, symbol and relation index.
CREATE TABLE IF NOT EXISTS code_source_files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    snapshot_id UUID NOT NULL REFERENCES source_snapshots(id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    blob_sha TEXT NOT NULL,
    content_sha256 TEXT NOT NULL,
    language TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    parse_status TEXT NOT NULL DEFAULT 'INDEXED'
      CHECK (parse_status IN ('INDEXED','PARTIAL','PARSE_ERROR','UNSUPPORTED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(snapshot_id, path)
);
CREATE INDEX IF NOT EXISTS idx_code_source_files_snapshot_language
    ON code_source_files(snapshot_id, language);

CREATE TABLE IF NOT EXISTS code_symbols (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    snapshot_id UUID NOT NULL REFERENCES source_snapshots(id) ON DELETE CASCADE,
    source_file_id UUID NOT NULL REFERENCES code_source_files(id) ON DELETE CASCADE,
    symbol_key TEXT NOT NULL,
    symbol_kind TEXT NOT NULL,
    name TEXT NOT NULL,
    qualified_name TEXT NOT NULL,
    language TEXT NOT NULL,
    line_start INTEGER NOT NULL DEFAULT 0,
    line_end INTEGER NOT NULL DEFAULT 0,
    signature TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(snapshot_id, symbol_key)
);
CREATE INDEX IF NOT EXISTS idx_code_symbols_snapshot_kind
    ON code_symbols(snapshot_id, symbol_kind);
CREATE INDEX IF NOT EXISTS idx_code_symbols_name
    ON code_symbols(snapshot_id, name);

CREATE TABLE IF NOT EXISTS code_edges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    snapshot_id UUID NOT NULL REFERENCES source_snapshots(id) ON DELETE CASCADE,
    source_symbol_id UUID NOT NULL REFERENCES code_symbols(id) ON DELETE CASCADE,
    target_symbol_id UUID REFERENCES code_symbols(id) ON DELETE SET NULL,
    relation_type TEXT NOT NULL,
    target_ref TEXT NOT NULL DEFAULT '',
    resolution_status TEXT NOT NULL DEFAULT 'UNRESOLVED'
      CHECK (resolution_status IN ('RESOLVED','UNRESOLVED','AMBIGUOUS')),
    line_number INTEGER NOT NULL DEFAULT 0,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_code_edges_snapshot_relation
    ON code_edges(snapshot_id, relation_type);
CREATE INDEX IF NOT EXISTS idx_code_edges_source
    ON code_edges(source_symbol_id);
CREATE INDEX IF NOT EXISTS idx_code_edges_target
    ON code_edges(target_symbol_id);
