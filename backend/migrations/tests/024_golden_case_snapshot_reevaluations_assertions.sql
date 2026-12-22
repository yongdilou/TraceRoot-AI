-- PostgreSQL assertions for migration 024 historical snapshot re-evaluations.
DO $traceroot_snapshot_reevaluations$
DECLARE
  v_project_id UUID;
  v_investigation_id UUID;
  v_other_investigation_id UUID;
  v_snapshot_id UUID;
  v_reevaluation_id UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key, name)
  VALUES ('migration-024-snapshot-reevaluation','Migration 024 snapshot re-evaluation')
  RETURNING id INTO v_project_id;

  INSERT INTO investigations(project_id,title,problem_statement)
  VALUES (v_project_id,'Historical snapshot replay','Verify append-only historical re-evaluation records.')
  RETURNING id INTO v_investigation_id;

  INSERT INTO investigations(project_id,title,problem_statement)
  VALUES (v_project_id,'Other investigation','Ensure snapshot references cannot cross investigations.')
  RETURNING id INTO v_other_investigation_id;

  INSERT INTO golden_case_evaluation_snapshots(
    investigation_id,project_id,case_id,schema_version,manifest_version,manifest_sha256,
    evaluator_version,input_sha256,snapshot_sha256,evaluation_status,input_snapshot,evaluation_snapshot,
    assessment_revisions,evidence_fingerprints,actor_subject,request_id
  ) VALUES (
    v_investigation_id,v_project_id,'invoice-amount-recalculation',
    'traceroot.golden-case-evaluation-snapshot.v1','traceroot.golden-case.v1',repeat('a',64),
    'traceroot.golden-case-evaluator.v1',repeat('b',64),repeat('c',64),'INCONCLUSIVE',
    '{"schema_version":"traceroot.golden-case-evaluation-input.v1","manifest":{},"report":{}}',
    '{"evaluation":{"status":"INCONCLUSIVE"}}',
    '[]'::jsonb,'[]'::jsonb,'issuer|reviewer-1','migration-024-source'
  ) RETURNING id INTO v_snapshot_id;

  INSERT INTO golden_case_evaluation_reevaluations(
    investigation_id,project_id,snapshot_id,source_snapshot_sha256,manifest_sha256,
    evaluator_version,evaluation_status,result_sha256,evaluation_result,reason,actor_subject,request_id
  ) VALUES (
    v_investigation_id,v_project_id,v_snapshot_id,repeat('c',64),repeat('a',64),
    'traceroot.golden-case-evaluator.v1','INCONCLUSIVE',repeat('d',64),
    '{"schema_version":"traceroot.golden-case-evaluation.v1","status":"INCONCLUSIVE"}',
    'Re-run this source snapshot under the pinned evaluator version.','issuer|reviewer-2','migration-024-replay'
  ) RETURNING id INTO v_reevaluation_id;

  IF NOT EXISTS (
    SELECT 1 FROM golden_case_evaluation_reevaluations
    WHERE id=v_reevaluation_id AND snapshot_id=v_snapshot_id
      AND source_snapshot_sha256=repeat('c',64)
      AND evaluation_status='INCONCLUSIVE'
  ) THEN
    RAISE EXCEPTION 'historical snapshot re-evaluation was not persisted';
  END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO golden_case_evaluation_reevaluations(
      investigation_id,project_id,snapshot_id,source_snapshot_sha256,manifest_sha256,
      evaluator_version,evaluation_status,result_sha256,evaluation_result,reason,actor_subject,request_id
    ) VALUES (
      v_other_investigation_id,v_project_id,v_snapshot_id,repeat('c',64),repeat('a',64),
      'traceroot.golden-case-evaluator.v1','INCONCLUSIVE',repeat('e',64),
      '{"schema_version":"traceroot.golden-case-evaluation.v1","status":"INCONCLUSIVE"}',
      'This cross-investigation reference must fail its composite foreign key.','issuer|reviewer-3','migration-024-cross-scope'
    );
  EXCEPTION WHEN foreign_key_violation THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'reevaluation accepted a snapshot from another investigation'; END IF;

  rejected := FALSE;
  BEGIN
    UPDATE golden_case_evaluation_reevaluations
      SET evaluation_status='READY_FOR_HUMAN_REVIEW'
      WHERE id=v_reevaluation_id;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'snapshot re-evaluation allowed UPDATE'; END IF;

  rejected := FALSE;
  BEGIN
    DELETE FROM golden_case_evaluation_reevaluations WHERE id=v_reevaluation_id;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'snapshot re-evaluation allowed DELETE'; END IF;
END;
$traceroot_snapshot_reevaluations$;
