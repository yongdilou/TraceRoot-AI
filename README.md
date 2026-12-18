# TraceRoot AI

> Evidence-driven engineering intelligence.

**Core principle:** Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot is designed to say **“I don't know”** when evidence is insufficient, make incorrect conclusions cheap to overturn, and prevent AI-generated mistakes from becoming organizational facts.

## V1 foundation

This branch establishes product requirements, architecture, trust charter, code reverse-engineering design, API/data contracts, Go and Vue application shells, PostgreSQL schema, read-only connector boundaries, Docker Compose and CI.

The project registry CRUD, human investigation intake and bounded log-search/evidence-capture path are the first database-backed vertical slices. The ES connector is enabled only when an operator configures its origin, allowlisted indices and read-only credentials. A commit-pinned Git blob reader is implemented as a tested internal adapter; repository registration and API exposure remain planned. This is still a foundation release, not a claim that autonomous root-cause analysis or full-project semantic understanding is already complete.

## Quick start

Requirements: Docker Compose v2, Go 1.24+, Node.js 20+.

```bash
cp .env.example .env
docker compose up --build
```

- API: http://localhost:8080/healthz
- Web: http://localhost:5173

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

## Safety boundary

Business source systems are read-only. Initial versions do not modify business databases, Elasticsearch documents, source repositories, or deployments. Any future write capability requires a separate authorization design and explicit human approval.

## Optional Elasticsearch setup

Set `ES_BASE_URL`, `ES_ALLOWED_INDEX_PATTERNS`, and either a read-only `ES_API_KEY` or the `ES_USERNAME` / `ES_PASSWORD` pair in the local `.env`. The base URL must be an origin (no embedded credentials/path/query); use a least-privilege Elasticsearch account. The log search API remains disabled unless PostgreSQL evidence persistence is available.
