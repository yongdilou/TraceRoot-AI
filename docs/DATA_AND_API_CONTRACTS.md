# Data and API Contracts — Implementation Baseline

## 1. API conventions

Base path /api/v1; JSON; UUID identifiers; RFC3339 timestamps; X-Request-ID; standard error envelope. Lists use bounded pagination. Internal mutations require authentication, authorization, idempotency where appropriate and audit. Business source connectors remain read-only.

Current implemented endpoints are documented in API_SPEC.md. This document defines target contracts; do not claim target endpoints exist until handler, persistence, authorization and tests are delivered.

## 2. Core entities

- Project: id, key, name, description, status, timestamps.
- Repository: id, project_id, name, canonical_remote, default_branch, access_mode=READ_ONLY, mirror_status.
- Source Snapshot: repository_id, commit_sha, tree_sha, parser_version, status, coverage, warnings.
- System Snapshot Manifest: repository revisions, deployment/config/flag revisions, parser/analyzer/model/prompt versions, graph versions, claim/evidence set versions, coverage, unknown budget, conflicts, status, supersedes_id.
- Claim: claim_key, revision, claim_type, statement, scope, conditions, epistemic_status, approval_status, validation_status, source_snapshot_id, owner, validity and supersedes_id.
- Evidence: evidence_type, source_id/locator/version, observed/collected times, content hash, snapshot URI, redaction profile, provenance, independence group, taint labels, lifecycle and expiry.
- Claim Evidence: claim_id, evidence_id, relation_type, rationale, assessor and assessment version.
- Conflict: type, scope, left/right claims, evidence, severity, status, investigation, resolution.
- Negative Knowledge: category, fingerprint, scope, conditions, code/config/deployment validity, evidence, owner, expiry, invalidation and recurrence threshold.
- Deployment: service/environment/instance, deployment_id, image_digest, build_id, commit_sha, provenance, config/flag revisions, validity window, identity status.
- Observability Coverage: service/process/API, time window, entry/trace/event/entity/outcome coverage, sampling, retention, timestamp quality, deployment mapping and evidence.
- Investigation: project, title, problem, status, anchors, budget and timestamps.
- Hypothesis: investigation, atomic statement, scope, expected-if-true/false, falsification conditions, alternatives and status.
- Test/Check: hypothesis, kind, proposition, method, expected observations, result, actor, environment and evidence.
- Patrol: project, schedule/time zone, source scope, window, ruleset, budget, checkpoint, escalation and enabled.
- Audit Event: project, actor, action/object, state references, request ID, outcome, metadata and timestamp.

## 3. Independent state dimensions

Never collapse claim epistemic, approval, implementation validation and evidence lifecycle. Approval does not clear taint or elevate source authority. Code change may stale validation without revoking approved policy.

## 4. Target endpoint families

### Project/source
- POST/GET /projects
- GET/PUT /projects/{id}/boundary
- POST/GET /projects/{id}/repositories
- POST /repositories/{id}/index (bounded foundation implementation)
- GET /repositories/{id}/index, /symbols, /edges, /call-chain (verify current routes before claiming implemented)

### Code/requirements (target)
- GET /projects/{id}/system-snapshots
- GET /projects/{id}/code-graph
- POST /projects/{id}/impact-analysis
- POST /projects/{id}/requirement-analysis
- GET /projects/{id}/requirements
- GET /requirements/{id}/claims
- POST /claims/{id}/review

### Runtime/investigation
- POST /logs/search (bounded read-only foundation endpoint)
- POST /projects/{id}/investigations (intake only; creation does not mean an Agent has run)
- GET /investigations/{id}/events (append-only timeline)
- target: /investigations/{id}/start|resume|cancel|steps|hypotheses|report

### Governance (target)
- /evidence/{id}, /conflicts, /negative-knowledge, /knowledge-snapshots, /reconciliation-runs

### Patrol (target)
- /patrol-schedules, /patrol-runs

## 5. Error semantics

Stable error codes: VALIDATION_ERROR, NOT_FOUND, FORBIDDEN, CONFLICT, SOURCE_UNAVAILABLE, VERSION_UNRESOLVED, EVIDENCE_STALE, BUDGET_EXHAUSTED, INCONCLUSIVE, BLOCKED, INTERNAL_ERROR.

Do not return credentials, raw stack traces or unrestricted source content.

## 6. Pagination/idempotency

Use cursor pagination for event streams and large evidence sets. Use idempotency keys for investigation creation, task dispatch, event append and patrol windows. Outbox and consumers must be safe under at-least-once delivery.

## 7. Multi-project integrity

All relationship tables involving project-scoped entities should use composite foreign keys where practical. Test cross-project ID substitution. Every API query derives project access from authenticated context, not an untrusted body field alone.
