# Architecture

## Decisions
Go modular monolith; API/worker/scheduler may be separate processes from one codebase. Vue 3 + TypeScript. PostgreSQL is transactional source of truth; Redis is cache/coordination. Elasticsearch is external log source through a constrained adapter. Git source mirrors are read-only for analysis; ingestion is separately controlled. Redacted evidence snapshots use encrypted object storage. LLM calls use provider adapters and policy-enforcing Tool Gateway. Relational typed graph tables first; consider graph DB only after measured need.

## Planes
- Source: Git, ES, deployment metadata, config/feature flags, tests and approved business documents.
- Intelligence: deterministic parsers, normalizers, correlation, impact analysis, anomaly detection, investigation orchestration and bounded LLM reasoning.
- Knowledge: Code Graph, Business Graph, Runtime Graph, Claim/Evidence, typed relations, conflict, negative knowledge and immutable snapshots.
- Governance: identity, RBAC/ABAC, provenance, taint, approvals, retention, audit, read-only policy and correction.

## Component view
```mermaid
flowchart TB
 WEB[Vue Web] --> API[Go API]
 API --> AUTH[Identity and Policy]
 API --> APP[Application Services]
 APP --> PG[(PostgreSQL)]
 APP --> OUTBOX[Transactional Outbox]
 OUTBOX --> WORKER[Workers]
 WORKER --> PARSER[Go and TS Parsers]
 WORKER --> GIT[Read-only Git Mirror]
 WORKER --> QUERY[Read-only ES Gateway]
 QUERY --> ES[(Elasticsearch)]
 WORKER --> LLM[LLM Provider Adapter]
 WORKER --> OBJ[(Encrypted Evidence Store)]
 WORKER --> PG
 SCHED[Scheduler] --> OUTBOX
```

## Graphs
Code Graph: repository, commit, file, symbol, package, route, handler, service, repository, model, proto, table/index, event and test. Edges include CONTAINS, DEFINES, CALLS, CALLS_API, IMPORTS, DECLARES_ROUTE, ROUTE_HANDLES, MATCHES_ROUTE, ROUTES_TO, READS_FROM, WRITES_TO, PUBLISHES, SUBSCRIBES and TESTS. Call cycles are valid.

Business Graph: domain, capability, role, entity, process, activity, rule, state, event, requirement and exception. Edges include BELONGS_TO, TRIGGERS, TRANSITIONS_TO, REQUIRES, IMPLEMENTED_BY and APPROVED_BY.

Runtime Graph: environment, deployment, instance, request, trace, span, event, entity, log, query, error and data observation. Every inferred edge records correlation basis and uncertainty.

Relation families are structural, epistemic, temporal, causal, identity, provenance and governance. Temporal order alone does not prove causality. Validate cycles per relation family.

## Deployment identity
Prefer build metadata, image digest, build ID, VCS revision and per-instance deployment windows. Source fingerprinting is fallback, not proof. A rollout can run multiple commits; ambiguous mapping must produce a candidate set and VERSION_UNRESOLVED.

## Reconciliation
Reparse changed blobs, compute symbol hashes and dependency impact closure, reevaluate dependent claims/tests/reports, reanchor code evidence and publish a new immutable snapshot atomically. Parser upgrades trigger full reparse. Periodic full reconciliation detects incremental drift. On failure preserve previous active snapshot.

## Implementation status and deferred components

The current codebase is a Go modular monolith with a separate API and worker command,
Vue 3 SPA, PostgreSQL migrations, Redis service wiring, read-only Git mirror and typed
Elasticsearch connector. Current investigation orchestration is synchronous and bounded.
The worker binary is still a scaffold; Redis is present in local Compose but does not yet
provide an active production queue consumer. There is no implemented scheduler/outbox
pipeline for recurring patrol or Git webhook reconciliation.

The diagram above is the target architecture. Do not infer that each drawn component is
already implemented. The API `/api/v1/capabilities` response and the acceptance matrix
are the runtime/product status source.
