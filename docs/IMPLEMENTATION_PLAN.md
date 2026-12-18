# AI Coding Implementation Plan

This plan supersedes earlier ordering that implied all code understanding must be complete before the first useful investigation can ship.

## Principles
- Separate technical prerequisites from value delivery.
- Build trust/source/read-only primitives first, then deliver a narrow investigation vertical slice.
- Keep capability status as implemented, partial, planned or disabled.
- Implement one vertical slice at a time; no mass scaffolding.
- Every task has acceptance criteria, evidence, authorization, audit and tests.

## EPIC A — Security and deployment boundary (release gate)
Authentication, RBAC/ABAC, secret references, authenticated OTLP, project-scoped access, TLS/egress, export controls and audit identity. Until complete, local-only deployment.

## EPIC B — Provenance and taint enforcement
Typed provenance, source authority scope, integrity method, independence groups, transformation lineage, taint propagation; review stores exact claim revision and evidence manifest. Approval never clears taint.

## EPIC C — Investigation lifecycle
Claim/Evidence APIs, hypothesis attach/list, discriminating checks, state transitions, reviewer decision, completion gate, resumable workflow and report evidence manifest.

## EPIC D — First value wedge: historic investigations
End-to-end logistics and invoice cases with deployment mapping, timeline, code navigation, hypotheses, counter-evidence, unknowns and report. Smoke/evaluation baseline, not accuracy proof.

## EPIC E — Deployment and observability truth
Per-instance deployment inventory, build/image identity, build provenance, config/flag snapshots, sampling/retention/coverage metrics and VERSION_UNRESOLVED handling.

## EPIC F — Evidence lifecycle and correction
Redacted snapshots, blob/symbol anchors, reanchor events, stale/expired propagation, dependent report/test/suppression impact and atomic knowledge snapshot.

## EPIC G — Conflict and negative knowledge
Conflict lifecycle, typed relation rules, expected behavior/false positive/accepted risk/inconclusive records, scoped expiry and invalidation.

## EPIC H — Code reverse engineering and requirements
Extend current bounded indexer: TypeScript compiler-backed parsing, workspace support, handler/service/repository semantics, frontend action/state extraction, cross-layer contract graph, atomic requirement claims and review.

## EPIC I — Continuous reconciliation
Git change ingestion, base/target manifests, symbol hashes, impact closure, content-addressed cache, parser-upgrade full reparse, full reconciliation and atomic publish.

## EPIC J — Patrol
Schedules/time zones, durable checkpoints, log normalization, anomaly fingerprints, negative-knowledge gates, budgets, shadow mode and escalation.

## EPIC K — Evaluation and attention/cost governance
Positive/negative/hard-negative/unknown data, double annotation, calibration, reviewer queue economics, correction cost and human-vs-agent baseline.

## Recommended execution order

1. EPIC A security gate for any shared/production exposure.
2. EPIC B provenance/taint enforcement.
3. EPIC C investigation lifecycle and Claim/Evidence closure.
4. EPIC D first two real investigations (value wedge).
5. EPIC E deployment and observability truth.
6. EPIC F evidence correction.
7. EPIC G conflict and negative knowledge.
8. EPIC H scoped code reverse engineering and requirements.
9. EPIC I reconciliation.
10. EPIC J patrol.
11. EPIC K evaluation and economic tuning.

Some parser work can proceed in parallel, but no production patrol or authoritative requirement drift should depend on unverified claims.

## Definition of done

Acceptance criteria, additive migration, unit/integration/security tests, audit/metrics, docs, capability status and known limitations. Tests are only marked passed if run and observed.
