# TraceRoot AI

> Evidence-driven engineering intelligence.

**Core principle:** Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot is designed to say **“I don't know”** when evidence is insufficient, make incorrect conclusions cheap to overturn, and prevent AI-generated mistakes from becoming organizational facts.

## V1 foundation

This branch establishes product requirements, architecture, trust charter, code reverse-engineering design, API/data contracts, Go and Vue application shells, PostgreSQL schema, read-only connector boundaries, Docker Compose and CI.

Working database-backed slices include project CRUD, repository registration, human investigation intake, hash-chained investigation events, hypothesis/evidence lifecycle, Claim and conflict registries, immutable Claim revisions, bounded Elasticsearch search, runtime trace evidence, and commit-pinned code indexing/reads. A manually triggered V1.6 evidence-collection run can gather explicitly scoped logs and Trace spans, traverse a commit-pinned call chain, capture up to three redacted source files, and persist append-only run steps plus event-ledger entries. A V1.8 read-only dossier consolidates hypotheses, test observations, evidence provenance, run steps and the event ledger, while explicitly preserving truncation and uncertainty. V1.9 adds governed negative knowledge backed by at least one current same-project evidence record, append-only invalidation events, and a project-scoped evidence conflict graph derived only from explicitly recorded contradictions. Evidence dependency freshness is calculated at read time from lifecycle and expiry metadata. These features do not infer semantic contradictions or root causes; autonomous reasoning, scheduled patrol and authenticated human approval remain planned. OAuth2 token introspection, project-membership RBAC and a configurable browser OIDC Authorization Code + PKCE login/member-management UI are implemented on the stacked `feat/frontend-oidc-workspace` branch; review its dedicated documentation and complete live IdP acceptance checks before deployment. Repository registration stores an HTTPS GitHub/GitLab remote reference only; it does not clone, fetch, or execute code. The Git read route is enabled only when operators provide a pre-populated, read-only local mirror root. The code reader requires a registered repository UUID, full commit SHA and safe relative file path.

The code reader returns UTF-8 text only, bounds blob size and redacts common secret patterns before returning or persisting the snapshot. Evidence retains the original Git blob/content hashes as its source anchor and stores a separate hash for the redacted payload.

A separate commit-scoped structural index reads at most 1,000 Git tree entries, 100 source files by default (300 maximum) and 32 MiB of source content per run. It persists source-file blob hashes, Go AST symbols/calls/imports/routes, and conservative Vue SFC / TypeScript / JavaScript declaration and import structure. When a root `go.mod` and all required in-repository dependencies are present in the bounded snapshot, Go `go/types` checks the packages and resolves calls to exact local function/method declarations, including literal Gin-style route-to-handler links. The snapshot records how many Go packages were type-checked; incomplete packages retain unresolved edges and make the index partial. Re-indexing the same commit replaces derived rows transactionally and records the parser version. Snapshot summary, symbol search and relationship browsing APIs expose the indexed metadata. No source text is copied into the structural index tables; source files remain untrusted input and are never executed.

This is still a foundation release, not a claim that autonomous root-cause analysis, complete AST indexing, cross-layer semantic understanding or production security controls are already complete.

## V2.0 Knowledge reconciliation preview

The project governance panel now exposes a bounded, read-only revalidation queue. It traces explicit evidence links into Claims, Hypotheses, Hypothesis Tests and Negative Knowledge, flags stale/expired evidence, and compares commit-pinned Git evidence against later indexed snapshots of the same repository and path. Unknown baselines remain explicitly unknown. This preview is not a deployment inventory: a newer indexed commit is not assumed to be running in production. No assessment, evidence lifecycle or knowledge record is automatically changed. See [API specification](docs/API_SPEC.md) for the endpoint and interpretation limits.

## V2.1 Deployment baseline declarations

The governance UI can append environment-scoped deployment declarations and compare a candidate commit with the latest declaration using read-only Git ancestry checks. Manual declarations remain anonymous; OTel-derived tuples remain unverified external telemetry. Records are append-only, and missing or shallow Git history remains UNKNOWN. This is not an authenticated deployment inventory and does not assert that a declared SHA is the binary currently running in production. See [API specification](docs/API_SPEC.md).

## V2.2 Commit-diff impact preview

