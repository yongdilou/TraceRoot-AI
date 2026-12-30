# Code Reverse Engineering and Continuous Optimization

## Objective
Recover an evidence-backed cross-layer map:
`Frontend route → page/component/state → API client → HTTP/gRPC contract → backend route → handler → service → repository → DB/Redis/ES/MQ`.
Connect runtime logs and deployments only where identifiers and coverage justify the edge.

## Frontend pipeline
1. Discover package/workspace structure and build tooling.
2. Parse Vue SFC, TypeScript and JavaScript modules.
3. Extract routes, lazy components, nested route metadata and dynamic-registration uncertainty.
4. Identify pages, user actions, forms, validation, tables, stores, composables and permissions.
5. Identify HTTP clients, endpoints, methods, request/response types and error handling.
6. Map page/component to API call and endpoint.
7. Record unmatched API, backend route without client match, type/enum/permission mismatch.

The first bounded scanner lexically skips comments and quoted string/template content when locating call expressions, then emits one `API_CALL` symbol per supported literal `fetch('/path')` call, named `axios/api/http/client` method call, or literal-path `request<T>('/path', init)` / `apiRequest('/path', init)` wrapper. Each owning FILE or Vue COMPONENT points to the call site with `DECLARES_API_CALL`; the call-site symbol points to its endpoint through `CALLS_API`. A unique method + normalized-path match adds `MATCHES_ROUTE` from that exact call site to the backend route registration. It does not treat code examples in comments or strings as API calls. Fetch and request wrappers default to GET; a literal `method` option is honored. Backtick path interpolation is normalized to a path parameter. Static Gin-style `Group('/prefix')` assignments in the same function are expanded before route matching. A route receiver is treated as a root engine only when its parameter type is recognizably `Engine`/`Router` or it is assigned from `gin.Default()`/`gin.New()`; externally supplied or unknown group receivers are left unresolved. A unique HTTP-method + normalized-path match emits `MATCHES_ROUTE` from the individual `API_CALL` symbol to the backend route-registration function. Unmatched calls remain explicit `UNRESOLVED`; duplicate backend declarations remain `AMBIGUOUS` and do not select a target. The existing `ROUTE_HANDLES` edge then links that registration function to its handler when Go type information can resolve it.

The bounded Vue Router pass recognizes literal route arrays assigned to variables whose names end in `Routes`/`routeRecords`, plus inline `routes: [...]` declarations. It creates commit-scoped `FRONTEND_ROUTE` symbols and `ROUTES_TO_COMPONENT` edges for default-import aliases and literal relative lazy imports. Nested `children` paths are joined conservatively. Only a unique indexed `.vue` component reached through a relative module specifier is resolved. Alias-based imports (for example `@/...` without a verified path-alias configuration), dynamic component expressions, dynamic route paths, missing files and non-Vue targets remain unresolved; duplicate candidate files remain ambiguous. This link describes declared router configuration, not navigation reachability, authorization or runtime route activation.


### Vue component to API-helper links
A bounded pass recognizes single-line named imports from relative JavaScript/TypeScript module specifiers and emits `CALLS_FRONTEND_FUNCTION` only when the imported local binding is invoked outside comments and quoted strings. Resolution requires exactly one indexed candidate module and one explicitly exported `function` or exported variable declaration with a corresponding FUNCTION symbol. Extensionless imports are checked against a fixed list of TS/JS extensions and index files. Missing targets, unexported declarations, unsupported syntax and path aliases remain `UNRESOLVED`; multiple candidate modules or export symbols remain `AMBIGUOUS`.

### Helper-module to helper-module calls
A second bounded pass recognizes single-line named imports in TS/TSX/JS/JSX helper modules. It emits `CALLS_FRONTEND_FUNCTION` from the uniquely identified caller FUNCTION to a callee FUNCTION only when the callsite is inside a recognized named function, the import specifier is relative, exactly one indexed module candidate exists, and the imported name maps to one explicitly exported FUNCTION symbol. Inline type-only bindings are ignored. A recognized local function/arrow declaration, variable/class declaration or parameter that shadows the imported local name suppresses that binding's call edges. Calls at module top level, in unsupported callback bodies, or with top-level calls and unsupported callback bodies remain unlinked. Path aliases, missing modules, unexported targets and unsupported imports remain `UNRESOLVED`; default/namespace imports, re-exports, multiline imports and dynamic dispatch are not inferred. Multiple module or export candidates remain `AMBIGUOUS`.

