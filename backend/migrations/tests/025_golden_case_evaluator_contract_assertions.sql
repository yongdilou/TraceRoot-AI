-- PostgreSQL assertions for migration 025 evaluator contract identity.
DO $traceroot_evaluator_contract_assertions$
DECLARE
  v_project_id UUID;
  v_investigation_id UUID;
  v_snapshot_id UUID;
  v_reevaluation_id UUID;
  rejected BOOLEAN;
  v_contract_sha TEXT := repeat('a',64);
BEGIN
  INSERT INTO golden_case_evaluator_contracts(
    contract_sha256,evaluator_version,implementation_revision,manifest_schema_version,
    evaluation_schema_version,manifest_catalog_sha256,descriptor
  ) VALUES (
    v_contract_sha,'traceroot.golden-case-evaluator.v1','1',
    'traceroot.golden-case.v1','traceroot.golden-case-evaluation.v1',
    repeat('b',64),
    '{"schema_version":"traceroot.golden-case-evaluator-contract.v1","implementation_revision":"1"}'
  );

  IF NOT EXISTS (
    SELECT 1 FROM golden_case_evaluator_contracts
    WHERE contract_sha256=v_contract_sha
      AND implementation_revision='1'
      AND manifest_catalog_sha256=repeat('b',64)
  ) THEN
    RAISE EXCEPTION 'evaluator contract identity was not registered';
  END IF;

  rejected := FALSE;
  BEGIN
    UPDATE golden_case_evaluator_contracts
      SET implementation_revision='2' WHERE contract_sha256=v_contract_sha;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'evaluator contract registry allowed UPDATE'; END IF;

  rejected := FALSE;
  BEGIN
    DELETE FROM golden_case_evaluator_contracts WHERE contract_sha256=v_contract_sha;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'evaluator contract registry allowed DELETE'; END IF;

  INSERT INTO projects (key,name)
  VALUES ('migration-025-evaluator-contract','Migration 025 evaluator contract')
  RETURNING id INTO v_project_id;

  INSERT INTO investigations(project_id,title,problem_statement)
  VALUES (v_project_id,'Evaluator identity','Verify snapshot-to-evaluator contract linkage.')
  RETURNING id INTO v_investigation_id;

  INSERT INTO golden_case_evaluation_snapshots(
    investigation_id,project_id,case_id,schema_version,manifest_version,manifest_sha256,
    evaluator_version,evaluator_contract_sha256,evaluator_implementation_revision,
    evaluator_manifest_catalog_sha256,evaluator_source_revision,evaluator_source_dirty,
    evaluator_go_version,evaluator_platform,input_sha256,snapshot_sha256,evaluation_status,
    input_snapshot,evaluation_snapshot,assessment_revisions,evidence_fingerprints,actor_subject,request_id
  ) VALUES (
    v_investigation_id,v_project_id,'invoice-amount-recalculation',
    'traceroot.golden-case-evaluation-snapshot.v1','traceroot.golden-case.v1',repeat('c',64),
    'traceroot.golden-case-evaluator.v1',v_contract_sha,'1',repeat('b',64),
    repeat('d',40),'false','go1.24.0','linux/amd64',
    repeat('e',64),repeat('f',64),'INCONCLUSIVE',
    '{"report":{"case_id":"invoice-amount-recalculation"}}',
    '{"evaluation":{"status":"INCONCLUSIVE"}}',
    '[]'::jsonb,'[]'::jsonb,'issuer|reviewer-1','migration-025-snapshot'
  ) RETURNING id INTO v_snapshot_id;

  INSERT INTO golden_case_evaluation_reevaluations(
    investigation_id,project_id,snapshot_id,source_snapshot_sha256,manifest_sha256,
    evaluator_version,evaluator_contract_sha256,evaluator_implementation_revision,
    evaluator_manifest_catalog_sha256,evaluator_source_revision,evaluator_source_dirty,
    evaluator_go_version,evaluator_platform,evaluation_status,result_sha256,
    evaluation_result,reason,actor_subject,request_id
  ) VALUES (
    v_investigation_id,v_project_id,v_snapshot_id,repeat('f',64),repeat('c',64),
    'traceroot.golden-case-evaluator.v1',v_contract_sha,'1',repeat('b',64),
    repeat('d',40),'false','go1.24.0','linux/amd64',
    'INCONCLUSIVE',repeat('1',64),'{"status":"INCONCLUSIVE"}',
    'Re-evaluate this snapshot with the registered evaluator contract.','issuer|reviewer-2','migration-025-reevaluation'
  ) RETURNING id INTO v_reevaluation_id;

  IF NOT EXISTS (
    SELECT 1 FROM golden_case_evaluation_reevaluations
    WHERE id=v_reevaluation_id AND evaluator_contract_sha256=v_contract_sha
      AND snapshot_id=v_snapshot_id
  ) THEN
    RAISE EXCEPTION 're-evaluation did not retain its evaluator contract identity';
  END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO golden_case_evaluation_snapshots(
      investigation_id,project_id,case_id,schema_version,manifest_version,manifest_sha256,
      evaluator_version,evaluator_contract_sha256,input_sha256,snapshot_sha256,evaluation_status,
      input_snapshot,evaluation_snapshot,assessment_revisions,evidence_fingerprints,actor_subject
    ) VALUES (
      v_investigation_id,v_project_id,'invoice-amount-recalculation',
      'traceroot.golden-case-evaluation-snapshot.v1','traceroot.golden-case.v1',repeat('c',64),
      'traceroot.golden-case-evaluator.v1',repeat('9',64),repeat('e',64),repeat('f',64),'INCONCLUSIVE',
      '{"report":{"case_id":"invoice-amount-recalculation"}}',
      '{"evaluation":{"status":"INCONCLUSIVE"}}','[]'::jsonb,'[]'::jsonb,'issuer|reviewer-3'
    );
  EXCEPTION WHEN foreign_key_violation THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'snapshot accepted an unregistered evaluator contract'; END IF;
END;
$traceroot_evaluator_contract_assertions$;
