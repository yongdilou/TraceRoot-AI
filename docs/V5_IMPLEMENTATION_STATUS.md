# TraceRoot AI V5 — Implementation Status

This document records the code delivered by the `feat/v5-investigation-evidence-workflow` branch against the V5 product blueprint. It deliberately distinguishes implemented behavior from planned capabilities.

## Existing foundation reused

The implementation builds on the inspected `feat/traceroot-v1-foundation` branch:

- Go 1.24 / Gin API and Vue 3 application shell.
- PostgreSQL project, repository, source snapshot, claim, evidence, conflict, investigation, hypothesis and snapshot tables.
- Append-only investigation event ledger with per-investigation sequence and SHA-256 hash chain.
- Project-scoped composite foreign keys for hypothesis/evidence relationships.
- Bounded Elasticsearch search, redacted evidence capture and read-only policy validation.
- Commit-pinned Git mirror reading and bounded Go/Vue/TypeScript structural indexing.
- Runtime trace ingestion and API capability reporting.

## Delivered in this branch

### Hypothesis intake and lifecycle

- Create and list investigation hypotheses.
- Store rationale, expected evidence, falsification conditions, alternatives, uncertainty and next action.
- Hypotheses start in `PROPOSED`; creation does not approve a business rule or assert a root cause.
- Controlled status transitions:
  - `PROPOSED → INVESTIGATING | INCONCLUSIVE`
  - `INVESTIGATING → SUPPORTED | WEAKENED | REFUTED | INCONCLUSIVE`
  - `WEAKENED → INVESTIGATING | REFUTED | INCONCLUSIVE`
- Every creation and status transition is written to the investigation event ledger in the same database transaction.

### Discriminating-test registration

- Create and list hypothesis tests.
- Supported test kinds: log query, trace correlation, source inspection, static analysis, deployment check, reproduction, human review and other.
- Tests are created as `NOT_RUN`. A test definition is not represented as an executed test result.
- Test creation is recorded as a dedicated `HYPOTHESIS_TEST_CREATED` event.
- Input sizes, actor type, text fields, test kinds and structured method JSON are bounded and validated.

### Persistence and project boundaries

- New migration `008_investigation_workflow.sql` adds hypothesis details and versioned investigation report storage.
- New migration `009_hypothesis_test_event.sql` extends the append-only event type constraint.
- Existing project-scoped foreign keys are retained. New detail/report rows are constrained to the same project as their parent investigation/hypothesis.

### API

- `POST /api/v1/investigations/{id}/hypotheses`
- `GET /api/v1/investigations/{id}/hypotheses`
- `PATCH /api/v1/hypotheses/{id}/status`
- `POST /api/v1/hypotheses/{id}/tests`
- `GET /api/v1/hypotheses/{id}/tests`

The capability endpoint advertises the hypothesis and test-registration operations only when the workflow repository is configured.

## Explicitly not delivered by this slice

- Evidence attachment/listing to hypotheses (`hypothesis_evidence` already exists in the foundation schema, but this branch does not yet expose the relation API).
- Updating a test from `NOT_RUN` to `PASS/FAIL/INCONCLUSIVE/BLOCKED/STALE`.
- LLM-backed hypothesis generation, tool gateway and autonomous investigation orchestration.
- Claim approval workflow and evidence quality scoring/calibration.
- Full report assembly and publishing from persisted evidence.
- Patrol scheduler, anomaly detection and knowledge correction.
- Authentication and RBAC/ABAC enforcement.

Actor type/actor ID fields in this local-development API are attribution metadata supplied by the caller, not authenticated identity. Do not trust them for authorization or production audit identity. Until authentication and project-level authorization are implemented and reviewed, keep the Compose stack bound to localhost as documented in the security guide.

## Verification

CI is configured to compile and test the Go backend, build the Vue frontend, replay PostgreSQL migrations and run database guardrail assertions. The CI result for a particular commit must be checked in GitHub Actions before describing that commit as passing. Local or connector-side writes to source repositories and business systems are not part of this feature.
