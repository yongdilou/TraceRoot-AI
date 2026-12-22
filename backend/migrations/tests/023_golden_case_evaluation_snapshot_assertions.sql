-- PostgreSQL integration assertions for migration 023.
DO $traceroot_golden_case_snapshot_assertions$
DECLARE
  v_project_id UUID;
  v_investigation_id UUID;
  v_snapshot_id UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key, name)
  VALUES ('migration-023-golden-snapshot','Migration 023 golden snapshot')
  RETURNING id INTO v_project_id;

  INSERT INTO investigations(project_id,title,problem_statement)
  VALUES (v_project_id,'Golden evaluation snapshot','Exercise immutable evaluation snapshots.')
  RETURNING id INTO v_investigation_id;

  INSERT INTO golden_case_evaluation_snapshots(
    investigation_id,project_id,case_id,schema_version,manifest_version,manifest_sha256,
    evaluator_version,input_sha256,snapshot_sha256,evaluation_status,input_snapshot,evaluation_snapshot,
    assessment_revisions,evidence_fingerprints,actor_subject,request_id
  ) VALUES (
    v_investigation_id,v_project_id,'invoice-amount-recalculation',
    'traceroot.golden-case-evaluation-snapshot.v1','traceroot.golden-case.v1',repeat('a',64),
    'traceroot.golden-case-evaluator.v1',repeat('b',64),repeat('c',64),'INCONCLUSIVE',
    '{"report":{"case_id":"invoice-amount-recalculation"}}',
    '{"evaluation":{"status":"INCONCLUSIVE"}}',
    '[{"assessment_id":"00000000-0000-4000-8000-000000000001","revision_no":2}]'::jsonb,
    '[{"evidence_id":"00000000-0000-4000-8000-000000000002","content_hash":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"}]'::jsonb,
    'issuer|reviewer-1','migration-023-test'
  ) RETURNING id INTO v_snapshot_id;

  IF NOT EXISTS (
    SELECT 1 FROM golden_case_evaluation_snapshots
    WHERE id=v_snapshot_id AND investigation_id=v_investigation_id
      AND input_sha256=repeat('b',64) AND snapshot_sha256=repeat('c',64)
  ) THEN
    RAISE EXCEPTION 'snapshot was not persisted with its fingerprints';
  END IF;

  IF (SELECT input_snapshot FROM golden_case_evaluation_snapshots WHERE id=v_snapshot_id)
      <> '{"report":{"case_id":"invoice-amount-recalculation"}}' THEN
    RAISE EXCEPTION 'input snapshot bytes were not preserved exactly';
  END IF;
  IF (SELECT evaluation_snapshot FROM golden_case_evaluation_snapshots WHERE id=v_snapshot_id)
      <> '{"evaluation":{"status":"INCONCLUSIVE"}}' THEN
    RAISE EXCEPTION 'evaluation snapshot bytes were not preserved exactly';
  END IF;

  rejected := FALSE;
  BEGIN
    UPDATE golden_case_evaluation_snapshots
      SET evaluator_version='tampered' WHERE id=v_snapshot_id;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'evaluation snapshot allowed UPDATE'; END IF;

  rejected := FALSE;
  BEGIN
    DELETE FROM golden_case_evaluation_snapshots WHERE id=v_snapshot_id;
  EXCEPTION WHEN raise_exception THEN rejected := TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'evaluation snapshot allowed DELETE'; END IF;
END;
$traceroot_golden_case_snapshot_assertions$;
