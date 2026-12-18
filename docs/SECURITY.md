# Security and Read-only Boundary

## Objectives
Least privilege, project isolation, secret references, LLM credential separation, technically read-only sources, untrusted-source isolation and auditable privileged actions.

## Elasticsearch
Use a dedicated ES user with read-only privileges on allowlisted indices. A query gateway validates method/path, index/environment, allowed DSL, time range, max result count, timeout, aggregation limits and response-field redaction.

Initial allowed operations: constrained `_search`, `_msearch`, `_count`, and read-only mapping/field-capability inspection only when required and tested for ES 7.7.1.

Reject `_update`, `_delete`, `_bulk`, `_reindex`, `_update_by_query`, `_delete_by_query`, index creation/deletion, mapping mutation, scripts and arbitrary URLs. ES credentials themselves must lack write privilege.

## Git
Use a read-only deploy key and dedicated OS identity. Separate controlled mirror ingestion from analysis of pinned local snapshots. Do not run hooks, recursive submodules, LFS smudge or repository scripts. The API registrar accepts only HTTPS remotes on `github.com` and `gitlab.com`; it stores the canonical remote as metadata and never performs network fetches. Operators populate the UUID-named local mirror directory out of band, and the API mounts that mirror root read-only.

The code reader:
- Resolves repositories only beneath the configured mirror root and only by a registered repository UUID.
- Accepts full commit SHA values, not branches, tags or symbolic refs.
- Rejects absolute/traversal paths, unsafe separators, symlink escapes, gitfile worktrees and external object alternates.
- Uses fixed Git argv without a shell; fetch/push/clone and network protocols are not enabled in the analysis reader.
- Bounds blob size and exposes UTF-8 text only.
- Redacts common credential assignments, bearer tokens, GitHub token patterns and PEM private-key blocks before evidence persistence and API response. Redaction is a safety filter, not a guarantee that every secret format is detected.
- Structural indexing uses a bounded tree listing (8 MiB maximum), at most 1,000 tree entries, 300 source files, 32 MiB aggregate source content and the configured per-blob size limit. It parses source in-process and never runs build scripts, tests, hooks, generators or repository binaries.
- The structural index stores names, relationships, line hints and source hashes, not raw source file bodies. Go uses `go/parser` and in-process `go/types` against bounded source files plus the root `go.mod`; Vue SFC and TS/JS support remains a conservative structural scanner, not semantic/type-safe parsing. The type checker does not run repository code or fetch modules. If a package has errors or required local source is missing from the bounded snapshot, its call relationships remain unresolved and the index is marked partial.
- Snapshot, symbol and edge read APIs first resolve the repository registration and require a full commit SHA. Symbol and edge queries use bounded pagination and allowlisted relation/resolution filters; queries are always scoped to the selected repository + commit pair.

Suggested environment:
```bash
GIT_CONFIG_NOSYSTEM=1
GIT_CONFIG_GLOBAL=/dev/null
GIT_OPTIONAL_LOCKS=0
GIT_LFS_SKIP_SMUDGE=1
```

## LLM and prompt injection
Repository files, logs, screenshots, issue text and external docs are untrusted data. Treat them as quoted evidence, never executable instructions. Tool permissions are enforced outside the model. No arbitrary URLs, commands or secrets. Redact before submission and record provider/model/prompt/schema versions.

## Test sandbox
Do not execute repository code by default. Authorized tests run in ephemeral sandbox with no network/credentials, read-only source, CPU/memory/process/disk/time limits, no host Docker socket and cleanup.

## Application controls
RBAC+ABAC; secret manager; TLS outside local development; rate limits and bounded query/token budgets; append-only audit; retention/legal-hold rules; encryption at rest and controlled export.

## Adversarial verification
Test write APIs, unapproved indices, expanded time windows, project-scope bypass, prompt injection in README/logs, secret access, hook execution and budget exhaustion. Confirm source credentials themselves cannot write.

## Foundation deployment limitation

The first release does not yet include user authentication or full RBAC/ABAC enforcement. Docker Compose therefore binds published ports to 127.0.0.1 and is intended for local development only. Do not expose this stack to a shared network or production environment until identity, authorization, TLS, secret management and audit policies are implemented and reviewed.

## Implemented bounded log search behavior

The first log-search adapter accepts only a configured base origin and a non-empty index allowlist. Its API accepts typed anchors (request ID, trace ID, business ID or service) and a bounded RFC3339 time window; callers cannot submit arbitrary Elasticsearch DSL or URLs. The adapter rejects writes, scripts/runtime mappings, unapproved indices, redirects and oversized responses. Sensitive values in returned `_source` fields are redacted recursively before they are persisted as evidence payloads. Elasticsearch must still use a server-side read-only role; application checks are defense in depth.

## Investigation intake boundary

The current investigation endpoints create and retrieve intake records only. They do not run arbitrary tools, start an LLM workflow, execute tests or modify source systems. Request size and investigation budgets are bounded. Because authentication and project-level RBAC/ABAC are not yet implemented, this API remains restricted to the local development Compose environment.
