-- TraceRoot V2.5: user/service project membership and audited project access.
-- API access is deny-by-default. Membership subjects come from the configured
-- OAuth2 token introspection issuer, never from client-supplied identity headers.

ALTER TABLE projects
    ADD COLUMN IF NOT EXISTS created_by_subject TEXT NOT NULL DEFAULT '';

DO $traceroot_creator_subject_constraint$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'ck_projects_created_by_subject'
    ) THEN
        ALTER TABLE projects
            ADD CONSTRAINT ck_projects_created_by_subject
            CHECK (length(created_by_subject) <= 256);
    END IF;
END;
$traceroot_creator_subject_constraint$;

CREATE TABLE IF NOT EXISTS project_memberships (
    project_id UUID NOT NULL REFERENCES projects(id),
    subject TEXT NOT NULL CHECK (length(subject) BETWEEN 1 AND 256),
    role TEXT NOT NULL CHECK (role IN ('OWNER','ADMIN','INVESTIGATOR','VIEWER','INGESTOR')),
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','SUSPENDED','REVOKED')),
    created_by_subject TEXT NOT NULL CHECK (length(created_by_subject) BETWEEN 1 AND 256),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, subject)
);

CREATE INDEX IF NOT EXISTS idx_project_memberships_subject_status
    ON project_memberships(subject, status, project_id);

CREATE INDEX IF NOT EXISTS idx_project_memberships_project_role
    ON project_memberships(project_id, role, status, subject);

CREATE TABLE IF NOT EXISTS project_membership_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL,
    subject TEXT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN ('GRANTED','ROLE_CHANGED','SUSPENDED','REVOKED','REACTIVATED')),
    previous_role TEXT,
    new_role TEXT,
    previous_status TEXT,
    new_status TEXT,
    actor_subject TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_project_membership_events_timeline
    ON project_membership_events(project_id, subject, occurred_at DESC, id);

COMMENT ON TABLE project_memberships IS
    'Project-scoped access control. subject is the verified OAuth2 issuer subject (or client:<client_id> for client credentials).';
COMMENT ON TABLE project_membership_events IS
    'Append-only audit history for project membership and role changes.';

CREATE OR REPLACE FUNCTION audit_project_membership_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    actor TEXT;
    event_kind TEXT;
BEGIN
    actor := COALESCE(
        NULLIF(current_setting('traceroot.actor_subject', true), ''),
        CASE WHEN TG_OP = 'INSERT' THEN NULLIF(NEW.created_by_subject, '') END,
        'db:' || current_user
    );

    IF TG_OP = 'INSERT' THEN
        INSERT INTO project_membership_events(
            project_id, subject, event_type, new_role, new_status, actor_subject
        ) VALUES (
            NEW.project_id, NEW.subject, 'GRANTED', NEW.role, NEW.status, actor
        );
        RETURN NEW;
    ELSIF TG_OP = 'UPDATE' THEN
        IF OLD.role IS NOT DISTINCT FROM NEW.role
           AND OLD.status IS NOT DISTINCT FROM NEW.status THEN
            RETURN NEW;
        END IF;
        IF OLD.role IS DISTINCT FROM NEW.role THEN
            event_kind := 'ROLE_CHANGED';
        ELSIF OLD.status IS DISTINCT FROM NEW.status AND NEW.status = 'REVOKED' THEN
            event_kind := 'REVOKED';
        ELSIF OLD.status IS DISTINCT FROM NEW.status AND NEW.status = 'SUSPENDED' THEN
            event_kind := 'SUSPENDED';
        ELSIF OLD.status IS DISTINCT FROM NEW.status AND NEW.status = 'ACTIVE' THEN
            event_kind := 'REACTIVATED';
        ELSE
            event_kind := 'ROLE_CHANGED';
        END IF;
        INSERT INTO project_membership_events(
            project_id, subject, event_type, previous_role, new_role,
            previous_status, new_status, actor_subject
        ) VALUES (
            NEW.project_id, NEW.subject, event_kind, OLD.role, NEW.role,
            OLD.status, NEW.status, actor
        );
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS trg_project_memberships_audit ON project_memberships;
CREATE TRIGGER trg_project_memberships_audit
AFTER INSERT OR UPDATE ON project_memberships
FOR EACH ROW EXECUTE FUNCTION audit_project_membership_change();

CREATE OR REPLACE FUNCTION protect_last_project_owner()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    remaining_owners BIGINT;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.role = 'OWNER' AND OLD.status = 'ACTIVE' THEN
            RAISE EXCEPTION 'project membership rows are revoked, not deleted';
        END IF;
        RAISE EXCEPTION 'project membership rows are revoked, not deleted';
    END IF;

    IF OLD.role = 'OWNER' AND OLD.status = 'ACTIVE'
       AND (NEW.role <> 'OWNER' OR NEW.status <> 'ACTIVE') THEN
        -- Serialize owner changes per project so two concurrent transactions
        -- cannot each remove the other's owner and leave no active owner.
        PERFORM 1 FROM projects WHERE id = OLD.project_id FOR UPDATE;
        SELECT count(*) INTO remaining_owners
        FROM project_memberships
        WHERE project_id = OLD.project_id
          AND subject <> OLD.subject
          AND role = 'OWNER'
          AND status = 'ACTIVE';
        IF remaining_owners = 0 THEN
            RAISE EXCEPTION 'project must retain at least one active owner';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_project_memberships_protect_owner ON project_memberships;
CREATE TRIGGER trg_project_memberships_protect_owner
BEFORE UPDATE OR DELETE ON project_memberships
FOR EACH ROW EXECUTE FUNCTION protect_last_project_owner();

CREATE OR REPLACE FUNCTION reject_project_membership_event_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'project_membership_events is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_project_membership_events_no_update ON project_membership_events;
CREATE TRIGGER trg_project_membership_events_no_update
BEFORE UPDATE OR DELETE ON project_membership_events
FOR EACH ROW EXECUTE FUNCTION reject_project_membership_event_mutation();

CREATE OR REPLACE FUNCTION assign_project_creator_as_owner()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF btrim(NEW.created_by_subject) <> '' THEN
        INSERT INTO project_memberships(
            project_id, subject, role, status, created_by_subject
        ) VALUES (
            NEW.id, NEW.created_by_subject, 'OWNER', 'ACTIVE', NEW.created_by_subject
        );
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_projects_assign_creator_owner ON projects;
CREATE TRIGGER trg_projects_assign_creator_owner
AFTER INSERT ON projects
FOR EACH ROW EXECUTE FUNCTION assign_project_creator_as_owner();
