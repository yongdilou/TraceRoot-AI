# TraceRoot AI

## Final product and implementation blueprint

The authoritative V5 product baseline is documented in the following specifications:

- [Final product requirements](docs/FINAL_PRODUCT_SPEC.md)
- [Trust and evidence governance](docs/TRUST_AND_EVIDENCE_GOVERNANCE.md)
- [System Knowledge Model and reconciliation](docs/SYSTEM_KNOWLEDGE_MODEL.md)
- [Agent workflows and tool policy](docs/AGENT_WORKFLOWS.md)
- [Security and read-only enforcement](docs/SECURITY_AND_READ_ONLY_SPEC.md)
- [Data and API contracts](docs/DATA_AND_API_CONTRACTS.md)
- [Evaluation and acceptance](docs/EVALUATION_AND_ACCEPTANCE.md)
- [AI coding implementation playbook](docs/AI_CODING_IMPLEMENTATION_PLAYBOOK.md)

These documents are the product/engineering target, not a claim that every capability is currently implemented. See ROADMAP.md and API_SPEC.md for verified implementation status.


> Evidence-driven engineering intelligence.

**Core principle:** Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot is designed to say **“I don't know”** when evidence is insufficient, make incorrect conclusions cheap to overturn, and prevent AI-generated mistakes from becoming organizational facts.

## V1 foundation

This branch establishes product requirements, architecture, trust charter, code reverse-engineering design, API/data contracts, Go and Vue application shells, PostgreSQL schema, read-only connector boundaries, Docker Compose and CI.

Working database-backed slices include project CRUD, repository registration, human investigation intake with an atomic `INVESTIGATION_CREATED` event, a hash-chained investigation event timeline, bounded Elasticsearch search with redacted evidence capture, and commit-pinned Git file reads that persist redacted code evidence. Repository registration stores an HTTPS GitHub/GitLab remote reference only; it does not clone, fetch, or execute code. The Git read route is enabled only when operators provide a pre-populated, read-only local mirror root. The code reader requires a registered repository UUID, full commit SHA and safe relative file path.

The code reader returns UTF-8 text only, bounds blob size and redacts common secret patterns before returning or persisting the snapshot. Evidence retains the original Git blob/content hashes as its source anchor and stores a separate hash for the redacted payload.

A separate commit-scoped structural index reads at most 1,000 Git tree entries, 100 source files by default (300 maximum) and 32 MiB of source content per run. It persists source-file blob hashes, Go AST symbols/calls/imports/routes, and conservative Vue SFC / TypeScript / JavaScript declaration and import structure. When a root `go.mod` and all required in-repository dependencies are present in the bounded snapshot, Go `go/types` checks the packages and resolves calls to exact local function/method declarations, including literal Gin-style route-to-handler links. The snapshot records how many Go packages were type-checked; incomplete packages retain unresolved edges and make the index partial. Re-indexing the same commit replaces derived rows transactionally and records the parser version. Snapshot summary, symbol search and relationship browsing APIs expose the indexed metadata. No source text is copied into the structural index tables; source files remain untrusted input and are never executed.

This is still a foundation release, not a claim that autonomous root-cause analysis, complete AST indexing, cross-layer semantic understanding or production security controls are already complete.

## Quick start

Requirements: Docker Compose v2, Go 1.24+, Node.js 20+.

```bash
cp .env.example .env
docker compose up --build
```

- API: http://localhost:8080/healthz
- Web: http://localhost:5173

## Optional read-only Git mirror

Set `GIT_MIRROR_HOST_PATH` to a host directory containing one mirror folder per registered repository UUID. Mount it read-only through Compose. Set `GIT_MIRROR_ROOT=/var/lib/traceroot/git-mirrors` to enable the code reader. No clone/fetch endpoint is exposed; mirror ingestion remains a separate operator-controlled process. For an existing PostgreSQL volume, apply any migrations that were introduced after that volume was created, including `006_runtime_traces.sql` and `007_trustworthy_investigation.sql` where not already applied. New Compose volumes load all migration SQL files during initialization. Migration 007 adds the event ledger, hypothesis/evidence relations and project-scoped composite foreign keys; investigation creation now depends on this migration being present.

## Documentation

- [Product requirements](docs/PRODUCT_REQUIREMENTS.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Trust charter](docs/TRUST_CHARTER.md)
- [Code reverse engineering](docs/CODE_REVERSE_ENGINEERING.md)
- [Data model](docs/DATA_MODEL.md)
- [API specification](docs/API_SPEC.md)
- [Security](docs/SECURITY.md)
- [Implementation plan](docs/IMPLEMENTATION_PLAN.md)
- [Evaluation](docs/EVALUATION.md)
- [Roadmap](ROADMAP.md)
- [V1.1 Trustworthy Investigation](docs/V1_1_TRUSTWORTHY_INVESTIGATION.md)

## Safety boundary

Business source systems are read-only. Initial versions do not modify business databases, Elasticsearch documents, source repositories, or deployments. Any future write capability requires a separate authorization design and explicit human approval.

## Optional Elasticsearch setup

Set `ES_BASE_URL`, `ES_ALLOWED_INDEX_PATTERNS`, and either a read-only `ES_API_KEY` or the `ES_USERNAME` / `ES_PASSWORD` pair in the local `.env`. The base URL must be an origin (no embedded credentials/path/query); use a least-privilege Elasticsearch account. The log search API remains disabled unless PostgreSQL evidence persistence is available.
