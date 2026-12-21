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

### Discriminating-test lifecycle

- Create and list hypothesis tests.
- Supported test kinds: log query, trace correlation, source inspection, static analysis, deployment check, reproduction, human review and other.
- Tests start as `NOT_RUN`; creating a plan is never represented as an executed or passing test.
- Record a bounded result summary and one of `PASS`, `FAIL`, `INCONCLUSIVE`, `BLOCKED`, or `STALE`.
- A result can reference the evidence observed during the test; these links use the project's existing `hypothesis_test_evidence` relation table.
- Test creation and result recording are appended to the investigation event ledger in the same transaction.

### Evidence-to-hypothesis relations

- Attach and list evidence relationships for a hypothesis.
- Supported relation types: `SUPPORTS`, `CONTRADICTS`, `QUALIFIES`, `CONTEXTUALIZES`, and `DERIVED_FROM`.
- Evidence must belong to the same project as the investigation/hypothesis and be in an active or re-anchored lifecycle state at the time of attachment.
- Listing returns provenance metadata and taint labels, not the raw captured evidence payload.
- Evidence linkage is an assessment; it does not make the hypothesis or its source automatically true.
- Evidence attachment is appended to the event ledger in the same database transaction.

### Persistence and project boundaries

- Migration `008_investigation_workflow.sql` adds hypothesis details and versioned investigation report storage.
- Migration `009_hypothesis_test_event.sql` extends the append-only event type constraint for test registration.
- Migration `010_hypothesis_test_result_summary.sql` stores a bounded human-readable test result summary.
- Migration `011_test_result_event.sql` adds a dedicated test-result event type.
- Existing project-scoped composite foreign keys protect hypothesis/evidence and test/evidence relations.
- Evidence lifecycle and taint fields remain visible on relation reads.

### API

- `POST /api/v1/investigations/{id}/hypotheses`
- `GET /api/v1/investigations/{id}/hypotheses`
- `PATCH /api/v1/hypotheses/{id}/status`
- `POST /api/v1/hypotheses/{id}/tests`
- `GET /api/v1/hypotheses/{id}/tests`
- `POST /api/v1/hypotheses/{id}/evidence`
- `GET /api/v1/hypotheses/{id}/evidence`
- `PATCH /api/v1/hypothesis-tests/{id}/result`

The capability endpoint advertises these workflow operations only when the workflow repository is configured.

## Explicitly not delivered by this slice

- LLM-backed hypothesis generation, tool gateway and autonomous investigation orchestration.
- Claim approval workflow and evidence quality scoring/calibration.
- Full report assembly and publishing from persisted evidence.
- Patrol scheduler, anomaly detection and knowledge correction.
- Authentication and RBAC/ABAC enforcement.
- Frontend screens for reviewing hypothesis/evidence relations and test outcomes.

Actor type/actor ID fields in this local-development API are attribution metadata supplied by the caller, not authenticated identity. Do not trust them for authorization or production audit identity. Until authentication and project-level authorization are implemented and reviewed, keep the Compose stack bound to localhost as documented in the security guide.

## Verification

CI is configured to compile and test the Go backend, build the Vue frontend, replay PostgreSQL migrations and run database guardrail assertions. The CI result for a particular commit must be checked in GitHub Actions before describing that commit as passing. Local or connector-side writes to source repositories and business systems are not part of this feature.
