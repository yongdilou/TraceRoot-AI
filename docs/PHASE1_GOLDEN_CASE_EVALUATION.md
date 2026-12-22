# Phase 1 — Golden-case evaluation gate

## Scope

This increment creates a deterministic, offline quality gate for the two redacted case
patterns already documented in this repository:

- `logistics-bulk-owner-update`
- `invoice-amount-recalculation`

It does not include production identifiers, raw log records, source code, customer data or
asserted historical ground truth. The manifests describe the investigation work that must
be evidenced before a report can reach human review.

## Implementation

- `backend/internal/goldencase`: embedded manifest catalog, strict manifest validation,
  report contract and deterministic evaluator.
- `backend/internal/goldencase/testdata`: case-specific required checks and evidence types.
- `backend/cmd/golden-case-eval`: offline CLI for a locally prepared redacted report.
- `backend/internal/goldencase/*_test.go`: unit tests for both case manifests and the
  non-overclaim guardrails.

## Evaluator outcomes

| Outcome | Meaning |
|---|---|
| `READY_FOR_HUMAN_REVIEW` | Required evidence-quality checks are complete. This does not confirm the root cause or business correctness. |
| `INCONCLUSIVE` | Required checks/evidence/alternatives are missing, version is unresolved, observability is partial/unknown, or conflicts remain open. |
| `REJECTED` | Invalid evidence provenance, unsupported Claim state, missing taint, prohibited inference or overclaimed conclusion was detected. |

The evaluator never emits `ROOT_CAUSE_CONFIRMED`, never updates an Investigation or Claim,
and never changes an approval or validation state.

## Core guardrails

1. Evidence references must resolve to evidence records with source type, locator, SHA-256
   hash, lifecycle status and non-empty taint labels.
2. Required Git evidence must use a full Commit SHA. A branch name or repository HEAD is
   not a runtime deployment identity.
3. A production-linked conclusion requires a full runtime Commit SHA, deployment ID and
   evidence of signed build provenance, a verified build ID or a verified runtime revision.
   Manual deployment declarations and unverified telemetry alone do not satisfy this gate.
   The CLI does not cryptographically verify signatures or query a deployment controller. The
   `verification_method` field is an upstream assertion; only a separately trusted verifier
   may populate a signed/verified method after checking the attestation. This evaluator checks
   that the referenced attestation evidence is ACTIVE and binds to the exact claimed Commit SHA.
4. `DERIVED_FROM` is lineage, not support. `SUPPORTS` and `QUALIFIES` are evaluated
   separately from `CONTRADICTS`.
5. A Claim marked `EVIDENCE_SUPPORTED` must have active supporting evidence and no
   retained contradicting link. A `CONTESTED` Claim must preserve both sides.
6. Approval, epistemic status and implementation validation are separate fields. An
   `APPROVED` label does not promote an `UNKNOWN` Claim.
7. Partial/unknown observability requires an explicit UNKNOWN code. A negative assertion
   cannot be marked observed or evidence-supported when the evidence window is incomplete.
8. Temporal order and static call relationships alone do not establish causality. Causal
   assertions require a controlled reproduction or intervention.
9. Distinct alternative explanations must be recorded. Open conflicts remain visible.
10. A valid report still requires human review. The evaluator is not a truth oracle.

## Run

From the repository's `backend` directory:

```bash
go test ./internal/goldencase ./cmd/golden-case-eval
go run ./cmd/golden-case-eval -report /path/to/redacted-report.json
```

CLI exit codes:

- `0`: `READY_FOR_HUMAN_REVIEW`
- `3`: `INCONCLUSIVE`
- `1`: `REJECTED`
- `2`: invalid input, unknown case, oversized report or evaluator setup failure

Input is one strict JSON object and is limited to 4 MiB. The CLI performs no network calls,
does not run repository code and does not access source systems. Report files must be
redacted before use; keep production identifiers, hostnames, raw source/log bodies and
credentials outside public fixtures.

## Current limitations

- Test reports use synthetic metadata only. They prove evaluator branches, not either
  incident's historical root cause.
- The manifests are investigation checklists, not a replacement for a verified business
  ground-truth dataset.
- The current repository's deployment baseline declarations are not signed attestations.
  Consequently, those declarations alone cannot satisfy the runtime identity gate.
- Real Elasticsearch 7.7.1 integration, independently reviewed redacted incident fixtures,
  trusted deployment/build evidence and full historical replays remain open.

Phase 1 is therefore still **in progress**. This increment makes its acceptance criteria
executable; it does not claim the two historical investigations are complete.


## Phase 1.2 — read-only Investigation → Golden Case preview

