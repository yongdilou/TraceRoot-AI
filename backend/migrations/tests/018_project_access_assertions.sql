-- Run after migration 018 in the disposable CI database.
DO $traceroot_project_access_assertions$
DECLARE
    v_project_id UUID := gen_random_uuid();
    project_key TEXT := 'project-access-test-' || gen_random_uuid()::text;
    owner_subject TEXT := 'test-owner-' || gen_random_uuid()::text;
    member_subject TEXT := 'test-viewer-' || gen_random_uuid()::text;
    member_actor_subject TEXT := 'test-membership-admin-' || gen_random_uuid()::text;
    owner_role TEXT;
    member_status TEXT;
    audit_count BIGINT;
BEGIN
    INSERT INTO projects(id, key, name, created_by_subject)
    VALUES (v_project_id, project_key, 'Project access test', owner_subject);

    SELECT role INTO owner_role
    FROM project_memberships
    WHERE project_memberships.project_id = v_project_id AND subject = owner_subject AND status = 'ACTIVE';
    IF owner_role IS DISTINCT FROM 'OWNER' THEN
        RAISE EXCEPTION 'project creator was not granted OWNER: %', owner_role;
    END IF;

    INSERT INTO project_memberships(project_id, subject, role, status, created_by_subject)
    VALUES (v_project_id, member_subject, 'VIEWER', 'ACTIVE', owner_subject);

    -- Model an authenticated project administrator performing a role change.
    PERFORM set_config('traceroot.actor_subject', member_actor_subject, true);
    UPDATE project_memberships
    SET role = 'INVESTIGATOR', updated_at = now()
    WHERE project_memberships.project_id = v_project_id AND subject = member_subject;

    -- Record the revocation under the authenticated owner, not the database role.
    PERFORM set_config('traceroot.actor_subject', owner_subject, true);
    UPDATE project_memberships
    SET status = 'REVOKED', updated_at = now()
    WHERE project_memberships.project_id = v_project_id AND subject = member_subject;

    SELECT status INTO member_status
    FROM project_memberships
    WHERE project_memberships.project_id = v_project_id AND subject = member_subject;
    IF member_status IS DISTINCT FROM 'REVOKED' THEN
        RAISE EXCEPTION 'membership revocation was not persisted';
    END IF;

    -- Replaying the same persisted state must not create a misleading audit event.
    UPDATE project_memberships
    SET status = 'REVOKED', updated_at = updated_at
    WHERE project_memberships.project_id = v_project_id AND subject = member_subject;

    SELECT count(*) INTO audit_count
    FROM project_membership_events
    WHERE project_membership_events.project_id = v_project_id AND subject = member_subject;
    IF audit_count <> 3 THEN
        RAISE EXCEPTION 'membership grant/role-change/revoke audit count mismatch or no-op event was appended: %', audit_count;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM project_membership_events
        WHERE project_membership_events.project_id = v_project_id
          AND subject = member_subject
          AND event_type = 'GRANTED'
          AND previous_role IS NULL
          AND new_role = 'VIEWER'
          AND previous_status IS NULL
          AND new_status = 'ACTIVE'
          AND actor_subject = owner_subject
    ) THEN
        RAISE EXCEPTION 'membership grant audit must preserve target role, status and authenticated creator';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM project_membership_events
        WHERE project_membership_events.project_id = v_project_id
          AND subject = member_subject
          AND event_type = 'ROLE_CHANGED'
          AND previous_role = 'VIEWER'
          AND new_role = 'INVESTIGATOR'
          AND previous_status = 'ACTIVE'
          AND new_status = 'ACTIVE'
          AND actor_subject = member_actor_subject
    ) THEN
        RAISE EXCEPTION 'membership role-change audit must preserve old/new roles and authenticated actor';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM project_membership_events
        WHERE project_membership_events.project_id = v_project_id
          AND subject = member_subject
          AND event_type = 'REVOKED'
          AND previous_role = 'INVESTIGATOR'
          AND new_role = 'INVESTIGATOR'
          AND previous_status = 'ACTIVE'
          AND new_status = 'REVOKED'
          AND actor_subject = owner_subject
    ) THEN
        RAISE EXCEPTION 'membership revoke audit must preserve previous role, status and authenticated actor';
    END IF;

    BEGIN
        UPDATE project_memberships
        SET status = 'REVOKED'
        WHERE project_memberships.project_id = v_project_id AND subject = owner_subject;
        RAISE EXCEPTION 'expected last active owner protection';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'project must retain at least one active owner' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        DELETE FROM project_memberships
        WHERE project_memberships.project_id = v_project_id AND subject = member_subject;
        RAISE EXCEPTION 'expected membership delete protection';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'project membership rows are revoked, not deleted' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        UPDATE project_membership_events
        SET event_type = 'ROLE_CHANGED'
        WHERE project_membership_events.project_id = v_project_id AND subject = member_subject;
        RAISE EXCEPTION 'expected membership event immutability';
    EXCEPTION WHEN raise_exception THEN
        IF SQLERRM <> 'project_membership_events is append-only' THEN
            RAISE;
        END IF;
    END;
END;
$traceroot_project_access_assertions$;
