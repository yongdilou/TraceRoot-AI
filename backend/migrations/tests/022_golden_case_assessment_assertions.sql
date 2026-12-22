-- PostgreSQL integration assertions for migration 022.
DO $traceroot_golden_case_assessment_assertions$
DECLARE
  v_project_id UUID;
  v_other_project_id UUID;
  v_investigation_id UUID;
  v_evidence_id UUID;
  v_stale_evidence_id UUID;
  v_other_evidence_id UUID;
  v_first_assessment_id UUID;
  v_second_assessment_id UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key, name) VALUES ('migration-022-case-check-a','Migration 022 case checks')
  RETURNING id INTO v_project_id;
  INSERT INTO projects (key, name) VALUES ('migration-022-case-check-b','Migration 022 other project')
  RETURNING id INTO v_other_project_id;

  INSERT INTO investigations(project_id,title,problem_statement)
  VALUES (v_project_id,'Golden case assessment','Exercise append-only check assessments.')
  RETURNING id INTO v_investigation_id;

  INSERT INTO evidence(project_id,evidence_type,source_locator,source_version,content_hash,taint_labels)
  VALUES (v_project_id,'GIT_BLOB','{"repository":"demo","path":"service.go"}'::jsonb,
    repeat('a',40),repeat('b',64),'["untrusted_repository_source"]'::jsonb)
  RETURNING id INTO v_evidence_id;

  INSERT INTO evidence(project_id,evidence_type,source_locator,source_version,content_hash,taint_labels)
  VALUES (v_other_project_id,'GIT_BLOB','{"repository":"other","path":"private.go"}'::jsonb,
    repeat('e',40),repeat('f',64),'["untrusted_repository_source"]'::jsonb)
  RETURNING id INTO v_other_evidence_id;

  INSERT INTO evidence(project_id,evidence_type,source_locator,source_version,content_hash,taint_labels,lifecycle_status)
  VALUES (v_project_id,'GIT_BLOB','{"repository":"demo","path":"old.go"}'::jsonb,
    repeat('c',40),repeat('d',64),'["untrusted_repository_source"]'::jsonb,'STALE')
  RETURNING id INTO v_stale_evidence_id;

  INSERT INTO golden_case_check_assessments(
    investigation_id,project_id,case_id,check_id,revision_no,status,rationale,actor_subject
  ) VALUES (
    v_investigation_id,v_project_id,'invoice-amount-recalculation','currency_minor_units',
    1,'PASS','Currency and minor unit scaling were checked against source records.','issuer|user-1'
  ) RETURNING id INTO v_first_assessment_id;

  INSERT INTO golden_case_check_assessment_evidence(
    assessment_id,project_id,evidence_id,relation_type,rationale
  ) VALUES (
    v_first_assessment_id,v_project_id,v_evidence_id,'SUPPORTS',
    'This pinned source snapshot supports the recorded check result.'
  );

  INSERT INTO golden_case_check_assessments(
    investigation_id,project_id,case_id,check_id,revision_no,supersedes_assessment_id,status,rationale,actor_subject
  ) VALUES (
    v_investigation_id,v_project_id,'invoice-amount-recalculation','currency_minor_units',
    2,v_first_assessment_id,'UNKNOWN','Earlier assessment requires renewed verification.','issuer|user-2'
  ) RETURNING id INTO v_second_assessment_id;

  IF NOT EXISTS (
    SELECT 1 FROM golden_case_check_assessments
    WHERE id=v_second_assessment_id AND revision_no=2 AND supersedes_assessment_id=v_first_assessment_id
  ) THEN
    RAISE EXCEPTION 'superseding revision was not recorded';
  END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO golden_case_check_assessments(
      investigation_id,project_id,case_id,check_id,revision_no,supersedes_assessment_id,status,rationale,actor_subject
    ) VALUES (
      v_investigation_id,v_project_id,'invoice-amount-recalculation','currency_minor_units',
      3,v_second_assessment_id,'PASS','Attempt to declare PASS without supporting evidence.','issuer|user-3'
    );
    SET CONSTRAINTS ALL IMMEDIATE;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  SET CONSTRAINTS ALL DEFERRED;
  IF NOT rejected THEN RAISE EXCEPTION 'PASS without SUPPORTS evidence was accepted'; END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO golden_case_check_assessments(
      investigation_id,project_id,case_id,check_id,revision_no,supersedes_assessment_id,status,rationale,actor_subject
    ) VALUES (
      v_investigation_id,v_project_id,'invoice-amount-recalculation','currency_minor_units',
      3,v_first_assessment_id,'PASS','Attempt to branch from a stale assessment revision.','issuer|user-3'
    );
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'revision chain accepted a non-latest supersedes pointer'; END IF;

  rejected := FALSE;
  BEGIN
    UPDATE golden_case_check_assessments SET rationale='rewrite historical assessment' WHERE id=v_first_assessment_id;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'assessment history allowed UPDATE'; END IF;

  rejected := FALSE;
  BEGIN
    DELETE FROM golden_case_check_assessments WHERE id=v_first_assessment_id;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'assessment history allowed DELETE'; END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO golden_case_check_assessment_evidence(
      assessment_id,project_id,evidence_id,relation_type,rationale
    ) VALUES (
      v_second_assessment_id,v_project_id,v_stale_evidence_id,'CONTEXTUALIZES',
      'This stale snapshot is not current supporting evidence.'
    );
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'inactive evidence was accepted'; END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO golden_case_check_assessment_evidence(
      assessment_id,project_id,evidence_id,relation_type,rationale
    ) VALUES (
      v_second_assessment_id,v_project_id,v_other_evidence_id,'SUPPORTS',
      'Cross-project evidence cannot be attached to a different tenant assessment.'
    );
  EXCEPTION WHEN foreign_key_violation OR raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'cross-project evidence was accepted'; END IF;

  IF NOT EXISTS (
    SELECT 1 FROM golden_case_check_assessment_evidence
    WHERE assessment_id=v_first_assessment_id AND evidence_id=v_evidence_id
  ) THEN RAISE EXCEPTION 'evidence link was not persisted'; END IF;
END;
$traceroot_golden_case_assessment_assertions$;
