-- Run after migration 019 in the disposable CI database.
DO $traceroot_project_membership_request_id_assertions$
DECLARE
    v_project_id UUID := gen_random_uuid();
    project_key TEXT := 'membership-request-id-test-' || gen_random_uuid()::text;
    owner_subject TEXT := 'request-id-owner-' || gen_random_uuid()::text;
    member_subject TEXT := 'request-id-member-' || gen_random_uuid()::text;
    grant_request_id TEXT := 'req-grant-' || gen_random_uuid()::text;
    change_request_id TEXT := 'req-change-' || gen_random_uuid()::text;
    revoke_request_id TEXT := 'req-revoke-' || gen_random_uuid()::text;
    stored_request_id TEXT;
BEGIN
    INSERT INTO projects(id, key, name, created_by_subject)
    VALUES (v_project_id, project_key, 'Membership request id test', owner_subject);

    PERFORM set_config('traceroot.actor_subject', owner_subject, true);
    PERFORM set_config('traceroot.request_id', grant_request_id, true);
    INSERT INTO project_memberships(project_id, subject, role, status, created_by_subject)
    VALUES (v_project_id, member_subject, 'VIEWER', 'ACTIVE', owner_subject);

    SELECT request_id INTO stored_request_id
    FROM project_membership_events
    WHERE project_id = v_project_id AND subject = member_subject AND event_type = 'GRANTED';
    IF stored_request_id IS DISTINCT FROM grant_request_id THEN
        RAISE EXCEPTION 'grant audit request id mismatch: %', stored_request_id;
    END IF;

    PERFORM set_config('traceroot.actor_subject', owner_subject, true);
    PERFORM set_config('traceroot.request_id', change_request_id, true);
    UPDATE project_memberships
    SET role = 'INVESTIGATOR', updated_at = now()
    WHERE project_id = v_project_id AND subject = member_subject;

    SELECT request_id INTO stored_request_id
    FROM project_membership_events
    WHERE project_id = v_project_id AND subject = member_subject AND event_type = 'ROLE_CHANGED';
    IF stored_request_id IS DISTINCT FROM change_request_id THEN
        RAISE EXCEPTION 'role-change audit request id mismatch: %', stored_request_id;
    END IF;

    PERFORM set_config('traceroot.actor_subject', owner_subject, true);
    PERFORM set_config('traceroot.request_id', revoke_request_id, true);
    UPDATE project_memberships
    SET status = 'REVOKED', updated_at = now()
    WHERE project_id = v_project_id AND subject = member_subject;

    SELECT request_id INTO stored_request_id
    FROM project_membership_events
    WHERE project_id = v_project_id AND subject = member_subject AND event_type = 'REVOKED';
    IF stored_request_id IS DISTINCT FROM revoke_request_id THEN
        RAISE EXCEPTION 'revoke audit request id mismatch: %', stored_request_id;
    END IF;

    -- Legacy events remain readable with a NULL request ID; no fabricated
    -- correlation identifier is assigned during this additive migration.
    IF EXISTS (
        SELECT 1 FROM project_membership_events
        WHERE project_id = v_project_id AND subject = owner_subject
          AND request_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'project creator event unexpectedly inherited a member mutation request id';
    END IF;
END;
$traceroot_project_membership_request_id_assertions$;
