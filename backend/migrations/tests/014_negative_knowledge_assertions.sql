-- PostgreSQL integration assertions for migration 014.
DO $traceroot_assertions$
DECLARE
  project_a UUID;
  project_b UUID;
  knowledge_id UUID;
  evidence_active UUID;
  evidence_stale UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key,name) VALUES ('migration-014-test-a','Migration 014 Test A') RETURNING id INTO project_a;
  INSERT INTO projects (key,name) VALUES ('migration-014-test-b','Migration 014 Test B') RETURNING id INTO project_b;

  INSERT INTO evidence (project_id,evidence_type,content_hash,taint_labels)
  VALUES (project_a,'TEST_EVIDENCE',repeat('a',64),'["untrusted_runtime_log"]'::jsonb)
  RETURNING id INTO evidence_active;
  INSERT INTO evidence (project_id,evidence_type,content_hash,lifecycle_status)
  VALUES (project_a,'TEST_EVIDENCE',repeat('b',64),'STALE')
  RETURNING id INTO evidence_stale;

  INSERT INTO negative_knowledge (
    project_id,category,statement,scope,conditions,owner,evidence_ids,invalidation_conditions
  ) VALUES (
    project_a,'FALSE_POSITIVE',
    'The cache fallback is not responsible for the observed invoice mismatch.',
    '{"service":"invoice"}'::jsonb,'{"commit":"aaaaaaaa"}'::jsonb,'test-owner',
    jsonb_build_array(evidence_active),
    '["A deployed commit change modifies the inspected branch."]'::jsonb
  ) RETURNING id INTO knowledge_id;

  INSERT INTO negative_knowledge_evidence (
    negative_knowledge_id,project_id,evidence_id,relation_type,rationale
  ) VALUES (knowledge_id,project_a,evidence_active,'SUPPORTS','This log row matches the exact test inputs and excludes the candidate path.');

  INSERT INTO negative_knowledge_events (
    negative_knowledge_id,project_id,sequence_no,event_type,actor_type,actor_id,payload,
    previous_event_hash,event_hash
  ) VALUES (
    knowledge_id,project_a,1,'CREATED','ANONYMOUS','',
    '{"category":"FALSE_POSITIVE","statement":"The cache fallback is not responsible."}'::jsonb,
    NULL,repeat('c',64)
  );

  IF NOT EXISTS (
    SELECT 1 FROM negative_knowledge_events
    WHERE negative_knowledge_id=knowledge_id AND sequence_no=1 AND event_type='CREATED'
  ) THEN
    RAISE EXCEPTION 'negative knowledge creation event was not persisted';
  END IF;

  rejected:=FALSE;
  BEGIN
    INSERT INTO negative_knowledge_evidence (
      negative_knowledge_id,project_id,evidence_id,relation_type,rationale
    ) VALUES (knowledge_id,project_a,evidence_stale,'SUPPORTS','This stale record is not valid support.');
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'inactive evidence was accepted for negative knowledge'; END IF;

  rejected:=FALSE;
  BEGIN
    INSERT INTO negative_knowledge_evidence (
      negative_knowledge_id,project_id,evidence_id,relation_type,rationale
    ) VALUES (knowledge_id,project_b,evidence_active,'SUPPORTS','This cross-project link must be rejected.');
  EXCEPTION WHEN foreign_key_violation OR raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'cross-project negative knowledge evidence was accepted'; END IF;

  rejected:=FALSE;
  BEGIN
    INSERT INTO negative_knowledge_events (
      negative_knowledge_id,project_id,sequence_no,event_type,actor_type,payload,
      previous_event_hash,event_hash
    ) VALUES (knowledge_id,project_a,3,'INVALIDATED','ANONYMOUS',
      '{"reason":"A source version has changed and the exclusion is no longer valid."}'::jsonb,
      repeat('c',64),repeat('d',64));
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'non-contiguous negative knowledge event sequence was accepted'; END IF;

  INSERT INTO negative_knowledge_events (
    negative_knowledge_id,project_id,sequence_no,event_type,actor_type,payload,
    previous_event_hash,event_hash
  ) VALUES (
    knowledge_id,project_a,2,'INVALIDATED','ANONYMOUS',
    '{"reason":"The source version changed and this exclusion must no longer be reused."}'::jsonb,
    repeat('c',64),repeat('d',64)
  );

  rejected:=FALSE;
  BEGIN
    INSERT INTO negative_knowledge_events (
      negative_knowledge_id,project_id,sequence_no,event_type,actor_type,payload,
      previous_event_hash,event_hash
    ) VALUES (
      knowledge_id,project_a,3,'INVALIDATED','ANONYMOUS',
      '{"reason":"A repeated invalidation should be refused."}'::jsonb,
      repeat('d',64),repeat('e',64)
    );
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'negative knowledge accepted a duplicate invalidation'; END IF;

  rejected:=FALSE;
  BEGIN
    UPDATE negative_knowledge SET statement='rewritten' WHERE id=knowledge_id;
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'negative knowledge record allowed UPDATE'; END IF;

  rejected:=FALSE;
  BEGIN
    DELETE FROM negative_knowledge_evidence WHERE negative_knowledge_id=knowledge_id;
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'negative knowledge evidence link allowed DELETE'; END IF;

  rejected:=FALSE;
  BEGIN
    UPDATE negative_knowledge_events SET actor_id='rewritten' WHERE negative_knowledge_id=knowledge_id;
  EXCEPTION WHEN raise_exception THEN rejected:=TRUE;
  END;
  IF NOT rejected THEN RAISE EXCEPTION 'negative knowledge audit event allowed UPDATE'; END IF;
END;
$traceroot_assertions$;