The deployment baseline workbench can compare a candidate descendant commit with the latest environment declaration. It uses a bounded path-only diff, inspects exact indexed snapshots and traces direct source-evidence links into Claims, Hypotheses, Hypothesis Tests and Negative Knowledge. V2.3 separately traverses resolved CALLS and EXECUTES_SQL edges in the exact baseline and candidate snapshots to expose bounded reverse caller reachability. Indirect graph reachability is never converted into a Claim/Hypothesis evidence link or a root-cause conclusion. Missing or partial indexes, unresolved edges, depth limits and traversal caps are disclosed. Results do not mutate stored knowledge. Authenticated deployment attestations and append-only human revalidation decisions remain planned. See [API specification](docs/API_SPEC.md).

## Quick start

Requirements: Docker Compose v2, Go 1.24+, Node.js 20+.

```bash
cp .env.example .env
docker compose up --build
```

- API: http://localhost:8080/healthz
- Web: http://localhost:5173

For an authenticated workspace, configure the public `VITE_OIDC_*` settings in `.env` and register the SPA callback with your identity provider. The frontend deliberately fails closed when OIDC settings are absent. Never put a client secret in a `VITE_*` variable. See [authentication and project authorization](docs/AUTHENTICATION_AND_PROJECT_ACCESS_V1.md).

## Optional read-only Git mirror

Set `GIT_MIRROR_HOST_PATH` to a host directory containing one mirror folder per registered repository UUID. Mount it read-only through Compose. Set `GIT_MIRROR_ROOT=/var/lib/traceroot/git-mirrors` to enable the code reader. No clone/fetch endpoint is exposed; mirror ingestion remains a separate operator-controlled process. For an existing PostgreSQL volume, apply all migrations that were introduced after that volume was created, in filename order (including migrations 008 through 015, Phase 1.2 migration 022 and Phase 1.4 migrations 023–024 where not already applied). New Compose volumes load all migration SQL files during initialization. Migration 007 adds the event ledger, hypothesis/evidence relations and project-scoped composite foreign keys; investigation creation now depends on this migration being present.

## Documentation

- [Product requirements](docs/PRODUCT_REQUIREMENTS.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Trust charter](docs/TRUST_CHARTER.md)
- [Code reverse engineering](docs/CODE_REVERSE_ENGINEERING.md)
- [Data model](docs/DATA_MODEL.md)
- [API specification](docs/API_SPEC.md)
- [Security](docs/SECURITY.md)
- [Authentication and project authorization](docs/AUTHENTICATION_AND_PROJECT_ACCESS_V1.md)
- [OIDC end-to-end test environment](docs/OIDC_E2E_TESTING.md)
- [Implementation plan](docs/IMPLEMENTATION_PLAN.md)
- [Evaluation](docs/EVALUATION.md)
- [Roadmap](ROADMAP.md)
- [V1.1 Trustworthy Investigation](docs/V1_1_TRUSTWORTHY_INVESTIGATION.md)

## Safety boundary

Business source systems are read-only. Initial versions do not modify business databases, Elasticsearch documents, source repositories, or deployments. Any future write capability requires a separate authorization design and explicit human approval.

## Optional Elasticsearch setup

Set `ES_BASE_URL`, `ES_ALLOWED_INDEX_PATTERNS`, and either a read-only `ES_API_KEY` or the `ES_USERNAME` / `ES_PASSWORD` pair in the local `.env`. The base URL must be an origin (no embedded credentials/path/query); use a least-privilege Elasticsearch account. The log search API remains disabled unless PostgreSQL evidence persistence is available.

## V5.0 implementation baseline (2026-12-21)

This repository has working, bounded implementation slices. The current code and the
capability endpoint are authoritative for runtime availability; this document and the
V5.0 blueprint do not convert planned functions into shipped behavior.

- Project/repository registry and project-scoped membership RBAC are implemented.
- Browser OIDC Authorization Code + PKCE and backend OAuth2 token introspection are
  implemented; production IdP compatibility and deployment acceptance are still required.
- ES search is an allowlisted, bounded, read-only connector. The credential itself must
  also be restricted to read-only indices. Integration against a real ES 7.7.1 cluster
  remains an acceptance item.
- Git source access and indexing are pinned to registered repositories and full commit
  SHAs. Mirror ingestion is operator-managed; no remote clone/fetch is performed by API.
