# TraceRoot AI

> Evidence-driven, trust-first engineering intelligence.

**Core principle:** Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot is designed to say **“I don't know”**, make errors cheap to overturn, and prevent AI-generated mistakes from becoming organizational facts.

## Final product blueprint V5

The V5 target design and engineering requirements are in [FINAL_PRODUCT_BLUEPRINT_V5.md](docs/FINAL_PRODUCT_BLUEPRINT_V5.md).

Supporting specifications:
- [Trust Charter](docs/TRUST_CHARTER_V5.md)
- [Claims, Evidence, Provenance and Trust Model](docs/CLAIMS_EVIDENCE_AND_TRUST_MODEL.md)
- [Code Reverse Engineering](docs/CODE_REVERSE_ENGINEERING_V5.md)
- [Continuous Change and Reconciliation](docs/CONTINUOUS_CHANGE_AND_RECONCILIATION.md)
- [Runtime Patrol and Investigation](docs/RUNTIME_PATROL_AND_INVESTIGATION.md)
- [Read-only Security and Deployment Trust](docs/SECURITY_READ_ONLY_AND_DEPLOYMENT_TRUST.md)
- [Data Model and API Evolution](docs/DATA_MODEL_AND_API_EVOLUTION_V5.md)
- [AI Coding Implementation Playbook](docs/AI_CODING_IMPLEMENTATION_PLAYBOOK_V5.md)
- [Implementation Backlog](docs/IMPLEMENTATION_BACKLOG_V5.md)
- [Evaluation and Trust Metrics](docs/EVALUATION_AND_TRUST_METRICS_V5.md)

## Existing implementation baseline

The investigation branch already contains foundations for project/repository registry, bounded ES search/evidence capture, commit-pinned Git read/source indexing, Go AST and conservative Vue/TypeScript/JavaScript indexing, runtime trace evidence, investigation event ledger, Claims, hypotheses, evidence lifecycle, immutable Claim revisions, bounded evidence collection, dossier, negative knowledge, deployment declarations and commit-diff/reverse-call impact preview.

The V5 documents are a target specification and backlog, not a claim that every capability is implemented. Documented gaps include authenticated user identity/project authorization, authenticated reviewer approvals, trusted signed deployment attestation, full semantic frontend/backend business-flow mapping, autonomous causal synthesis, scheduled patrol and full reconciliation automation. Verify current code and CI before treating any capability as production-ready.

Keep unauthenticated API and telemetry intake private/local or behind an authenticated gateway. Verify real Elasticsearch 7.7.1 write denial and Git mirror isolation before using production sources.

## Quick start

Requirements: Docker Compose v2, Go 1.24+, Node.js 20+.

```bash
cp .env.example .env
docker compose up --build
```

See existing deployment and API documentation for routes and configuration.

## Safety boundary

Business source systems are read-only. Initial versions do not modify business databases, Elasticsearch documents, source repositories or deployments. Any future write capability requires a separate authorization design and explicit human approval.
