# TraceRoot AI V5 — Implementation Backlog and Acceptance Matrix

This is a prioritized backlog, not a claim that tasks are complete. Verify current branch implementation for each item.

## P0 — Protect the existing foundation

### T001 Repository reconnaissance / baseline
Inventory branches, migrations, APIs, tests and documentation. Identify duplicate/divergent branch work. Produce ADR for integration target. Acceptance: exact branch/commit, migration maximum, implemented/missing baseline.

### T002 Reproducible CI and local operation
Go tests, frontend typecheck/build, migrations, Docker Compose. Acceptance: clean checkout builds from documented steps; CI results attached.

### T003 Elasticsearch 7.7.1 enforcement
Verify source account has no write permissions. Harden endpoint/DSL policy, `_msearch` item validation, time/range/result/aggregation budgets, redirects, egress. Acceptance: real ES 7.7.1 integration plus write-denial adversarial suite.

### T004 Git read-only enforcement
Verify mirror mount read-only and isolated OS identity. Validate commands/argument grammar, environment, path/symlink boundary, hooks/submodules/LFS. Acceptance: write/exec adversarial tests fail safely.

### T005 Authentication and project authorization
Implement authenticated identity, RBAC/ABAC, project/evidence ACLs and reviewer scope. Acceptance: anonymous approval denied; cross-project access denied; audit identity reliable.

## P1 — Trust governance

### T006 Provenance, taint and independence
Source registry, immutable provenance, taint propagation, derivation parents, independence groups. Acceptance: LLM summary and human approval never erase taint; copied evidence is not independent.

### T007 Claim approval and revalidation
Approval binds exact revision/evidence-set hash, reviewer, scope, rationale and revalidation policy. Separate approval and implementation validation. Acceptance: code change can stale validation without revoking approved policy.

### T008 Conflict resolution and correction propagation
Conflict states/resolution events, downstream dependency traversal, successor Claim revisions. Acceptance: contradictory evidence creates conflict, blocks unsupported promotion and preserves history.

### T009 Negative knowledge hardening
Scoped conditions, owner, expiry, invalidation triggers, high-risk suppression policy. Acceptance: expired/dependency-stale entries no longer suppress; INCONCLUSIVE never becomes NOT_A_DEFECT.

## P2 — Runtime and version truth

### T010 Observability Coverage
Per-flow/API coverage inventory, sampling, retention, trace/entity/outcome completeness. Acceptance: missing logs with partial coverage cannot produce “did not happen”.

### T011 Deployment attestation
Trusted issuer, signed build provenance, image digest, revocation/rotation, per-instance intervals. Acceptance: OTel/manual anonymous declarations remain unverified; missing mapping returns VERSION_UNRESOLVED.

### T012 Evidence snapshot and retention
Redacted snapshots, content hashes, immutable locators, retention, reanchor. Acceptance: expired ES source remains honestly unavailable; code line drift uses blob/symbol hash and unique match only.

### T013 Typed relation enforcement
Family-specific relation constraints, causal evidence policy and cycle checks. Acceptance: BEFORE/SAME_REQUEST cannot create CAUSED_BY without separate causal evidence.

## P3 — Continuous analysis

### T014 System snapshot and reconciliation
Immutable cross-repository manifests, atomic active snapshot, content-addressed caches, reverse dependency closure and full reconciliation. Acceptance: failed candidate cannot replace active; parser upgrade preserves old version; ambiguous reanchor stays stale.

### T015 Requirement reverse engineering
Vue/TypeScript and Go cross-layer vertical slice; atomic observed/inferred claims; tests and unknown budget. Acceptance: outputs show exact source snapshot/coverage; implementation facts never auto-become approved policy.

### T016 Scheduled patrol
Durable schedule/run/checkpoint, query budgets, dedup, negative knowledge and shadow mode. Acceptance: retries idempotent; checkpoint advances only after persisted results; benign behavior suppression is scoped/expiring.

## P4 — Evaluation and economics

### T017 Evaluation datasets
Positive, negative, hard-negative, unknown datasets with reviewed labels. Acceptance: drift/anomaly precision/recall and root cause metrics reproducible.

### T018 Confidence calibration and unknown quality
Brier/ECE/reliability by task; overclaim metrics. Acceptance: self-reported model confidence never shown as calibrated probability.

### T019 Attention and correction cost
Risk-based review queue, batch low-risk review, role assignment, SLA and KCC. Acceptance: reviewer workload/downstream correction scope observable.

### T020 Two historical golden cases
Logistics bulk-owner overwrite and invoice amount rewrite. Acceptance: evidence manifests, actual source/commit checks, alternatives, counter-evidence, limitations and read-only verification. No production writes.

## Release gates

Local alpha: P0 T001–T004 plus manual investigation works privately; no production claim.

Team beta: P0 complete, AuthN/RBAC enforced, basic evidence/claim governance, shadow mode.

Controlled production: P1/P2 security, deployment identity, observability, retention and incident gates complete.

Patrol expansion: T016–T019 evaluation thresholds agreed with owners and met on representative datasets.

Thresholds must be established from project data and risk appetite; do not invent universal accuracy numbers.
