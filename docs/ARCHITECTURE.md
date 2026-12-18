# Architecture

## Decisions
Go modular monolith; API/worker/scheduler may be separate processes from one codebase. Vue 3 + TypeScript. PostgreSQL is transactional source of truth; Redis is cache/coordination. Elasticsearch is an external log source through a constrained adapter. Git source mirrors are read-only for analysis; ingestion is separately controlled. Redacted evidence snapshots use encrypted object storage. LLM calls use provider adapters and a policy-enforcing Tool Gateway. Relational typed graph tables first; consider a graph DB only after measured need.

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

## Graphs and trust

Code Graph describes repository/file/symbol/route/API/data-access structure. Business Graph describes domains, actors, processes, rules, entities and requirements. Runtime Graph describes deployments, instances, requests, traces, events and observations. All graph edges carry typed relation family, source evidence, snapshot and resolution status.

Temporal precedence is not causality. Same-request is correlation, not causality. Code call cycles can be valid recursion. Relation constraints are validated per family.

Claim epistemic, approval, implementation validation and evidence lifecycle are separate. Provenance and taint propagate through derived content. Human review does not sanitize untrusted sources. Conflicts and negative knowledge are first-class records. Knowledge correction creates a new immutable revision and propagates revalidation.

## Deployment identity

Prefer signed build provenance, image digest, build ID, VCS revision and per-instance deployment windows. Source fingerprinting is fallback, not proof. A rollout can run multiple commits; ambiguous mapping must produce a candidate set and VERSION_UNRESOLVED.

## Reconciliation

Reparse changed blobs, compute symbol hashes and dependency impact closure, reevaluate dependent claims/tests/reports, reanchor code evidence and publish a new immutable snapshot atomically. Parser upgrades trigger full reparse. Periodic full reconciliation detects incremental drift. On failure preserve previous active snapshot.

## Security boundary

Agent tools cannot expose arbitrary shell, URL, SQL, raw ES DSL, Git writes or credentials. ES source account and Git mirror are independently read-only. OTLP ingress needs authentication and project scoping before any shared/production exposure. The current foundation is local-development-only until AuthN/AuthZ and other release gates pass.

## Current implementation status

See API_SPEC.md and ROADMAP.md. A documented architecture is not proof that the component is implemented. Cross-layer semantic understanding, full deployment attestation, auth/RBAC, autonomous investigation and scheduled patrol remain incomplete until verified by code and tests.
