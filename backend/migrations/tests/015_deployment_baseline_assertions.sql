-- PostgreSQL integration assertions for migration 015.
DO $traceroot_assertions$
DECLARE
  project_a UUID;
  project_b UUID;
  repository_a UUID;
  evidence_a UUID;
  batch_a UUID;
  baseline_a UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key,name) VALUES ('migration-015-project-a','Migration 015 Project A') RETURNING id INTO project_a;
  INSERT INTO projects (key,name) VALUES ('migration-015-project-b','Migration 015 Project B') RETURNING id INTO project_b;
  INSERT INTO repositories (project_id,name,remote_ref,default_branch)
  VALUES (project_a,'orders','https://github.com/example/orders','main')
  RETURNING id INTO repository_a;

  INSERT INTO deployment_baselines (
    project_id,repository_id,environment,deployment_id,commit_sha,source_kind,
    trust_status,attestation_note,actor_type,actor_id,record_hash
  ) VALUES (
    project_a,repository_a,'production','deploy-015-a',repeat('a',40),
    'MANUAL_DECLARATION','ANONYMOUS_DECLARATION',
    'Operator supplied this commit from the deployment record.',
    'ANONYMOUS','',repeat('b',64)
  ) RETURNING id INTO baseline_a;

  IF NOT EXISTS (
    SELECT 1 FROM deployment_baselines
    WHERE id=baseline_a AND trust_status='ANONYMOUS_DECLARATION'
      AND actor_type='ANONYMOUS' AND actor_id=''
  ) THEN
    RAISE EXCEPTION 'manual deployment declaration trust metadata was not preserved';
  END IF;

  INSERT INTO evidence (project_id,evidence_type,content_hash,taint_labels)
  VALUES (project_a,'OTEL_TRACE',repeat('c',64),'["untrusted_runtime_telemetry"]'::jsonb)
  RETURNING id INTO evidence_a;

  INSERT INTO runtime_trace_batches (project_id,evidence_id,protocol,span_count)
  VALUES (project_a,evidence_a,'OTLP_HTTP_JSON',1)
  RETURNING id INTO batch_a;

  INSERT INTO runtime_spans (
    batch_id,project_id,trace_id,span_id,service_name,service_version,deployment_id,
    environment,commit_sha,operation_name,span_kind,status_code,start_time,end_time,duration_ns
  ) VALUES (
    batch_a,project_a,repeat('1',32),repeat('2',16),'orders','v1','deploy-015-b',
    'production',repeat('d',40),'GET /orders',2,1,now(),now(),0
  );

  INSERT INTO deployment_baselines (
    project_id,repository_id,environment,deployment_id,commit_sha,source_kind,
    trust_status,evidence_id,attestation_note,actor_type,actor_id,record_hash
  ) VALUES (
    project_a,repository_a,'production','deploy-015-b',repeat('d',40),
    'OTEL_REPORTED','UNVERIFIED_TELEMETRY',evidence_a,
    'Runtime spans reported this exact commit and deployment identifier.',
    'ANONYMOUS','',repeat('e',64)
  );

  rejected:=FALSE;
  BEGIN
    INSERT INTO deployment_baselines (
      project_id,repository_id,environment,deployment_id,commit_sha,source_kind,
      trust_status,evidence_id,attestation_note,actor_type,actor_id,record_hash
    ) VALUES (
      project_a,repository_a,'production','deploy-015-mismatch',repeat('f',40),
      'OTEL_REPORTED','UNVERIFIED_TELEMETRY',evidence_a,
      'This record deliberately disagrees with the source telemetry.',
      'ANONYMOUS','',repeat('a',64)
    );
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'mismatching OTel deployment tuple was accepted'; END IF;

  rejected:=FALSE;
  BEGIN
    INSERT INTO deployment_baselines (
      project_id,repository_id,environment,deployment_id,commit_sha,source_kind,
      trust_status,attestation_note,actor_type,actor_id,record_hash
    ) VALUES (
      project_b,repository_a,'production','cross-project',repeat('a',40),
      'MANUAL_DECLARATION','ANONYMOUS_DECLARATION',
      'Cross-project repository reference must be rejected.',
      'ANONYMOUS','',repeat('b',64)
    );
  EXCEPTION WHEN foreign_key_violation OR raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'cross-project deployment baseline was accepted'; END IF;

  rejected:=FALSE;
  BEGIN
    UPDATE deployment_baselines SET attestation_note='rewritten note' WHERE id=baseline_a;
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'deployment baseline allowed UPDATE'; END IF;

  rejected:=FALSE;
  BEGIN
    DELETE FROM deployment_baselines WHERE id=baseline_a;
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'deployment baseline allowed DELETE'; END IF;
END;
$traceroot_assertions$;