The authenticated endpoint
`GET /api/v1/investigations/{id}/golden-case-evaluation?case_id={manifest_id}`
now provides a deterministic preview derived from existing records:

- Reads the investigation, hypotheses, hypothesis-test records, evidence manifest, related
  project Claims (matched through shared evidence IDs), and unresolved conflicts linked to
  those Claims.
- Preserves Claim evidence relation types, including `DERIVED_FROM`; it does not rewrite
  derivation into support.
- Uses append-only case-check assessment records when present. Unrecorded checks remain `UNKNOWN`; a hypothesis-test `PASS` is never promoted into a case-check `PASS`.
- Keeps runtime identity `UNRESOLVED` even when input anchors declare a commit, deployment,
  or environment. No authenticated build/deployment attestation is available through this
  adapter.
- Keeps observability `UNKNOWN`; absence of an observability coverage record cannot support
  a negative assertion.
- Reads current source locator, source version, content hash, lifecycle and taint metadata for explicitly linked evidence; missing provenance remains missing.

The preview is intentionally not expected to reach `READY_FOR_HUMAN_REVIEW` from the current
Dossier alone. This remains a partial integration: verified runtime attestation, explicit observability
coverage and independently reviewed end-to-end case replays are still required for complete
golden-case acceptance.

No historical incident replay is implied by this endpoint.


### Append-only case-check assessments

Two project-scoped endpoints now support explicit check assessments:

- `POST /api/v1/investigations/{id}/golden-case-check-assessments`
- `GET /api/v1/investigations/{id}/golden-case-check-assessments?case_id={manifest_id}`

A record has a manifest-validated case/check ID, one of `PASS`, `FAIL`, `UNKNOWN` or
`BLOCKED`, a bounded rationale, typed evidence references and the authenticated OIDC
principal subject. PASS requires at least one SUPPORTS reference. Every correction is a new
revision that must supersede the latest recorded revision; database row locks and triggers
enforce the revision chain. Parent records and evidence links reject UPDATE/DELETE. An
Investigation hash-chain event is appended atomically with each assessment.

The evaluator uses the latest revision per required check and reloads each referenced
evidence record's current metadata. Evidence that has since become stale, expired or invalidated
does not retain an effective PASS merely because the assessment was PASS when recorded.
The actor field identifies an authenticated principal; it does not assert that the principal
is a human. A PASS remains an assessment rather than a root-cause or business-truth verdict.


### Human-review workspace

The Investigation workspace now conditionally renders a golden-case assessment panel only
when the runtime capability `append_only_golden_case_check_assessments` is advertised.
Reviewers can select a manifest/check ID, record PASS/FAIL/UNKNOWN/BLOCKED with rationale
and optional typed evidence, inspect the latest revision and create a correction. API calls
reuse the application's authenticated request helper; the panel never handles or persists
the bearer token and never accepts an actor subject from the browser. The server remains the
authority for manifest validation, evidence project scope, lifecycle and revision ordering.

### Phase 1.4 — immutable evaluation snapshots

The API now supports server-derived, append-only snapshots:

- `POST /api/v1/investigations/{id}/golden-case-evaluation-snapshots` creates a snapshot from the current server-side preview; the client supplies only the manifest case ID.
- `GET /api/v1/investigations/{id}/golden-case-evaluation-snapshots?case_id=...` returns bounded metadata summaries.
- `GET /api/v1/investigations/{id}/golden-case-evaluation-snapshots/{snapshot_id}` returns the immutable input and evaluation documents and a recomputed integrity status.

Each snapshot stores manifest version/digest, evaluator version, exact input and evaluation bytes,
SHA-256 fingerprints, assessment revision references, evidence metadata fingerprints, the
authenticated actor subject and request correlation. Snapshot creation and the Investigation
hash-chain event are committed in one PostgreSQL transaction. Database triggers reject UPDATE
and DELETE. Hash verification is tamper-evident internal consistency, not a digital signature
or external source-authenticity guarantee.

The snapshot adapter reads its contributing services sequentially; it does not claim a single
cross-service repeatable-read point in time. Independently verified runtime/build provenance,
explicit observability coverage and independently reviewed historical replay remain open.

### Snapshot history comparison workspace

The Investigation review panel now allows an operator to compare one captured snapshot
with the latest snapshot for the same case. The comparison reports:

- evaluation-status and input-fingerprint changes;
- manifest digest/version and evaluator-version changes;
- added, removed or changed case-check assessment references (revision/status);
- added, removed or changed evidence fingerprints (content hash, source version, lifecycle
  status and taint labels).

The comparison is a metadata diff between two immutable captures. It does not re-run the
evaluator, infer why a value changed, determine root cause or assert that the later snapshot
is more correct. Both snapshots are loaded through the existing project-scoped detail API.

