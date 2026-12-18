-- Persist type-check coverage so indexed relationship confidence is auditable.
ALTER TABLE source_snapshots
    ADD COLUMN IF NOT EXISTS type_checked_packages INTEGER NOT NULL DEFAULT 0
    CHECK (type_checked_packages >= 0);
