# Data Model and API Evolution Plan V5

## 1. Compatibility principle

The repository already contains migrations and APIs for projects, repositories, source indexing, runtime traces, investigations, Claims, hypotheses, evidence lifecycle, Claim revisions, negative knowledge, deployment declarations and bounded impact analysis.

Do not recreate these objects or renumber migrations. Inspect the active branch schema and API before adding anything. Additions are additive migrations, tested from empty and prior supported schemas. Preserve append-only and hash-chain protections.

## 2. Existing implementation baseline

The investigation branch documents and contains foundations for project/repository registry, bounded ES search/evidence capture, commit-pinned Git read/source indexing, Go AST and conservative Vue/TypeScript/JavaScript indexing, runtime OTLP trace, investigation event ledger, Claims/hypotheses/evidence relations, evidence lifecycle, immutable Claim revisions, bounded evidence collection, hypothesis test records, dossier, negative knowledge, conflict graph, reconciliation preview, deployment declarations and commit-diff/reverse-call impact preview.

Documented limitations include missing AuthN/RBAC/ABAC, unverified/anonymous deployment declarations, no autonomous causal synthesis, no scheduled patrol, incomplete frontend semantic workflows and no authenticated conflict/approval workflow. Verify code/CI before treating a feature as production-ready.

## 3. Target data domains

Identity/boundary: tenants, users, roles, permissions, role bindings, project boundaries/versions, source registry/connections, service/environment/index registry.

Snapshots/code: system snapshots/manifests, parser versions, analysis runs, repository snapshots, source files/symbols, code nodes/edges, API contracts, frontend routes/components/API calls, deployment artifacts/instances/build attestations/config/feature flags.

Claims/governance: claim revisions/events, evidence relations, provenance/taint, independence groups, approvals/reviewer identity, implementation validation, conflicts/resolution events, negative knowledge/invalidation, correction/reconciliation plans.

Runtime/patrol: log schemas, observability inventories/coverage, patrol schedules/runs/checkpoints, anomalies/fingerprints, investigation tasks/steps/hypotheses/tests, timelines and reports.

Evaluation/cost: datasets/cases/labels/runs, calibration, token/tool/query usage, review queue/events and correction cost.

## 4. Important relational constraints

Composite foreign keys enforce same-project relationships. Evidence links are same-project. Approval binds exact Claim revision/evidence-set hash. Claim successor lineage is immutable. Lifecycle events are append-only and status change requires matching event in same transaction. Hash-chain writes are serialized and atomic. Snapshots are immutable after publication. Evidence expiry is checked without deleting history. Negative knowledge has conditions, expiry, owner and invalidation events. No anonymous actor is stored as a verified reviewer.

## 5. State separation

Do not collapse epistemic_status, approval_status, validation_status, evidence_lifecycle, source_trust_assessment and conflict_status. Keep transitions in domain services and assert invariants in PostgreSQL where appropriate. Constraints complement, not replace, authorization.

## 6. Suggested additive migration domains

Use the next available migration number after inspecting target branch. Never assume a number from another branch.

Potential groups: AuthN/RBAC/ABAC and reviewer identities; provenance/taint/independence; approvals bound to Claim revision/evidence digest; observability inventories/coverage; typed conflicts/resolution; evidence snapshots/retention; snapshot manifests/atomic activation; parser cache/reconciliation generations; patrol schedules/runs/checkpoints; evaluation and cost metrics.

Do not add all migrations before a vertical slice needs them.

## 7. API design rules

- /api/v1 remains backward-compatible where practical.
- State transitions use explicit commands, not arbitrary PATCH fields.
- Review endpoints require authenticated actor and role/scope.
- LLM-generated objects enter candidate workflows only.
- Evidence and reports are project-scoped and ACL-checked.
- Read-only query endpoints accept typed contracts, never arbitrary URL/DSL/shell/SQL.
- Long-running operations use durable task IDs and SSE/WebSocket status; cancellation/retry are explicit.
- Responses expose truncation, unknowns, lifecycle, coverage and interpretation limits.
- Use idempotency keys for create/run commands.
- Never return secrets or unredacted evidence by default.

## 8. Migration review checklist

Inspect current schema/history; avoid duplicate tables/columns/indexes; enforce same-project foreign keys; preserve append-only triggers; test empty and upgrade paths; document irreversible changes; validate query plans; update ER/API docs.