- The structural index includes bounded Go AST/go-types analysis, Gin route candidates,
  conservative Vue/TS/JS scanning and typed unresolved edges. It is not a complete
  TypeScript compiler or whole-system semantic graph.
- Investigation intake, append-only event/step ledgers, hypotheses, evidence relations,
  discriminating-test records, dossier, Claims, evidence lifecycle, negative knowledge,
  conflict graph, deployment declarations and read-only reconciliation/impact previews
  are available as bounded slices.
- The V1.6 runner performs deterministic evidence collection only. It does not generate
  causal conclusions, execute tests, choose a root cause or auto-promote Claims.
- Scheduled patrol, automated Git mirror ingestion, full requirement reverse engineering,
  LLM causal synthesis, authenticated reviewer decisions, signed deployment attestation,
  asynchronous workers/scheduler and immutable whole-system knowledge snapshot publication
  are not yet complete.

See `docs/V5_IMPLEMENTATION_BASELINE.md` for the phase-by-phase acceptance matrix and
the difference between shipped, partial and planned capabilities.

## Phase 1 golden-case evaluation gate

The backend now includes an offline, deterministic acceptance evaluator for the two redacted
historical case patterns. It validates required investigation checks, evidence provenance
and lifecycle, source taint, alternative explanations, runtime-version attestation, explicit
unknowns and selected forbidden inference patterns. It does not read production data and
does not determine whether a historical incident's root cause is true.

Run the unit suite with `cd backend && go test ./internal/goldencase ./cmd/golden-case-eval`.
To evaluate a locally prepared, redacted report, use
`cd backend && go run ./cmd/golden-case-eval -report /path/to/report.json`.
Exit codes: 0 = READY_FOR_HUMAN_REVIEW, 3 = INCONCLUSIVE, 1 = REJECTED, 2 = invalid
input or evaluator setup failure. READY_FOR_HUMAN_REVIEW is not a root-cause verdict.
See [Phase 1 golden-case evaluation](docs/PHASE1_GOLDEN_CASE_EVALUATION.md).


## Read-only golden-case evaluation preview (Phase 1.2)

When the investigation lifecycle and hypothesis-test stores are available, an authenticated,
project-scoped caller can request a derived evaluation preview:

`GET /api/v1/investigations/{investigation_id}/golden-case-evaluation?case_id=invoice-amount-recalculation`

The endpoint maps existing investigation hypotheses, evidence references, related project Claims
and unresolved conflicts into the deterministic evaluator. It never writes an evaluation or
changes investigation/Claim state. Missing case-check observations remain UNKNOWN; a hypothesis
test marked PASS is not promoted into a case-check PASS. Runtime anchors remain declarations,
not verified deployment identity. Current dossier omissions (source locator/version and
observability coverage) are surfaced as limitations rather than fabricated.


The Investigation workspace also exposes the human-review panel when the API capability
is enabled. It records and reads latest check assessments through the authenticated API
request helper; it does not store bearer tokens in the component or accept client-supplied
actor identities. Reviewers can correct an assessment by creating a new superseding revision.

## Immutable golden-case evaluation snapshots (Phase 1.4)

The API can persist server-derived snapshots of a golden-case evaluation, including the manifest/evaluator versions, exact input and result documents, assessment revision references, evidence fingerprints and SHA-256 integrity metadata. Snapshot rows and Investigation events commit atomically and cannot be updated or deleted. Readback re-verifies internal hash consistency; it does not prove source authenticity or root cause. See [Phase 1 golden-case evaluation](docs/PHASE1_GOLDEN_CASE_EVALUATION.md) and [API specification](docs/API_SPEC.md).

### Historical snapshot re-evaluation (Phase 1.4)

TraceRoot can re-run the evaluator against the exact Manifest and Report stored in a selected
immutable evaluation snapshot. The request contains only an operator reason; results are
stored as separate append-only records linked to the source snapshot and Investigation event
ledger. The source snapshot is never changed, unavailable historical evaluator versions are
not silently replaced, and the operation does not collect current evidence or confirm root cause.
See [the Phase 1 golden-case evaluation design](docs/PHASE1_GOLDEN_CASE_EVALUATION.md)
and [API specification](docs/API_SPEC.md).
