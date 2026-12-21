-- TraceRoot V2.6: correlate membership audit events with the originating HTTP request.
-- Request IDs are correlation metadata, not authentication or cryptographic provenance.

ALTER TABLE project_membership_events
    ADD COLUMN IF NOT EXISTS request_id TEXT;

CREATE INDEX IF NOT EXISTS idx_project_membership_events_request_id
    ON project_membership_events(request_id, occurred_at DESC)
    WHERE request_id IS NOT NULL;

DO $traceroot_membership_event_request_id_constraint$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'ck_project_membership_events_request_id'
    ) THEN
        ALTER TABLE project_membership_events
            ADD CONSTRAINT ck_project_membership_events_request_id
            CHECK (request_id IS NULL OR length(request_id) <= 128);
    END IF;
END;
$traceroot_membership_event_request_id_constraint$;

CREATE OR REPLACE FUNCTION audit_project_membership_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    actor TEXT;
    event_kind TEXT;
    correlation_id TEXT;
BEGIN
    actor := COALESCE(
        NULLIF(current_setting('traceroot.actor_subject', true), ''),
        CASE WHEN TG_OP = 'INSERT' THEN NULLIF(NEW.created_by_subject, '') END,
        'db:' || current_user
    );
    correlation_id := NULLIF(current_setting('traceroot.request_id', true), '');

    IF correlation_id IS NOT NULL AND length(correlation_id) > 128 THEN
        RAISE EXCEPTION 'membership audit request id exceeds 128 characters';
    END IF;

    IF TG_OP = 'INSERT' THEN
        INSERT INTO project_membership_events(
            project_id, subject, event_type, new_role, new_status,
            actor_subject, request_id
        ) VALUES (
            NEW.project_id, NEW.subject, 'GRANTED', NEW.role, NEW.status,
            actor, correlation_id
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
            previous_status, new_status, actor_subject, request_id
        ) VALUES (
            NEW.project_id, NEW.subject, event_kind, OLD.role, NEW.role,
            OLD.status, NEW.status, actor, correlation_id
        );
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$;
