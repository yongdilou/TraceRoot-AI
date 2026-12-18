-- Query and uniqueness support for the existing repository registry.
-- The application validates and canonicalizes remote_ref before insertion.
CREATE UNIQUE INDEX IF NOT EXISTS idx_repositories_project_remote_ref
    ON repositories(project_id, remote_ref);

CREATE INDEX IF NOT EXISTS idx_repositories_project_created
    ON repositories(project_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_source_snapshots_repository_commit
    ON source_snapshots(repository_id, commit_sha);