### Controlled historical snapshot re-evaluation

The review workspace can request a server-side re-evaluation of a selected immutable source
snapshot. The caller provides only a reason. The server verifies the source snapshot's input,
manifest and result hashes, extracts the exact historical Manifest and Report captured in that
snapshot, and runs the evaluator version pinned to the source snapshot. It does not query the
current Investigation to replace historical data.

The evaluator is deliberately fail-closed on version availability. A snapshot can remain
integrity-verified even when its historical evaluator is no longer installed; the API returns
a conflict and does not silently run a newer evaluator. The source snapshot is never mutated.

Each re-evaluation creates a separate append-only row with source snapshot hash, manifest
digest, evaluator version, result/status/hash, operator reason, authenticated principal,
request ID and timestamp. The row and `GOLDEN_CASE_SNAPSHOT_REEVALUATED` event are committed
in one transaction; database triggers reject UPDATE/DELETE. Re-evaluation history is available
under the selected snapshot.

This is a historical replay of the captured evaluator input, not a fresh collection of current
evidence, a comparison with live system state, or root-cause confirmation.

### Controlled historical snapshot re-evaluation

The review workspace now exposes a controlled re-evaluation action for a selected immutable
snapshot. The operator supplies only a reason. The server verifies the snapshot's input bytes,
manifest digest and hash envelope, extracts the exact Manifest and Report captured at snapshot
creation, and executes the evaluator version pinned to that source snapshot.

Snapshot integrity and evaluator availability are separate. An older snapshot may remain
`VERIFIED` after its evaluator version has been retired; the API then returns a conflict and
does not silently run a newer evaluator. A malformed historical input is rejected. The source
snapshot itself is never modified.

Each re-evaluation creates an append-only record with source snapshot hash, manifest digest,
evaluator version, result/status/hash, operator reason, authenticated principal, request ID and
timestamp. The record and `GOLDEN_CASE_SNAPSHOT_REEVALUATED` Investigation event commit in the
same PostgreSQL transaction. Database triggers reject UPDATE/DELETE, and the workspace can
inspect the re-evaluation history.

This replays the captured report only. It does not query current Investigation state, collect
new evidence, compare against live systems, or confirm root cause. Hashes are consistency
metadata, not signatures or external source attestations.

### Snapshot capture window and consistency label

The immutable input schema is now versioned as
`traceroot.golden-case-evaluation-input.v3`. It records the overall capture window,
the verification-pass window, both SHA-256 read-set fingerprints, and the explicit status
`READ_SET_MATCHED_TWO_PASSES`. Snapshot creation performs two complete read-only
derivations of the Investigation, Manifest, Report, current assessment revisions,
related Claims, conflicts and warnings. If the canonical read-set fingerprints differ,
the API returns HTTP 409 and does not persist a snapshot. The review panel displays both
pass windows and both fingerprints.

The consistency model is labelled
`DOUBLE_COLLECT_EQUAL_READ_SET_NOT_GLOBAL_REPEATABLE_READ`. A matching second read
detects source changes that are visible between the two collected read sets, but it is not
a transaction, does not prove a globally atomic point-in-time, and cannot exclude a change
that occurs and is reverted between observations. Earlier v2 snapshots remain eligible for
historical re-evaluation under their explicitly weaker sequential-read contract.


### Evaluator semantic-contract identity (Phase 1.5)

Each runtime derives a deterministic evaluator contract descriptor from:
- evaluator version;
- a manually maintained implementation revision (must be bumped when evaluator semantics change without changing the schemas or embedded manifests);
- manifest and evaluation schema versions; and
- the SHA-256 digest of the sorted embedded manifest catalog.

The descriptor is fingerprinted with SHA-256 and registered in the immutable
`golden_case_evaluator_contracts` table. Snapshot and re-evaluation hash envelopes bind
the contract fingerprint and associated metadata. The API startup path registers the
active contract before serving requests; snapshots retain the evaluator implementation
revision, manifest-catalog digest and best-effort Go VCS build information.

Historical snapshots that predate a contract fingerprint remain readable and can pass
their original internal hash verification, but controlled re-evaluation fails closed
because the evaluator contract was not pinned. A different semantic contract is never
silently substituted for the one recorded by a snapshot.

The source revision and dirty flag are best-effort metadata supplied by Go build information.
The semantic contract fingerprint is **not** a SHA-256 of the compiled executable, does not
prove the source tree matches the running binary, and is not a signed build provenance
attestation. Compiled artifact digests, signing identities, trust-root policy, revocation
and independent deployment verification remain open acceptance items.
