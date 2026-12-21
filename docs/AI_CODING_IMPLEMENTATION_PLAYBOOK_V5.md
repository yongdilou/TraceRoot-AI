# AI Coding Implementation Playbook V5

## 1. Mission

Implement TraceRoot AI as a trust-first engineering intelligence platform. Read the repository and existing implementation before changing anything. Reuse working code. Do not replace the current architecture or generate a second application beside it.

## 2. Mandatory rules

1. The repository is implementation truth; this blueprint describes target behavior, not current completion.
2. Read README, architecture, trust charter, API spec, migrations, code and tests relevant to each task.
3. Inspect branch and migration history before writes.
4. Implement vertical slices, not mass scaffolding.
5. LLM output is candidate data; deterministic domain services enforce state, provenance, taint and policy.
6. Unknown, contested, stale, expired, unavailable and blocked are explicit outcomes.
7. Approval does not clear taint or change source authority.
8. Business approval and implementation validation remain separate.
9. No source-system writes, unrestricted shell, arbitrary URL, SQL or Git commands.
10. Never execute repository code during static indexing.
11. Test execution requires a disposable authorized no-network sandbox.
12. Do not claim a connector, parser, patrol, authentication or workflow exists until verified by implementation and tests.
13. Every feature reviews migration/API/domain/security/evaluation impact.
14. Preserve immutable event and revision history.
15. Anonymous actor metadata is never represented as verified human identity.

## 3. Required workflow per task

Inspect branch/status/commits; read relevant docs; inspect domain/service/repository/handler; inspect migrations/tests; confirm current API and limitations.

Design one vertical slice, state transitions/invariants, threat model/trust impact, migration/API changes, failure/UNKNOWN behavior and acceptance tests.

Implement the smallest coherent change with context propagation/timeouts, typed inputs/outputs, project scoping, idempotency, resource limits and audit.

Verify unit, PostgreSQL integration/migration, API, negative/security, golden/hard-negative/unknown tests; run go test ./..., frontend typecheck/build/tests and Docker Compose where feasible.

Report changed files, behavior, exact tests/results, limitations, security consequences, schema/API compatibility and remaining work.

## 4. Coding standards

Go: gofmt, go vet, context propagation, explicit errors, bounded I/O, testable interfaces, no hidden global state, explicit transactions, idempotent concurrency/retries.

Vue/TypeScript: strict types, typed API client, consistent error/loading states, permission-aware routing, accessible UI, no false trust-state claims.

PostgreSQL: additive migrations, composite project constraints, measured indexes, immutable event/revision history, fresh and upgrade path tests.

## 5. Prohibited shortcuts

No god-agent with arbitrary tools; no full-repository prompt stuffing; no single confidence/status for all trust dimensions; no causality from timestamps; no HEAD-as-production assumption; no comments/README/test data promoted to policy; no absent-log proof; no silent suppression; no history overwrite; no mocks presented as real ES/Git verification; no placeholder route marked complete.

## 6. Definition of Done

Acceptance criteria pass; domain invariants guarded; same-project access tested; migrations tested; API/docs updated; UNKNOWN explicit; audit/observability present; security/negative tests pass; limitations documented; code builds and tests pass.

## 7. First development tasks

T001 repository reconnaissance and architecture ADR
T002 reproducible CI and local quick-start
T003 verify ES 7.7.1 read-only integration and real credential denial
T004 verify Git mirror isolation and adversarial command/path tests
T005 authenticated identity and project-scoped authorization
T006 provenance/taint/independence invariants
T007 approval bound to Claim revision and evidence set
T008 conflict resolution and correction propagation
T009 observability coverage
T010 authenticated deployment attestation
T011 evidence snapshot/retention/reanchor
T012 system snapshot and reconciliation hardening
T013 scheduled patrol with durable checkpoints and negative knowledge
T014 requirement reverse-engineering vertical slice
T015 evaluation datasets/calibration/correction-cost metrics
T016 two historical golden-case investigations

Do not implement all tasks simultaneously. Prioritize by dependency, risk and demonstrated product value.
