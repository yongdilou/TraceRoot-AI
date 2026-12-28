-- TraceRoot AI V1 foundation schema. PostgreSQL 16+.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','ARCHIVED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project_boundaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    version INTEGER NOT NULL,
    boundary JSONB NOT NULL DEFAULT '{}'::jsonb,
    approved_by TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(project_id, version)
);

CREATE TABLE IF NOT EXISTS repositories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    name TEXT NOT NULL,
    remote_ref TEXT NOT NULL,
    default_branch TEXT NOT NULL DEFAULT 'main',
    access_mode TEXT NOT NULL DEFAULT 'READ_ONLY' CHECK (access_mode = 'READ_ONLY'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(project_id, name)
);

CREATE TABLE IF NOT EXISTS source_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    repository_id UUID NOT NULL REFERENCES repositories(id),
    commit_sha TEXT NOT NULL,
    tree_sha TEXT,
    parser_version TEXT,
    status TEXT NOT NULL DEFAULT 'DISCOVERED',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(repository_id, commit_sha)
);

CREATE TABLE IF NOT EXISTS claims (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    claim_key TEXT NOT NULL,
    claim_type TEXT NOT NULL,
    statement TEXT NOT NULL,
    scope JSONB NOT NULL DEFAULT '{}'::jsonb,
    conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    epistemic_status TEXT NOT NULL DEFAULT 'UNKNOWN'
      CHECK (epistemic_status IN ('UNKNOWN','OBSERVED','INFERRED','EVIDENCE_SUPPORTED','CONTESTED','REFUTED','SUPERSEDED')),
    approval_status TEXT NOT NULL DEFAULT 'DRAFT'
      CHECK (approval_status IN ('DRAFT','REVIEW_REQUIRED','APPROVED','REJECTED','REVOKED','EXPIRED')),
    validation_status TEXT NOT NULL DEFAULT 'NOT_TESTED'
      CHECK (validation_status IN ('NOT_TESTED','PASS','FAIL','STALE_VALIDATION','BLOCKED')),
    revision INTEGER NOT NULL DEFAULT 1,
    supersedes_claim_id UUID REFERENCES claims(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(project_id, claim_key, revision)
);
CREATE INDEX IF NOT EXISTS idx_claims_project_status ON claims(project_id, epistemic_status, approval_status);

CREATE TABLE IF NOT EXISTS evidence (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    evidence_type TEXT NOT NULL,
    source_locator JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_version TEXT,
    content_hash TEXT NOT NULL,
    snapshot_uri TEXT,
    provenance JSONB NOT NULL DEFAULT '{}'::jsonb,
    taint_labels JSONB NOT NULL DEFAULT '[]'::jsonb,
    lifecycle_status TEXT NOT NULL DEFAULT 'ACTIVE'
      CHECK (lifecycle_status IN ('ACTIVE','REANCHORED','STALE','EXPIRED','UNAVAILABLE','INVALIDATED')),
    captured_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_evidence_project_type ON evidence(project_id, evidence_type);
CREATE INDEX IF NOT EXISTS idx_evidence_hash ON evidence(project_id, content_hash);

CREATE TABLE IF NOT EXISTS claim_evidence (
    claim_id UUID NOT NULL REFERENCES claims(id),
    evidence_id UUID NOT NULL REFERENCES evidence(id),
    relation_type TEXT NOT NULL CHECK (relation_type IN ('SUPPORTS','CONTRADICTS','QUALIFIES','CONTEXTUALIZES','DERIVED_FROM')),
    rationale TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(claim_id, evidence_id, relation_type)
);

CREATE TABLE IF NOT EXISTS conflicts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    conflict_type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','INVESTIGATING','RESOLVED','ACCEPTED','UNRESOLVED')),
    left_claim_id UUID REFERENCES claims(id),
    right_claim_id UUID REFERENCES claims(id),
    description TEXT NOT NULL,
    resolution JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS investigations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    title TEXT NOT NULL,
    problem_statement TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'CREATED'
      CHECK (status IN ('CREATED','TRIAGING','INVESTIGATING','WAITING_FOR_EVIDENCE','CONFLICT_REVIEW','WAITING_FOR_REVIEW','COMPLETED','INCONCLUSIVE','BLOCKED','CANCELLED')),
    input_anchors JSONB NOT NULL DEFAULT '{}'::jsonb,
    budget JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_investigations_project_status ON investigations(project_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS investigation_steps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL REFERENCES investigations(id),
    step_no INTEGER NOT NULL,
    tool_name TEXT NOT NULL,
    purpose TEXT NOT NULL,
    input_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    output_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL,
    duration_ms BIGINT,
    token_usage JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(investigation_id, step_no)
);

CREATE TABLE IF NOT EXISTS hypotheses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL REFERENCES investigations(id),
    statement TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'PROPOSED'
      CHECK (status IN ('PROPOSED','INVESTIGATING','SUPPORTED','WEAKENED','REFUTED','INCONCLUSIVE')),
    falsification_conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    alternative_explanations JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS negative_knowledge (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    category TEXT NOT NULL CHECK (category IN ('EXPECTED_BEHAVIOR','FALSE_POSITIVE','NOT_A_DEFECT','NOT_REPRODUCIBLE','ACCEPTED_RISK','INCONCLUSIVE','DUPLICATE')),
    scope JSONB NOT NULL DEFAULT '{}'::jsonb,
    conditions JSONB NOT NULL DEFAULT '{}'::jsonb,
    owner TEXT,
    evidence_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    expires_at TIMESTAMPTZ,
    invalidation_conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS system_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    snapshot_version BIGINT NOT NULL,
    manifest JSONB NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('BUILDING','PUBLISHED','FAILED','SUPERSEDED')),
    supersedes_snapshot_id UUID REFERENCES system_snapshots(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    UNIQUE(project_id, snapshot_version)
);

CREATE TABLE IF NOT EXISTS audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID REFERENCES projects(id),
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT,
    outcome TEXT NOT NULL,
    request_id TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_audit_project_created ON audit_events(project_id, created_at DESC);