This edge is a static import-and-callsite relationship. The parser does not run TypeScript type resolution, prove runtime module loading, or establish invocation order, reachability or business causality.

This edge records a source-declared callsite, not runtime invocation. Named frontend function declarations and named variable arrow functions receive `DECLARES_FUNCTION` edges when a bounded lexical pass can identify their body. A literal API_CALL inside a uniquely identified block body or a single-line expression-bodied named arrow is then owned by that FUNCTION through `DECLARES_API_CALL`; top-level calls remain owned by the FILE or Vue COMPONENT. The resolver selects the innermost unique recognized scope. Duplicate symbol keys, object-shaped TypeScript return annotations, anonymous callbacks and unsupported/multiline expression syntax remain at file/component scope rather than being guessed. The bounded same-file pass also emits `CALLS_FRONTEND_FUNCTION` from a caller FUNCTION to a uniquely named local callee FUNCTION when the identifier is invoked as a direct call expression. Duplicate same-file function names produce `AMBIGUOUS` edges with no selected target. Call expressions in comments, quoted strings and member calls are ignored. For this same-file pass, calls outside a recognized FUNCTION body, imports from other files, re-exports, overload semantics, package aliases, property dispatch and dynamic calls are not resolved. The relation does not prove execution, reachability or call ordering. Default imports, multiline imports and arbitrary wrapper dispatch are not resolved. No TypeScript compiler semantics are inferred.

This is a structural candidate link, not proof of request/response schema, authorization, middleware, or business-semantic compatibility. Dynamic URL variables, arbitrary API wrappers, unknown base URLs, external URL origins, dynamic group prefixes, route aliases, generated clients and non-literal route declarations remain unresolved or are not extracted. Duplicate backend declarations produce an ambiguous match. The scanner is not a TypeScript compiler or a complete JavaScript parser. Filenames, labels and comments are clues, not authoritative semantics.

## Go backend pipeline
1. Discover modules, packages, commands and service entrypoints.
2. Parse with Go AST and go/types.
3. Extract Gin routes, middleware, gRPC services and protobuf contracts.
4. Extract handler binding, validation, identity and service calls.
5. Analyze service branches, state changes, transactions, side effects, external calls and events.
6. Extract repository SQL/ES DSL/Redis operations, filters, sort, pagination, defaults and batch writes.
7. Extract structs, tags, enums, interfaces, method sets and dependency injection.
8. Mark reflection, dynamic registration and unresolved interface dispatch instead of fabricating edges.

The initial SQL pass extracts statically evaluable SQL string literals and same-file package constants from selected Go database methods (`Exec`, `ExecContext`, `Query`, `QueryContext`, `QueryRow`, `QueryRowContext`, `Prepare`, `Raw`, and selected common wrappers). It emits a `SQL_OPERATION` symbol and a resolved `EXECUTES_SQL` edge from the enclosing function. It stores a statement SHA-256, verb, READ/WRITE/DDL/UNKNOWN classification, table-name summary and call-site; it does not persist the raw SQL or bound parameter values. Dynamic SQL, local variables, cross-file constants, ORM chains that do not expose a static query string, and complex CTE semantics remain unresolved or unextracted. CTE (`WITH`) is intentionally classified UNKNOWN until a full SQL parser is used.

The bounded call-chain endpoint walks only resolved Go `CALLS` edges and attaches resolved `EXECUTES_SQL` edges for reached functions. It is scoped to one repository commit and requires an exact symbol key. It has a maximum depth of 12 and a maximum of 200 nodes; truncated results are labelled. This reveals statically resolved paths, not guaranteed runtime execution order or branch reachability.

Pay special attention to empty slices, nil pointers, zero values, conditional filters, ignored errors, pagination defaults, races and partial writes.

## API contract matching
Prefer OpenAPI/Protobuf; typed request/response; route registrations and handler binding; frontend API client; runtime observations. Match path, method, field names, types, optionality and enums. Unmatched endpoints become gap records.

## Requirement taxonomy
- AS_IS_OBSERVED: directly observed implementation/runtime behavior.
- AS_IS_INFERRED: interpretation from multiple evidence items.
- APPROVED_BUSINESS_RULE: reviewed by an authorized business rule owner.
- TO_BE_REQUIREMENT: intended future behavior.
- GAP: mismatch with approved requirement.
- UNKNOWN: insufficient evidence.

