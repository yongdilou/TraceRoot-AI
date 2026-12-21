-- Persist a concise, reviewable result separately from the test plan/method.
ALTER TABLE hypothesis_tests
  ADD COLUMN IF NOT EXISTS result_summary TEXT NOT NULL DEFAULT '';
