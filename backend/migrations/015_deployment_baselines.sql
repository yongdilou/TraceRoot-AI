-- TraceRoot AI V2.1: append-only environment deployment declarations and unverified telemetry observations.
-- A recorded baseline is a version assertion, not authenticated proof of deployment.

CREATE UNIQUE INDEX IF NOT EXISTS idx_repositories_id_project_unique
  ON repositories(id, project_id);

CREATE TABLE IF NOT EXISTS deployment_baselines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id),
    repository_id UUID NOT NULL,
    environment TEXT NOT NULL CHECK (environment ~ '^[a-z0-9][a-z0-9._-]{0,63}$'),
    deployment_id TEXT NOT NULL CHECK (length(btrim(deployment_id)) BETWEEN 1 AND 200),
    commit_sha TEXT NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}$|^[0-9a-f]{64}$'),
    source_kind TEXT NOT NULL CHECK (source_kind IN ('MANUAL_DECLARATION','OTEL_REPORTED')),
    trust_status TEXT NOT NULL CHECK (trust_status IN ('ANONYMOUS_DECLARATION','UNVERIFIED_TELEMETRY')),
    evidence_id UUID,
    attestation_note TEXT NOT NULL CHECK (length(btrim(attestation_note)) BETWEEN 10 AND 2000),
    actor_type TEXT NOT NULL DEFAULT 'ANONYMOUS' CHECK (actor_type = 'ANONYMOUS'),
    actor_id TEXT NOT NULL DEFAULT '' CHECK (actor_id = ''),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    record_hash TEXT NOT NULL CHECK (record_hash ~ '^[0-9a-f]{64}$'),
    FOREIGN KEY (repository_id, project_id)
      REFERENCES repositories(id, project_id),
    FOREIGN KEY (evidence_id, project_id)
      REFERENCES evidence(id, project_id),
    CHECK (
      (source_kind = 'MANUAL_DECLARATION' AND trust_status = 'ANONYMOUS_DECLARATION' AND evidence_id IS NULL)
      OR
      (source_kind = 'OTEL_REPORTED' AND trust_status = 'UNVERIFIED_TELEMETRY' AND evidence_id IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_deployment_baselines_project_env_latest
  ON deployment_baselines(project_id, repository_id, environment, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_deployment_baselines_project_created
  ON deployment_baselines(project_id, created_at DESC);

CREATE OR REPLACE FUNCTION validate_deployment_baseline_source()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  registered_repository_name TEXT;
BEGIN
  SELECT name INTO registered_repository_name
  FROM repositories
  WHERE id = NEW.repository_id AND project_id = NEW.project_id;

  IF NOT FOUND THEN
    RAISE EXCEPTION 'deployment baseline repository must belong to the same project';
  END IF;

  IF NEW.actor_type <> 'ANONYMOUS' OR NEW.actor_id <> '' THEN
    RAISE EXCEPTION 'deployment baseline actor must remain anonymous until authentication exists';
  END IF;

  IF NEW.source_kind = 'MANUAL_DECLARATION' THEN
    IF NEW.evidence_id IS NOT NULL OR NEW.trust_status <> 'ANONYMOUS_DECLARATION' THEN
      RAISE EXCEPTION 'manual declarations must remain unverified anonymous declarations';
    END IF;
  ELSIF NEW.source_kind = 'OTEL_REPORTED' THEN
    IF NEW.evidence_id IS NULL OR NEW.trust_status <> 'UNVERIFIED_TELEMETRY' THEN
      RAISE EXCEPTION 'OTel observations must retain unverified telemetry provenance';
    END IF;
    IF NOT EXISTS (
      SELECT 1
      FROM runtime_trace_batches b
      JOIN evidence ev ON ev.id = b.evidence_id AND ev.project_id = b.project_id
      JOIN runtime_spans rs ON rs.batch_id = b.id AND rs.project_id = b.project_id
      WHERE b.project_id = NEW.project_id
        AND b.evidence_id = NEW.evidence_id
        AND ev.evidence_type = 'OTEL_TRACE'
        AND ev.lifecycle_status = 'ACTIVE'
        AND (ev.expires_at IS NULL OR ev.expires_at > now())
        AND rs.service_name = registered_repository_name
        AND rs.environment = NEW.environment
        AND rs.deployment_id = NEW.deployment_id
        AND rs.commit_sha = NEW.commit_sha
    ) THEN
      RAISE EXCEPTION 'OTel evidence does not contain the exact declared repository/environment/deployment/commit tuple';
    END IF;
  END IF;

  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_deployment_baseline_source_guard ON deployment_baselines;
CREATE TRIGGER trg_deployment_baseline_source_guard
BEFORE INSERT ON deployment_baselines
FOR EACH ROW EXECUTE FUNCTION validate_deployment_baseline_source();

CREATE OR REPLACE FUNCTION reject_deployment_baseline_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'deployment_baselines is append-only; record a new declaration instead of rewriting history';
END;
$$;

DROP TRIGGER IF EXISTS trg_deployment_baselines_no_update_delete ON deployment_baselines;
CREATE TRIGGER trg_deployment_baselines_no_update_delete
BEFORE UPDATE OR DELETE ON deployment_baselines
FOR EACH ROW EXECUTE FUNCTION reject_deployment_baseline_mutation();

COMMENT ON TABLE deployment_baselines IS
  'Append-only environment-scoped commit declarations. Manual records are anonymous declarations; OTel records are unverified telemetry. Neither proves production deployment identity.';
COMMENT ON COLUMN deployment_baselines.record_hash IS
  'SHA-256 over the canonical inserted assertion fields. This is an integrity digest, not a digital signature or authenticated attestation.';
COMMENT ON COLUMN deployment_baselines.trust_status IS
  'Trust is deliberately capped at ANONYMOUS_DECLARATION or UNVERIFIED_TELEMETRY until authenticated attestations and verification policy are implemented.';
