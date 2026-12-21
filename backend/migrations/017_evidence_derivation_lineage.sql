-- TraceRoot V2.4: append-only evidence derivation lineage with monotonic taint.
-- Derived evidence inherits every parent's taint at link time. Later taint
-- additions propagate to every descendant. Labels can be added, never removed.

CREATE OR REPLACE FUNCTION traceroot_is_string_array(value JSONB)
RETURNS BOOLEAN
LANGUAGE SQL
IMMUTABLE
PARALLEL SAFE
AS $$
    SELECT CASE
        WHEN jsonb_typeof(value) IS DISTINCT FROM 'array' THEN FALSE
        ELSE NOT EXISTS (
            SELECT 1
            FROM jsonb_array_elements(value) AS expanded(item)
            WHERE jsonb_typeof(item) <> 'string'
               OR btrim(item #>> '{}') = ''
               OR octet_length(item #>> '{}') > 128
        )
    END;
$$;

DO $traceroot_taint_preflight$
BEGIN
    IF EXISTS (
        SELECT 1 FROM evidence
        WHERE NOT traceroot_is_string_array(taint_labels)
    ) THEN
        RAISE EXCEPTION 'cannot enable evidence taint lineage: evidence.taint_labels contains a non-string array value';
    END IF;
END;
$traceroot_taint_preflight$;

DO $traceroot_taint_constraint$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'ck_evidence_taint_labels_string_array'
    ) THEN
        ALTER TABLE evidence
            ADD CONSTRAINT ck_evidence_taint_labels_string_array
            CHECK (traceroot_is_string_array(taint_labels));
    END IF;
END;
$traceroot_taint_constraint$;

CREATE TABLE IF NOT EXISTS evidence_derivations (
    project_id UUID NOT NULL REFERENCES projects(id),
    derived_evidence_id UUID NOT NULL,
    parent_evidence_id UUID NOT NULL,
    transformation_kind TEXT NOT NULL
        CHECK (transformation_kind ~ '^[A-Z][A-Z0-9_]{0,63}$'),
    transformation_version TEXT NOT NULL
        CHECK (length(transformation_version) BETWEEN 1 AND 64),
    description TEXT NOT NULL DEFAULT ''
        CHECK (length(description) <= 2000),
    details JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(details) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (derived_evidence_id, parent_evidence_id),
    FOREIGN KEY (derived_evidence_id, project_id)
        REFERENCES evidence(id, project_id),
    FOREIGN KEY (parent_evidence_id, project_id)
        REFERENCES evidence(id, project_id),
    CHECK (derived_evidence_id <> parent_evidence_id)
);

CREATE INDEX IF NOT EXISTS idx_evidence_derivations_parent
    ON evidence_derivations(project_id, parent_evidence_id, derived_evidence_id);

CREATE INDEX IF NOT EXISTS idx_evidence_derivations_derived
    ON evidence_derivations(project_id, derived_evidence_id, parent_evidence_id);

COMMENT ON TABLE evidence_derivations IS
    'Append-only project-scoped evidence lineage. Every derived artifact records each direct parent and the transformation that produced it.';
COMMENT ON COLUMN evidence.taint_labels IS
    'Monotonic taint set: labels may be added but never removed. Derived descendants inherit all ancestor labels.';

CREATE OR REPLACE FUNCTION enforce_evidence_taint_monotonicity()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NOT traceroot_is_string_array(NEW.taint_labels) THEN
        RAISE EXCEPTION 'evidence taint_labels must be an array of non-empty strings';
    END IF;
    IF NOT (NEW.taint_labels @> OLD.taint_labels) THEN
        RAISE EXCEPTION 'evidence taint labels are monotonic; labels cannot be removed';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_evidence_taint_monotonic ON evidence;
CREATE TRIGGER trg_evidence_taint_monotonic
BEFORE UPDATE OF taint_labels ON evidence
FOR EACH ROW
EXECUTE FUNCTION enforce_evidence_taint_monotonicity();

CREATE OR REPLACE FUNCTION validate_and_inherit_evidence_derivation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    parent_taint JSONB;
    derived_taint JSONB;
    creates_cycle BOOLEAN;
BEGIN
    IF NEW.derived_evidence_id = NEW.parent_evidence_id THEN
        RAISE EXCEPTION 'evidence derivation cannot reference itself';
    END IF;

    WITH RECURSIVE ancestors(evidence_id) AS (
        SELECT NEW.parent_evidence_id
        UNION
        SELECT d.parent_evidence_id
        FROM evidence_derivations d
        JOIN ancestors a ON d.derived_evidence_id = a.evidence_id
        WHERE d.project_id = NEW.project_id
    )
    SELECT EXISTS (
        SELECT 1 FROM ancestors WHERE evidence_id = NEW.derived_evidence_id
    ) INTO creates_cycle;

    IF creates_cycle THEN
        RAISE EXCEPTION 'evidence derivation cycle is not allowed';
    END IF;

    SELECT taint_labels INTO parent_taint
    FROM evidence
    WHERE id = NEW.parent_evidence_id AND project_id = NEW.project_id
    FOR SHARE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'evidence derivation parent not found in project';
    END IF;

    SELECT taint_labels INTO derived_taint
    FROM evidence
    WHERE id = NEW.derived_evidence_id AND project_id = NEW.project_id
    FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'derived evidence not found in project';
    END IF;

    UPDATE evidence e
    SET taint_labels = (
        SELECT COALESCE(jsonb_agg(label ORDER BY label), '[]'::jsonb)
        FROM (
            SELECT jsonb_array_elements_text(derived_taint) AS label
            UNION
            SELECT jsonb_array_elements_text(parent_taint) AS label
        ) inherited
    )
    WHERE e.id = NEW.derived_evidence_id
      AND e.project_id = NEW.project_id;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_evidence_derivation_inherit_taint ON evidence_derivations;
CREATE TRIGGER trg_evidence_derivation_inherit_taint
BEFORE INSERT ON evidence_derivations
FOR EACH ROW
EXECUTE FUNCTION validate_and_inherit_evidence_derivation();

CREATE OR REPLACE FUNCTION propagate_evidence_taint_to_descendants()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    WITH RECURSIVE descendants(evidence_id) AS (
        SELECT d.derived_evidence_id
        FROM evidence_derivations d
        WHERE d.project_id = NEW.project_id
          AND d.parent_evidence_id = NEW.id
        UNION
        SELECT d.derived_evidence_id
        FROM evidence_derivations d
        JOIN descendants parent ON d.parent_evidence_id = parent.evidence_id
        WHERE d.project_id = NEW.project_id
    )
    UPDATE evidence target
    SET taint_labels = (
        SELECT COALESCE(jsonb_agg(label ORDER BY label), '[]'::jsonb)
        FROM (
            SELECT jsonb_array_elements_text(target.taint_labels) AS label
            UNION
            SELECT jsonb_array_elements_text(NEW.taint_labels) AS label
        ) inherited
    )
    WHERE target.project_id = NEW.project_id
      AND target.id IN (SELECT evidence_id FROM descendants)
      AND NOT (target.taint_labels @> NEW.taint_labels);

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_evidence_taint_propagate_descendants ON evidence;
CREATE TRIGGER trg_evidence_taint_propagate_descendants
AFTER UPDATE OF taint_labels ON evidence
FOR EACH ROW
WHEN (OLD.taint_labels IS DISTINCT FROM NEW.taint_labels)
EXECUTE FUNCTION propagate_evidence_taint_to_descendants();

CREATE OR REPLACE FUNCTION reject_evidence_derivation_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'evidence derivations is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_evidence_derivations_no_update ON evidence_derivations;
CREATE TRIGGER trg_evidence_derivations_no_update
BEFORE UPDATE OR DELETE ON evidence_derivations
FOR EACH ROW
EXECUTE FUNCTION reject_evidence_derivation_mutation();
