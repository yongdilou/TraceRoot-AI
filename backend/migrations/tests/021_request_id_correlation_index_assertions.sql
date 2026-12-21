-- Run after migration 021 in the disposable CI database.
DO $traceroot_request_id_correlation_index_assertions$
BEGIN
    IF to_regclass('idx_claim_events_request_id_time') IS NULL THEN
        RAISE EXCEPTION 'Claim request ID lookup index is missing';
    END IF;
    IF to_regclass('idx_investigation_events_request_id_time') IS NULL THEN
        RAISE EXCEPTION 'Investigation request ID lookup index is missing';
    END IF;
    IF to_regclass('idx_project_membership_events_request_id') IS NULL THEN
        RAISE EXCEPTION 'Project membership request ID lookup index is missing';
    END IF;
END;
$traceroot_request_id_correlation_index_assertions$;
