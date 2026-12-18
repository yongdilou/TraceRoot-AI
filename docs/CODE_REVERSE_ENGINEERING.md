# Code Reverse Engineering and Continuous Optimization

This document defines the intended reverse-engineering architecture. Current parser coverage and implemented APIs are detailed in API_SPEC.md.

## Objective

Recover an evidence-backed cross-layer map:
Frontend route → page/component/state → API client → HTTP/gRPC contract → backend route → handler → service → repository → DB/Redis/ES/MQ.

Connect runtime logs and deployments only where identifiers and coverage justify the edge.

## Frontend pipeline

1. Discover package/workspace structure and build tooling.
2. Parse Vue SFC, TypeScript and JavaScript modules.
3. Extract routes, lazy components, nested route metadata and dynamic-registration uncertainty.
4. Identify pages, user actions, forms, validation, tables, stores, composables and permissions.
5. Identify HTTP clients, endpoints, methods, request/response types and error handling.
6. Map page/component to API call and endpoint.
7. Record unmatched API, backend route without client match, type/enum/permission mismatch.

The current bounded scanner is conservative and incomplete. It extracts selected literal API calls, declarations/imports/routes and some route matches. It is not a TypeScript compiler or full semantic parser. Dynamic wrappers, generated clients, aliases, base URL/gateway rewrites and runtime registration may remain unresolved.

## Go backend pipeline

1. Discover modules, packages, commands and service entrypoints.
2. Parse with Go AST and go/types.
3. Extract Gin routes, middleware, gRPC services and protobuf contracts.
4. Extract handler binding, validation, identity and service calls.
5. Analyze service branches, state changes, transactions, side effects, external calls and events.
6. Extract repository SQL/ES DSL/Redis operations, filters, sort, pagination, defaults and batch writes.
7. Extract structs, tags, enums, interfaces, method sets and dependency injection.
8. Mark reflection, dynamic registration and unresolved interface dispatch instead of fabricating edges.

The initial SQL pass extracts selected statically evaluable SQL strings. Dynamic SQL, cross-file constants, complex CTE semantics and many ORM chains remain unresolved. A bounded call-chain is static, commit-pinned structure, not runtime proof.

## API contract matching

Prefer OpenAPI/Protobuf; typed request/response; route registrations and handler binding; frontend API client; runtime observations. Match path, method, field names, types, optionality and enums. Unmatched endpoints become gap candidates, not automatic defects; external callers may exist.

## Requirement taxonomy

- AS_IS_OBSERVED: directly observed implementation/runtime behavior.
- AS_IS_INFERRED: interpretation from multiple evidence items.
- APPROVED_BUSINESS_RULE: reviewed by an authorized business rule owner.
- TO_BE_REQUIREMENT: intended future behavior.
- GAP: mismatch with approved requirement.
- UNKNOWN: insufficient evidence.

Code explains what it does, not why it should do it. External rule engines, configuration, feature flags, spreadsheets, SOPs, contracts, external systems and human actions belong in the Project Boundary Charter.

## Atomic claims and executable specifications

Split compound statements into atomic claims with scope, conditions and falsification criteria. Characterization tests document current behavior; they do not prove correctness. Contract tests validate an approved interface. Property/invariant tests require an approved normative rule. Do not execute repository tests by default. Authorized execution requires an ephemeral no-network/no-secret sandbox with strict quotas and cleanup.

## Continuous change

File cache: blob hash + parser version + parser config hash. Symbol cache: AST hash + dependency context hash. LLM cache: normalized input hash + provider/model + prompt + output schema + inference parameters. Reparse changed files, calculate impact closure, revalidate dependent claims, reanchor evidence and publish new immutable snapshots atomically. Parser upgrades trigger full reparse/reconciliation. Failed reconciliation preserves the previous active snapshot.

## Coverage and trust

Report coverage by language/module/file/symbol, route-to-API, API-to-handler, call-edge resolution, runtime trace, entity correlation, sampling, retention and deployment mapping. A single percentage must never imply full system understanding.

AST proves source structure, not business correctness. Comments, README, logs and fixtures remain untrusted text. LLM summaries do not increase source authority or evidence independence. Approval does not clear taint. Conflicting static/runtime/deployment evidence creates a Conflict record. Missing logs remain unknown unless coverage supports a bounded negative inference.

## First implementation slice

Start with logistics investigation: parse relevant Go symbols; follow OrderChange → PickingLineList → PickingList; inspect empty-ID filter construction, sort/page defaults and downstream update. Expand after evaluation passes.
