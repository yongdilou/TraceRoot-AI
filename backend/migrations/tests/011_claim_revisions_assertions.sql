-- PostgreSQL integration assertions for migration 011.
-- Run after all migrations on a fresh PostgreSQL database.
DO $traceroot_claim_revision_assertions$
DECLARE
  project_a UUID;
  project_b UUID;
  parent_a UUID;
  successor_a UUID;
  standalone UUID;
  cross_project UUID;
  rejected BOOLEAN;
BEGIN
  INSERT INTO projects (key, name)
  VALUES ('migration-011-project-a', 'Migration 011 Project A')
  RETURNING id INTO project_a;
  INSERT INTO projects (key, name)
  VALUES ('migration-011-project-b', 'Migration 011 Project B')
  RETURNING id INTO project_b;

  INSERT INTO claims (project_id, claim_key, claim_type, statement, approval_status, validation_status)
  VALUES (project_a, 'invoice.amount', 'AS_IS_BEHAVIOR',
          'The invoice page renders the persisted calculation result.', 'APPROVED', 'PASS')
  RETURNING id INTO parent_a;

  UPDATE claims SET epistemic_status = 'SUPERSEDED' WHERE id = parent_a;

  INSERT INTO claims (
    project_id, claim_key, claim_type, statement, epistemic_status,
    approval_status, validation_status, revision, supersedes_claim_id
  ) VALUES (
    project_a, 'invoice.amount', 'BUSINESS_RULE',
    'The invoice total equals the sum of the active invoice lines.',
    'UNKNOWN', 'DRAFT', 'NOT_TESTED', 2, parent_a
  ) RETURNING id INTO successor_a;

  IF NOT EXISTS (
    SELECT 1 FROM claims WHERE id = parent_a
      AND epistemic_status = 'SUPERSEDED'
      AND approval_status = 'APPROVED' AND validation_status = 'PASS'
  ) THEN
    RAISE EXCEPTION 'superseding a Claim must preserve its independent approval and validation states';
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM claims WHERE id = successor_a
      AND revision = 2 AND supersedes_claim_id = parent_a
      AND epistemic_status = 'UNKNOWN' AND approval_status = 'DRAFT'
      AND validation_status = 'NOT_TESTED'
  ) THEN
    RAISE EXCEPTION 'successor revision did not start with conservative governance states';
  END IF;

  INSERT INTO claims (project_id, claim_key, claim_type, statement)
  VALUES (project_a, 'other.claim', 'UNKNOWN', 'A separate root Claim for guard testing.')
  RETURNING id INTO standalone;

  rejected := FALSE;
  BEGIN
    UPDATE claims SET epistemic_status = 'SUPERSEDED' WHERE id = standalone;
    SET CONSTRAINTS trg_claim_requires_successor_when_superseded IMMEDIATE;
  EXCEPTION WHEN raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'a Claim was allowed to become SUPERSEDED without a successor';
  END IF;

  INSERT INTO claims (project_id, claim_key, claim_type, statement)
  VALUES (project_b, 'invoice.amount', 'UNKNOWN', 'A foreign-project Claim.')
  RETURNING id INTO cross_project;

  rejected := FALSE;
  BEGIN
    INSERT INTO claims (
      project_id, claim_key, claim_type, statement, revision, supersedes_claim_id
    ) VALUES (
      project_b, 'invoice.amount', 'UNKNOWN', 'A cross-project successor attempt.', 2, parent_a
    );
  EXCEPTION WHEN foreign_key_violation OR raise_exception THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'cross-project Claim revision was accepted';
  END IF;

  rejected := FALSE;
  BEGIN
    INSERT INTO claims (
      project_id, claim_key, claim_type, statement, revision, supersedes_claim_id
    ) VALUES (
      project_a, 'invoice.amount', 'UNKNOWN', 'A second branch from the same parent.', 2, parent_a
    );
  EXCEPTION WHEN unique_violation THEN
    rejected := TRUE;
  END;
  IF NOT rejected THEN
    RAISE EXCEPTION 'multiple successor revisions were accepted';
  END IF;

  IF cross_project IS NULL THEN
    RAISE EXCEPTION 'cross-project fixture was not created';
  END IF;
END;
$traceroot_claim_revision_assertions$;
