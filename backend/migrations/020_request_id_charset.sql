-- TraceRoot AI V2.7: constrain newly written request correlation labels.
-- NOT VALID preserves any legacy values written by an earlier 019 deployment,
-- while PostgreSQL enforces the constraint for every new or updated row.

ALTER TABLE project_membership_events
    DROP CONSTRAINT IF EXISTS ck_project_membership_events_request_id;

ALTER TABLE project_membership_events
    ADD CONSTRAINT ck_project_membership_events_request_id
    CHECK (
        request_id IS NULL
        OR (
            length(request_id) BETWEEN 1 AND 128
            AND request_id !~ '[^A-Za-z0-9._:-]'
        )
    ) NOT VALID;
