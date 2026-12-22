-- TraceRoot V5 Phase 1.5: evaluator semantic-contract identity registry.
--
-- The contract SHA-256 fingerprints the evaluator version, manually bumped
-- implementation revision, schema versions and embedded manifest-catalog
-- digest. It is not a digest of the compiled executable or a signed build
-- provenance statement. Runtime source/build metadata is captured separately.

CREATE TABLE IF NOT EXISTS golden_case_evaluator_contracts (
    contract_sha256 TEXT PRIMARY KEY CHECK (contract_sha256 ~ '^[a-f0-9]{64}$'),
    evaluator_version TEXT NOT NULL CHECK (length(evaluator_version) BETWEEN 1 AND 80),
    implementation_revision TEXT NOT NULL CHECK (length(implementation_revision) BETWEEN 1 AND 40),
    manifest_schema_version TEXT NOT NULL CHECK (length(manifest_schema_version) BETWEEN 1 AND 80),
    evaluation_schema_version TEXT NOT NULL CHECK (length(evaluation_schema_version) BETWEEN 1 AND 80),
    manifest_catalog_sha256 TEXT NOT NULL CHECK (manifest_catalog_sha256 ~ '^[a-f0-9]{64}$'),
    descriptor TEXT NOT NULL CHECK (jsonb_typeof(descriptor::jsonb) = 'object'),
    registered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE OR REPLACE FUNCTION reject_golden_case_evaluator_contract_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'golden-case evaluator contracts are immutable';
END;
$$;

DROP TRIGGER IF EXISTS trg_golden_case_evaluator_contracts_no_update ON golden_case_evaluator_contracts;
CREATE TRIGGER trg_golden_case_evaluator_contracts_no_update
BEFORE UPDATE OR DELETE ON golden_case_evaluator_contracts
FOR EACH ROW EXECUTE FUNCTION reject_golden_case_evaluator_contract_mutation();

ALTER TABLE golden_case_evaluation_snapshots
  ADD COLUMN IF NOT EXISTS evaluator_contract_sha256 TEXT
    REFERENCES golden_case_evaluator_contracts(contract_sha256),
  ADD COLUMN IF NOT EXISTS evaluator_implementation_revision TEXT
    CHECK (evaluator_implementation_revision IS NULL OR length(evaluator_implementation_revision) BETWEEN 1 AND 40),
  ADD COLUMN IF NOT EXISTS evaluator_manifest_catalog_sha256 TEXT
    CHECK (evaluator_manifest_catalog_sha256 IS NULL OR evaluator_manifest_catalog_sha256 ~ '^[a-f0-9]{64}$'),
  ADD COLUMN IF NOT EXISTS evaluator_source_revision TEXT
    CHECK (evaluator_source_revision IS NULL OR evaluator_source_revision ~ '^([a-f0-9]{40}|[a-f0-9]{64})$'),
  ADD COLUMN IF NOT EXISTS evaluator_source_dirty TEXT
    CHECK (evaluator_source_dirty IS NULL OR evaluator_source_dirty IN ('true','false','UNKNOWN')),
  ADD COLUMN IF NOT EXISTS evaluator_go_version TEXT
    CHECK (evaluator_go_version IS NULL OR length(evaluator_go_version) <= 80),
  ADD COLUMN IF NOT EXISTS evaluator_platform TEXT
    CHECK (evaluator_platform IS NULL OR length(evaluator_platform) <= 80);

ALTER TABLE golden_case_evaluation_reevaluations
  ADD COLUMN IF NOT EXISTS evaluator_contract_sha256 TEXT
    REFERENCES golden_case_evaluator_contracts(contract_sha256),
  ADD COLUMN IF NOT EXISTS evaluator_implementation_revision TEXT
    CHECK (evaluator_implementation_revision IS NULL OR length(evaluator_implementation_revision) BETWEEN 1 AND 40),
  ADD COLUMN IF NOT EXISTS evaluator_manifest_catalog_sha256 TEXT
    CHECK (evaluator_manifest_catalog_sha256 IS NULL OR evaluator_manifest_catalog_sha256 ~ '^[a-f0-9]{64}$'),
  ADD COLUMN IF NOT EXISTS evaluator_source_revision TEXT
    CHECK (evaluator_source_revision IS NULL OR evaluator_source_revision ~ '^([a-f0-9]{40}|[a-f0-9]{64})$'),
  ADD COLUMN IF NOT EXISTS evaluator_source_dirty TEXT
    CHECK (evaluator_source_dirty IS NULL OR evaluator_source_dirty IN ('true','false','UNKNOWN')),
  ADD COLUMN IF NOT EXISTS evaluator_go_version TEXT
    CHECK (evaluator_go_version IS NULL OR length(evaluator_go_version) <= 80),
  ADD COLUMN IF NOT EXISTS evaluator_platform TEXT
    CHECK (evaluator_platform IS NULL OR length(evaluator_platform) <= 80);

CREATE INDEX IF NOT EXISTS idx_golden_case_snapshots_evaluator_contract
  ON golden_case_evaluation_snapshots(evaluator_contract_sha256)
  WHERE evaluator_contract_sha256 IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_golden_case_reevaluations_evaluator_contract
  ON golden_case_evaluation_reevaluations(evaluator_contract_sha256)
  WHERE evaluator_contract_sha256 IS NOT NULL;

COMMENT ON TABLE golden_case_evaluator_contracts IS
  'Append-only evaluator semantic-contract registry. The contract fingerprint covers evaluator version, implementation revision, schema versions and embedded manifest catalog digest; it is not a compiled binary hash or cryptographically verified build attestation.';

COMMENT ON COLUMN golden_case_evaluation_snapshots.evaluator_source_revision IS
  'Best-effort Go VCS revision metadata. It is not a package-scoped source digest or signed provenance statement.';

COMMENT ON COLUMN golden_case_evaluation_snapshots.evaluator_source_dirty IS
  'Go build VCS dirty metadata (true/false), or UNKNOWN when the build does not expose it.';