Code explains what it does, not why it should do it. External rule engines, configuration, feature flags, spreadsheets, SOPs, contracts, external systems and human actions belong in the Project Boundary Charter.

## Atomic claims and tests
Break compound prose into one proposition per Claim; state conditions and counterexamples. Characterization tests describe current behavior, not correctness. Contract tests validate approved interfaces. Property/invariant tests require approved business invariants. Do not execute repository tests by default. Authorized execution uses an ephemeral sandbox with no network/secrets, read-only source, resource limits and cleanup.

## Incremental analysis
File cache: blob hash + parser version + parser config hash. Symbol cache: AST hash + dependency context hash. LLM cache: normalized input hash + provider/model version + prompt version + output schema version. Reparse changed files and calculate impact closure. Public type, protobuf, API, model, repository-query, permission and state-machine changes expand closure. Parser upgrades trigger full reparse/reanchoring. Periodic full reconciliation detects incremental drift. Publish immutable snapshots atomically.

## Coverage
Report coverage by language/module/file/symbol, route-to-API, API-to-handler, call-edge resolution, runtime trace, entity correlation, sampling and retention. A single percentage must not imply full system understanding.

## First implementation slice
Start with logistics investigation: parse relevant Go symbols; follow OrderChange → PickingLineList → PickingList; inspect empty-ID filter construction, sort/page defaults and downstream update. Expand after evidence and evaluation pass.


## Protobuf and generated gRPC contract slice

The bounded Proto parser indexes .proto package/import declarations, messages, enums, services and unary/streaming RPC methods. Fully qualified request/response references are matched by exact name; unqualified references resolve only within the declaring Proto package. Cross-package name-only guesses remain unresolved. Generated Go interface matching also requires message simple names to be unique in the indexed snapshot. For generated Go files ending in _grpc.pb.go, client/server interface methods are linked only when service name, method name, request type and response type match a Proto RPC.

These edges describe generated interface signatures, not concrete server registration or runtime behavior. The current parser does not fully interpret nested message declarations, custom options, every language-specific code-generation convention or complex import roots. Concrete implementation registration, interceptors, authorization, client invocation and runtime RPC execution remain unproven.

## Runtime log version correlation

Log search supports exact-term filters for a full Git commit SHA, deployment ID and environment. Configure Elasticsearch field paths to match the deployed log mapping. These values narrow runtime evidence by metadata emitted by the source system; they do not independently verify deployment inventory or prove which commit was actually running. A missing version field remains missing evidence, not an inferred link.


## Runtime trace to static code reconciliation

The foundation now accepts OTLP/HTTP JSON at `POST /api/v1/otel/v1/traces` and stores normalized spans as untrusted evidence. It retains Trace/Span/Parent IDs, service and deployment metadata, timing, status, and a small allowlist of RPC/HTTP/database/messaging attributes. The original OTLP request, events and arbitrary attributes are not persisted. Each export batch and its span index are written in one PostgreSQL transaction.

Static linkage is conservative and commit-pinned. Resource `service.name` must exactly match a registered repository name within the selected project; a full reported commit SHA must match an indexed snapshot. A gRPC span links to a Proto RPC only when the exact `rpc.service` and `rpc.method` pair resolves to one symbol in that snapshot. Missing or conflicting metadata stays unresolved; multiple candidates stay ambiguous.

This is a correlation between untrusted telemetry declarations and a static source snapshot, not attestation of the running binary. The Trace Explorer reconstructs parent/child rows from `parent_span_id` and displays relative timing bars per returned trace. Missing parents are flagged as absent from the current result set because the bounded query may be incomplete; cycles and ambiguous duplicate span IDs are displayed as detached roots rather than traversed recursively. HTTP server spans can link to a unique Gin route-registration symbol only when `http.request.method` and `http.route` exactly match a resolved `DECLARES_ROUTE` edge in the matched snapshot. The parser's separate `ROUTE_HANDLES` relation remains the structural clue to the registered handler argument; the runtime correlation does not claim final-handler execution. The system still does not infer missing RPC metadata from span names, process OTLP events/links, accept OTLP protobuf/gRPC transport, or infer business rules from observed spans. The receiver has no built-in authentication and must remain private or sit behind an authenticated collector gateway.
