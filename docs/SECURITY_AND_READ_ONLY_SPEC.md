# Security and Read-only Enforcement Specification

## 1. Security model

Read-only is an enforced property, not a prompt instruction. Use source-side least-privilege credentials, an application query gateway, network egress policy, isolated workers and adversarial tests. No LLM receives direct source credentials.

## 2. Elasticsearch

- Use a dedicated account with only read privileges on registered indices.
- API accepts typed anchors and bounded fields, never arbitrary DSL or URL.
- Gateway allowlists methods/endpoints per ES version; initial target is ES 7.7.1.
- Default deny scripts, runtime mappings, writes, bulk, reindex, update-by-query and index/mapping mutation.
- Validate index, environment, query window, size, sort, aggregation complexity, response bytes and timeout.
- Disable redirects; verify TLS; restrict DNS/IP/egress to registered ES endpoints.
- Redact response fields before persistence/model use.
- Audit query fingerprint, scope, time, result count, duration and policy decision.
- Verify source credentials cannot write even if gateway policy is bypassed.

## 3. Git and code mirrors

- Separate mirror ingestion from analysis.
- Analysis sees a read-only mount under a dedicated OS identity.
- Pin full commit SHA; use fixed argv and exec, never shell.
- Disable system/global config, hooks, recursive submodules, LFS smudge and network protocol during analysis.
- Reject symlinks, gitfile worktrees, object alternates and paths outside root.
- Allow only safe read operations. No clone/fetch/push in Agent-facing tool API.
- Never execute repository code during indexing.

## 4. SSRF and egress

Repository remote registration canonicalizes an allowed provider URL without credentials, ports, query or fragment. Ingestion service has separate allowlisted egress. ES endpoints reject unapproved/private addresses according to deployment policy, validate DNS and redirects, and guard DNS rebinding. API must not fetch arbitrary user URLs.

## 5. Secrets and evidence

Credentials are stored via secret references/secret manager; never send secrets to model. Redact before snapshot and prompt. Redaction is best-effort, not a guarantee. Store minimal excerpts, encryption at rest, scoped retrieval, retention and legal hold.

## 6. Authentication and authorization

No shared/production exposure before authentication, RBAC+ABAC, project scoping, authenticated OTLP gateway, session/CSRF controls where applicable, rate limits and audit actor identity are implemented and reviewed. Current foundation's lack of full user auth is a release blocker for shared environments.

## 7. Test sandbox

Tests/code generation are disabled by default. When specifically authorized: ephemeral sandbox; no network, secrets, host socket or sensitive mounts; read-only source; temporary writable workspace; process/CPU/memory/disk/time caps; destroy after run.

## 8. Adversarial tests

Test ES write-policy bypass and source credentials with write privileges; arbitrary index/URL/redirect/SSRF/DNS rebinding; Git flags/hooks/submodules/LFS/alternates/symlink/path escape; prompt injection; cross-project ID substitution; evidence export and secret leakage; unauthenticated OTLP; budget exhaustion and retry storms.

A passing application unit test is not production security certification.
