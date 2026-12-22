# AI Coding Implementation Plan

## Operating mode
Use vertical slices, not mass scaffolding. Inspect before changing. Implement one phase, run tests, report limitations and continue only after acceptance. Never present a stub, mock or planned contract as implemented.

## Sprints
A — Bootstrap: Go API, config, logging, health/readiness, Vue shell, PostgreSQL, Redis, Docker Compose and CI.

B — Project/source registry: project, repository, environment, service, index registry, secret references, connection tests, audit and boundary charter.

C — Read-only ES: ES 7.7.1 adapter, query builder/policy, index/time/size allowlists, redaction and audit. Verify writes are denied by policy and credentials.

D — Git forensics: controlled read-only mirror, commit/file/symbol lookup, log/show/diff/blame pinned to exact commit.

E — Investigation MVP: state machine, orchestrator, steps/checkpoints, hypotheses, supporting/contradicting evidence and reports. Validate both historical golden cases and unknown handling.

F — Minimal Code Graph: Go AST/go-types and Vue/TS parser adapters, routes, symbols, APIs, selected cross-layer edges and parser versions.

G — Requirement reverse engineering: atomic claims, taxonomy and review workflow. Approval must not auto-promote inferred content.

H — Continuous reconciliation: Git change ingestion, impact closure, content-addressed caches, evidence reanchoring, immutable snapshots and full reconciliation.

I — Patrol/governance: scheduler, anomaly fingerprints, negative knowledge, conflicts, correction propagation, shadow mode and evaluation dataset.

## Definition of done
Acceptance criteria, updated domain/API contract, migration if needed, unit/integration/security tests, observability/audit, docs/run instructions and known limitations.

## Coding-agent rules
Read architecture and trust charter first. Inspect existing code. Do not add arbitrary shell or unrestricted HTTP tools. LLM output is candidate data; deterministic validators enforce schema and policy. Preserve unknown/conflicting/stale/tainted states. Characterization tests do not prove business correctness. Untrusted tests run only in an isolated sandbox. Use the smallest implementation that closes the current vertical slice.

## V5.0 phase acceptance matrix

The authoritative phase-by-phase matrix is `docs/V5_IMPLEMENTATION_BASELINE.md`.
A sprint is not complete unless it includes executable implementation, migration (when
needed), API contract, authorization, audit/observability, automated tests, deployment
instructions and known limitations.
