-- V5 vertical slice: persist candidate hypotheses and discriminating tests.
-- All relationships are project-scoped; candidates never auto-promote to business facts.

CREATE TABLE IF NOT EXISTS hypothesis_details (
    hypothesis_id UUID PRIMARY KEY REFERENCES hypotheses(id) ON DELETE RESTRICT,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    rationale TEXT NOT NULL DEFAULT '',
    expected_evidence JSONB NOT NULL DEFAULT '[]'::jsonb
      CHECK (jsonb_typeof(expected_evidence) = 'array'),
    uncertainty TEXT NOT NULL DEFAULT '',
    next_action TEXT NOT NULL DEFAULT '',
    created_by_type TEXT NOT NULL CHECK (created_by_type IN ('HUMAN','AGENT','SYSTEM')),
    created_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (hypothesis_id, project_id)
      REFERENCES hypotheses(id, project_id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS investigation_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    investigation_id UUID NOT NULL,
    report_version INTEGER NOT NULL CHECK (report_version > 0),
    report_status TEXT NOT NULL CHECK (report_status IN ('DRAFT','INCONCLUSIVE','READY_FOR_REVIEW')),
    content JSONB NOT NULL CHECK (jsonb_typeof(content) = 'object'),
    evidence_manifest JSONB NOT NULL DEFAULT '[]'::jsonb
      CHECK (jsonb_typeof(evidence_manifest) = 'array'),
    unknowns JSONB NOT NULL DEFAULT '[]'::jsonb
      CHECK (jsonb_typeof(unknowns) = 'array'),
    conflicts JSONB NOT NULL DEFAULT '[]'::jsonb
      CHECK (jsonb_typeof(conflicts) = 'array'),
    created_by_type TEXT NOT NULL CHECK (created_by_type IN ('HUMAN','AGENT','SYSTEM')),
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(investigation_id, report_version),
    UNIQUE(id, project_id),
    FOREIGN KEY (investigation_id, project_id)
      REFERENCES investigations(id, project_id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_hypothesis_details_project
  ON hypothesis_details(project_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_investigation_reports_project
  ON investigation_reports(project_id, created_at DESC);
