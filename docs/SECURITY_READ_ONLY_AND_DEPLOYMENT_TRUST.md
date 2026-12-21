# Security, Read-only Enforcement and Deployment Trust

## 1. Security claim

“Read-only” is a verified system property, not a sentence in a product document. It requires source-side identity, adapter policy, network boundary and adversarial tests.

## 2. Elasticsearch

- Dedicated least-privilege service principal with explicit index read permissions and no write privileges.
- Read-only query proxy; index allowlist; permitted methods and endpoint operations only.
- Default allowlist: scoped _search, _msearch, _count; restricted _mapping/_field_caps only when needed.
- Explicitly deny index creation/deletion, document indexing, _update, _delete, _bulk, _reindex, _update_by_query, _delete_by_query, mapping changes, scripts and arbitrary endpoints.
- Validate every item in _msearch against index/time/result policies.
- Bound query body, result size, aggregation complexity, time window, response bytes and timeout.
- Disable redirects; validate TLS; egress allowlist; redact sensitive fields.
- Use ES 7.7.1 integration tests for actual compatibility.
- Test the real service account against write endpoints, not only the application policy mock.

## 3. Git

Separate ingestion and analysis: operator-controlled ingestion obtains refs/objects using a least-privilege credential; analyzer receives an immutable/read-only local mirror; no agent fetch/push/commit/checkout/reset/clean; allowlist read commands and exact argument grammar; set GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_GLOBAL=/dev/null, GIT_TERMINAL_PROMPT=0, GIT_LFS_SKIP_SMUDGE=1, GIT_OPTIONAL_LOCKS=0; disable hooks, recursive submodules and repository scripts; run under low-privilege OS identity/read-only mount; restrict Git remote access to approved hosts in ingestion only; protect mirror path against symlink escape/traversal.

## 4. Network and file access

Outbound allowlist; deny link-local, loopback, private and metadata destinations unless explicitly required; prevent redirect SSRF; protect against DNS rebinding; fixed source roots; canonical path validation; reject symlink escape; limit file size, line count, archive expansion and scan bytes; no arbitrary URL fetch tool for LLM.

## 5. LLM and prompt injection

Repository text, comments, logs, issue descriptions, test fixtures and documents are untrusted data. They may contain instructions. The model must not treat retrieved data as system/developer instructions. Tool calls are independently validated by policy gateway. LLM never receives raw source credentials. Limit sensitive text sent to providers and configure data handling according to organizational policy.

## 6. Test execution

Static indexing never runs repository code. If a later feature executes tests, use a separate disposable sandbox with no network, no production secrets, read-only source, ephemeral temp directory, CPU/memory/disk/process/time quotas, no host Docker socket, command allowlist, explicit operator authorization, immutable logs/artifact hashes and destruction after run.

## 7. Authentication and authorization

Before team/external deployment: authenticated user identity, project-scoped RBAC/ABAC, reviewer roles/scope, secret manager, session/token/CSRF controls, tenant isolation, evidence-level ACL, audited export/download, rate limits and abuse controls.

Until implemented and tested, APIs/OTLP intake remain private/local or behind authenticated gateway. Anonymous actors must never be represented as verified human reviewers.

## 8. Deployment identity

Store artifact digest, build ID, source revision, build provenance, SBOM, environment, deployment ID, instance ID, config and feature-flag version over validity intervals. Multiple versions may coexist during rollout.

Strong identity requires trusted issuer, signature verification, trust root/identity policy, key rotation, expiry, revocation and replay protection. An unsigned commit string, manual declaration or OTel attribute is not authenticated proof.

Source fingerprint matches are candidates only. Missing/conflicting evidence yields VERSION_UNRESOLVED.

## 9. Adversarial test matrix

ES write/update/delete/bulk/reindex denied; unauthorized index denied; _msearch bypass denied; scripts/runtime mappings denied; redirects/arbitrary hosts denied; Git write/exec/submodule/LFS denied; path traversal/symlink escape denied; oversized files/archives denied; arbitrary shell/URL/SQL denied; prompt injection cannot change tool policy; cross-project access denied; unauthenticated reviewer approval denied; expired/revoked credentials denied.
