# Code Reverse Engineering and Continuous Optimization Specification

## 1. Goal

Build a commit-pinned, evidence-backed understanding of a multi-repository software system. Output implementation specifications and business-rule candidates without presenting implementation behavior as normative business intent.

## 2. Supported scope

Initial: Go 1.24+, Gin, gRPC, Protobuf, Vue 3 SFC, TypeScript, JavaScript, selected SQL/ORM, Elasticsearch DSL, Redis patterns, config, Docker/Kubernetes, tests and migrations. Later: Java/Spring, Python/FastAPI, React/Next.js and additional messaging/data systems.

## 3. Repository discovery and boundaries

Record repository identity/kind, branches, exact commit/tree, modules/workspaces, language inventory, include/exclude policy, generated/vendor/build directories, secret policy, parser versions, warnings and coverage.

Do not follow symlinks outside the repository root. Do not execute scripts, install packages, run code generators or tests during static indexing. Record every excluded file category and reason. Secret files are excluded before LLM processing.

## 4. Pipeline

Snapshot exact commits; discover workspaces/modules/files under limits; classify; parse deterministic syntax; extract files/modules/symbols/routes/APIs/messages/models/data access/tests; resolve types and static calls where dependencies exist; build Code Graph with resolved/unresolved/ambiguous status; extract frontend operations and backend paths; resolve contracts conservatively; use LLM only for bounded semantic candidates; validate source references; record warnings/coverage/Unknown Budget; publish candidate snapshot only after validation.

## 5. Go analysis

Use go/parser, go/ast and go/types where a bounded complete package/module is available. Extract packages/imports, functions/methods/types/interfaces/constants, receivers/signatures, declarations/references, condition/data-flow candidates, calls/reverse callers, Gin routes/middleware, gRPC/Proto, SQL/ORM/ES/Redis patterns, messages/jobs and tests.

Do not claim precise data-flow/points-to resolution where only syntax was scanned. Reflection, dynamic dispatch, dependency injection and generated code remain unresolved unless a safe resolver proves a unique target.

## 6. Vue/TypeScript analysis

Extract workspaces/entrypoints, Vue SFC sections, Vue Router routes/guards/dynamic registration, components/props/emits/composables/stores, forms/validation/buttons/tables/filters, API calls and DTOs, conditional permissions/feature flags, state and navigation.

Start with structural parsing. Compiler-backed TypeScript resolution is separately versioned. Component labels/comments are not proof of business semantics.

## 7. API and cross-layer mapping

Resolution preference: explicit OpenAPI/Proto; typed request/response; literal frontend method/path; backend router/handler; static service calls; data access model; runtime observation with adequate coverage/deployment identity.

Normalize base URLs, gateway rewrite, prefixes, path parameters and API versions. Unmatched routes are candidates, not defects. External clients may exist. Every mapping edge records method, evidence, commit, parser version and RESOLVED / UNRESOLVED / AMBIGUOUS status.

## 8. Business workflow reconstruction

For each candidate process identify entry/user operation, actor/role evidence, triggering API/event/job, preconditions, main/alternative paths, state changes, entities/data access, events/messages, exceptions/retries/transactions, external dependencies, tests, logs/trace points and unresolved branches.

Represent workflow steps with evidence and confidence dimensions. Never invent missing branches to make a diagram complete.

## 9. Requirement output

Produce project overview/boundary, module/capability inventory, page/user-operation catalogue, API contract inventory, backend service/data-access map, business process candidates, state-machine candidates, business-rule candidates, role/permission observations, exception/retry behavior, test/observability coverage, gaps and unknowns.

Use AS_IS_OBSERVED, AS_IS_INFERRED, APPROVED_BUSINESS_RULE, TO_BE_REQUIREMENT, GAP and UNKNOWN.

## 10. Executable specifications

Generate candidate characterization tests, API contract tests, approved-rule property tests, invariant assertions and regression tests.

Characterization tests are not correctness oracles. A passing test proves only its declared proposition under its environment and inputs. Test execution requires explicit sandbox authorization, no-network isolation, resource quotas, no secrets, pinned snapshot and immutable result evidence.

## 11. Incremental analysis

Parse cache: blob hash + parser version + parser config hash.

Symbol cache: normalized AST/content hash + dependency context hash.

LLM cache: normalized input hash + provider/model + prompt version + schema version + inference parameters.

For a changed symbol, compute reverse dependency closure. Expand for public DTOs, Proto, routes, data models, permissions, repository query semantics and state machines. Mark dependent validations stale, generate proposals, preserve old snapshots and publish atomically.

## 12. Reconciliation

Full reconciliation checks file inventory/deletions/renames, parser coverage, symbol/edge consistency, orphan nodes/edges, unresolved calls/API mappings, cache validity, requirement evidence anchors, stale validation and old snapshots/missing objects.

Parser upgrades create new full parse runs. Reanchor only unique symbol/content matches. Emit an auditable diff and plan; no silent rewrite.

## 13. Coverage and Unknown Budget

Track files/languages/modules parsed, generated/vendor/secret exclusions, type-check success, resolved/unresolved/ambiguous calls, frontend API matching, backend route matching, workflow coverage, test linkage, business-rule unknowns and external dependencies not integrated.

Coverage is a vector with denominators and exclusions, not a single understanding percentage.
