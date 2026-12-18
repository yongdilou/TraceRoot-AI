# TraceRoot AI — Delivery Roadmap

This roadmap separates technical prerequisites from value delivery. A checked item means implementation and tests were inspected, not merely documented.

## Current repository baseline

The default branch main is a minimal landing page. Development baseline is feat/traceroot-v1-foundation. It contains a Go/Vue foundation, PostgreSQL migrations, bounded ES search, commit-pinned Git reads from operator-populated read-only mirrors, bounded Go/Vue/TS structural indexing, partial typed code graph, call-chain query, OTLP/HTTP JSON trace ingestion, investigation intake and append-only hash-chained event ledger. Cross-layer semantic understanding, autonomous root-cause investigation, full deployment attestation, auth/RBAC and scheduled patrol are not complete until verified.

## Value wedge: trustworthy investigations

- [ ] Confirm CI green and migration/integration tests on fresh PostgreSQL.
- [ ] Add auth/RBAC/ABAC and authenticated telemetry gateway before shared-network deployment.
- [ ] Complete claim/evidence and hypothesis attach/list APIs.
- [ ] Complete investigation transitions, checkpoint/resume and completion gate.
- [ ] Add deployment identity inventory and observability coverage.
- [ ] Add evidence manifest, conflict disclosure and immutable report assembly.
- [ ] Run redacted logistics and invoice golden cases end-to-end.

## Trust foundation

- [ ] Typed provenance with source authority scope, integrity, independence groups and taint lineage.
- [ ] Approval anti-laundering; exact claim revision/evidence manifest and domain-scoped reviewer.
- [ ] Typed relation family validation and conflict lifecycle.
- [ ] Evidence snapshots, blob/symbol hash anchors, reanchor and expiry propagation.
- [ ] Negative knowledge with scope, expiry, invalidation and recurrence thresholds.
- [ ] Knowledge correction propagation and correction-cost metrics.

## Code intelligence and requirement reverse engineering

- [x] Bounded commit-scoped Go AST/go-types structural indexing.
- [x] Conservative Vue/TS structural parsing.
- [x] Partial API/route/proto/SQL extraction.
- [ ] TypeScript compiler-backed analysis and workspace/module resolution.
- [ ] Semantic frontend action/state/form/permission extraction.
- [ ] Backend Handler → Service → Repository semantic flow.
- [ ] Cross-repository/API contract graph.
- [ ] Atomic requirement claims and executable specification candidates.
- [ ] Risk-tiered review and project Unknown Budget.

## Continuous reconciliation

- [ ] Git change ingestion with immutable base/target manifest.
- [ ] Symbol hash and dependency impact closure.
- [ ] Content-addressed parser/symbol/LLM caches.
- [ ] Parser-version full reparse and conservative reanchoring.
- [ ] Atomic immutable knowledge snapshot publish.
- [ ] Periodic full reconciliation and drift repair proposal.

## Patrol and operations

- [ ] Durable schedules/time zones/checkpoints/idempotency.
- [ ] Anomaly fingerprinting and hard-negative corpus.
- [ ] Scoped negative knowledge and suppression revalidation.
- [ ] Budget gate, shadow mode and human escalation.
- [ ] Calibrated evaluation and operational noise thresholds.

## Enterprise readiness

- [ ] SSO/identity integration.
- [ ] Project/team RBAC+ABAC.
- [ ] Secret manager integration.
- [ ] TLS and network egress policy.
- [ ] Audit/export controls and retention/legal-hold.
- [ ] Security review and adversarial tests.
- [ ] Backup, restore drills, metrics and alerts.

## Release truth rule

A roadmap checkbox is not evidence of implementation. A capability becomes implemented only after code, persistence, authorization, tests and current capability metadata are verified.
