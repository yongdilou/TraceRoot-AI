-- Run after migration 020 in the disposable CI database.
-- Invalid correlation labels must not create membership changes or audit rows.
DO $traceroot_request_id_charset_assertions$
DECLARE
    v_project_id UUID := gen_random_uuid();
    project_key TEXT := 'request-id-charset-test-' || gen_random_uuid()::text;
    owner_subject TEXT := 'request-id-charset-owner-' || gen_random_uuid()::text;
    unsafe_subject TEXT := 'request-id-charset-member-' || gen_random_uuid()::text;
    rejected BOOLEAN;
BEGIN
    INSERT INTO projects(id, key, name, created_by_subject)
    VALUES (v_project_id, project_key, 'Request ID charset test', owner_subject);

    PERFORM set_config('traceroot.actor_subject', owner_subject, true);

    rejected := FALSE;
    BEGIN
        PERFORM set_config('traceroot.request_id', 'request id with spaces', true);
        INSERT INTO project_memberships(project_id, subject, role, status, created_by_subject)
        VALUES (v_project_id, unsafe_subject, 'VIEWER', 'ACTIVE', owner_subject);
    EXCEPTION WHEN check_violation THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'request ID containing spaces was accepted';
    END IF;
    IF EXISTS (
        SELECT 1 FROM project_memberships
        WHERE project_id = v_project_id AND subject = unsafe_subject
    ) THEN
        RAISE EXCEPTION 'membership row survived rejected audit correlation value';
    END IF;

    rejected := FALSE;
    BEGIN
        PERFORM set_config('traceroot.request_id', 'request' || chr(10) || 'forged', true);
        INSERT INTO project_memberships(project_id, subject, role, status, created_by_subject)
        VALUES (v_project_id, unsafe_subject, 'VIEWER', 'ACTIVE', owner_subject);
    EXCEPTION WHEN check_violation THEN
        rejected := TRUE;
    END;
    IF NOT rejected THEN
        RAISE EXCEPTION 'request ID containing a newline was accepted';
    END IF;
    IF EXISTS (
        SELECT 1 FROM project_memberships
        WHERE project_id = v_project_id AND subject = unsafe_subject
    ) THEN
        RAISE EXCEPTION 'membership row survived rejected newline correlation value';
    END IF;
END;
$traceroot_request_id_charset_assertions$;
