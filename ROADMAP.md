# Roadmap

## V1 foundation
- [x] Product, architecture and trust principles documented.
- [x] Go API and Vue application bootstrap.
- [x] PostgreSQL project/repository registry APIs.
- [x] Bounded typed Elasticsearch search with redacted evidence capture.
- [x] Commit-pinned read-only Git file reads and structural code indexing.
- [x] Go AST/go-types indexing plus conservative Vue/TypeScript/JavaScript structural scanning.
- [x] Read-only ES/Git boundaries, Docker Compose and CI baseline.
- [ ] Automated, operator-approved Git mirror ingestion and a real Elasticsearch 7.7.1 integration environment.
- [ ] Authentication, authorization, secret manager and production deployment controls.
- [ ] Golden-case validation against the logistics and invoice incidents.

## V1.1 Trustworthy investigation foundations
- [x] Additive per-investigation event ledger with serialized append and hash-chain verification.
- [x] Atomic investigation intake and event creation.
- [x] Cursor-based read-only event timeline.
- [x] Hypothesis creation, typed evidence relations, falsification fields and guarded status transitions.
- [x] Evidence lifecycle transitions with append-only lifecycle event history.
- [x] Project-scoped hypothesis/evidence relationships and migration assertions.
- [ ] Reviewer identity, authenticated review decisions and final investigation completion gate.
- [ ] Golden-case evidence manifests, negative evidence and alternative-hypothesis coverage.

## V1.2 Code intelligence
- [x] Commit-scoped source inventory, snapshots, symbols and typed edges.
- [x] Go AST extraction and conditional go/types cross-package call resolution for complete in-snapshot packages.
- [x] Literal Gin route declaration and route-to-handler mapping when statically resolvable.
- [x] Vue SFC and TypeScript/JavaScript declaration/import scanning.
- [ ] Full module/workspace resolution; TypeScript compiler-backed parsing; cross-layer business-flow joins and impact analysis.

## V1.5 Knowledge governance
- [x] Claim registry with AS-IS, BUSINESS_RULE, REQUIREMENT, INFERENCE, ASSUMPTION, GAP, UNKNOWN and CONSTRAINT types.
- [x] Evidence relations and guarded epistemic status transitions.
- [x] Claim and investigation append-only event histories.
- [x] Conflict registry (create/list); final conflict review and resolution remain gated.
- [x] Evidence ACTIVE/STALE/EXPIRED/UNAVAILABLE/INVALIDATED lifecycle.
- [x] Immutable Claim revision lineage: successor creation, supersedes links and independent approval/validation state preservation.
- [ ] Authenticated reviewers, RBAC/ABAC and approved conflict-resolution workflow.
- [ ] Negative knowledge, correction propagation and content-addressed knowledge snapshots.

## V1.6 Bounded evidence collection
- [x] Manual run endpoint uses only investigation-persisted anchors and budgets.
- [x] Fixed connectors: exact Trace ID lookup, typed log search over one concrete index and explicit time window, same-project commit-pinned CodeGraph lookup and bounded source-file capture.
- [x] Query budget, shared 25-second connector deadline, capped result counts and no arbitrary shell/URL/SQL/ES DSL/Git commands.
- [x] Per-run UUID, append-only tool-step rows and matching hash-chained event entries.
- [x] Explicit SKIPPED/BLOCKED/FAILED/TIMED_OUT outcomes; no fabricated root cause.
- [x] Hypothesis test definitions with explicit expected-if-true/false observations and stable test keys.
- [x] Single-write PASS/FAIL/INCONCLUSIVE/BLOCKED/STALE outcomes with required rationale and ANONYMOUS actor metadata.
- [x] Append-only test-evidence links with typed relation, content hash and taint metadata; atomic hash-chain events.
- [ ] Automated hypothesis-guided test planning and discriminating-test suggestions with evaluation.
- [ ] LLM-based causal synthesis with calibrated uncertainty and contradiction handling.
- [ ] Asynchronous job execution, recurring patrol and code-change reconciliation.

## V1.7 Hypothesis test governance
- [x] Create/read hypothesis tests with stable test keys and typed test kinds.
- [x] Record one immutable result with an explanatory note; reruns/corrections require a new test key.
- [x] Attach only ACTIVE project-scoped evidence to test execution records.
- [x] Preserve event history for test definition, result and evidence attachment.
- [x] Keep test outcome, hypothesis status and Claim epistemic/approval/validation states independent.
- [ ] Authenticated reviewer identity and verified human-review workflow.
- [ ] Automated test execution; current API records declared test methods and outcomes but does not execute them.

## Explicit non-deliverables
Autonomous root-cause analysis, complete project understanding, calibrated model confidence and production security certification are not claimed complete. A successful V1.6 collection pass is still INCONCLUSIVE / NOT_EVALUATED until evidence is assessed against explicit hypotheses and validated against ground truth. V1.7 test PASS/FAIL records are scoped test observations, not automatic hypothesis decisions or business truth.


## V1.8 Investigation evidence dossier
- [x] Add a read-only investigation dossier endpoint consolidating investigation metadata, hypotheses, test outcomes and evidence relations.
- [x] Build a deduplicated evidence manifest preserving evidence type, content hash, lifecycle state, taint labels and provenance references.
- [x] Group bounded collection steps by run ID and retain evidence IDs surfaced in step summaries.
- [x] Verify the complete investigation event hash chain when the full history is within the read cap; disclose truncated or broken histories.
- [x] Add a capability-gated Vue dossier panel with interpretation limits.
- [ ] Implement authenticated project-level access control before exposing dossiers outside a trusted local/private environment.


## V1.9 Negative knowledge and evidence conflict graph
- [x] Reuse the pre-existing negative_knowledge table; add a bounded statement field, same-project evidence junctions and a per-record append-only hash-linked event ledger.
- [x] Create and list negative findings with explicit scope, conditions, evidence, expiry and invalidation conditions.
- [x] Invalidate a finding by appending a reasoned event rather than rewriting the original record.
- [x] Preserve legacy rows as LEGACY_UNAUDITED; do not retroactively grant provenance.
- [x] Derive negative knowledge dependency freshness from linked evidence lifecycle and expiry at read time.
- [x] Add a project-scoped read-only graph over explicit Claim conflicts and recorded CONTRADICTS links across Claims, Hypotheses and Hypothesis Tests.
- [x] Expose evidence lifecycle/expiry freshness, content hashes and taint labels in graph evidence nodes.
- [ ] Authenticated project-level access control, signed evidence attestations, and scheduled freshness reconciliation remain future work.


## V2.0 Knowledge reconciliation preview
- [x] Add a bounded, read-only project preview over explicit Claim, Hypothesis, Hypothesis Test and Negative Knowledge evidence dependencies.
- [x] Detect evidence lifecycle and expiry conditions without rewriting prior assessments.
- [x] Compare commit-pinned Git evidence against the same repository/path in later indexed snapshots.
- [x] Distinguish changed content, missing source path, incomplete snapshot, missing original baseline and no newer indexed baseline.
- [x] Expose revalidation candidates and interpretation limits in the Vue governance panel.
- [x] Add API/service tests for input bounds, response semantics and read-only preview wiring.
- [ ] Register authoritative environment/deployment baselines and reconcile runtime-reported commit/deployment metadata against them.
- [ ] Add diff-level impact analysis from changed files/symbols to linked claims and hypothesis tests.
- [ ] Add authenticated reviewer actions for explicit revalidation decisions; no automatic state transitions are allowed.
- [ ] Add scheduled read-only preview generation only after authentication, tenant authorization, retention and operator-notification controls exist.


## V2.1 Deployment baseline declarations and Git version relations
- [x] Add an append-only environment-scoped deployment declaration registry, keyed by project, registered repository and environment.
- [x] Preserve anonymous manual declarations and unverified OTel observations as distinct provenance classes.
- [x] Require OTel-reported records to match an ACTIVE, unexpired same-project trace evidence tuple exactly.
- [x] Reject deployment baseline UPDATE/DELETE and expose a canonical record integrity digest without treating it as a signature.
- [x] Add bounded list/create/compare APIs and a Vue deployment baseline workbench.
- [x] Add safe local Git commit ancestry checks using full SHA inputs and a read-only mirror; classify shallow/missing history as UNKNOWN.
- [ ] Authenticated deployment attestations, trusted collector identity and reviewer verification.
- [ ] Signed build/release provenance and deployment controller integrations.
- [ ] Connect verified environment baselines to reconciliation impact analysis only after their trust policy is implemented.


## V2.2 Commit-diff impact preview
- [x] Add a bounded path-only Git diff between a declared environment baseline and a candidate commit, only when candidate ancestry is verified.
- [x] Keep shallow/missing/diverged history as UNKNOWN or not-eligible; do not fabricate a path impact list.
- [x] Compare exact baseline and candidate structural indexes and expose available symbols, parse status and source hashes per changed file.
- [x] Trace direct source evidence matches into linked Claims, Hypotheses, Hypothesis Tests and Negative Knowledge.
- [x] Mark returned knowledge links as POTENTIALLY_AFFECTED; no knowledge state, assessment, evidence lifecycle or deployment record is mutated.
- [x] Add API, service and Git path-diff tests; expose the result in the deployment baseline workbench.

## V2.3 Bounded transitive code impact
- [x] Traverse reverse CALLS and EXECUTES_SQL edges from changed-file symbols in exact baseline and candidate snapshots independently.
- [x] Bound traversal to depth 4, 300 nodes and 600 edges per snapshot; expose seed/node/edge counts and depth/node/edge truncation.
- [x] Count unresolved call/SQL relationships and disclose changed-file index gaps and partial snapshots.
- [x] Keep indirect code reachability separate from direct source-evidence links; do not synthesize indirect Claim/Hypothesis impacts or root-cause claims.
- [x] Add a partial reverse-traversal index, migration assertion, backend service/HTTP tests, API documentation and baseline workbench visualization.
- [ ] Add an authenticated reviewer decision workflow and append-only revalidation records. Actor identity and decision authority must remain explicit; unauthenticated actions cannot be labelled verified human review.
- [ ] Implement trusted deployment/build attestations with issuer identity, verification policy, trust-root rotation, replay protection and revocation before upgrading baseline trust.

## V5.0 engineering integration status

The current repository branch already contains a working foundation and a substantial
set of versioned implementation slices. The full V5.0 product is not complete. See
[the V5.0 implementation baseline](docs/V5_IMPLEMENTATION_BASELINE.md) for verified
implemented/partial/planned boundaries, phase gates and golden-case acceptance criteria.

## Phase 1.1 Golden-case evaluation gate

- [x] Add machine-readable redacted acceptance manifests for the logistics and invoice case patterns.
- [x] Add a deterministic evaluator for required checks, typed evidence, hashes, lifecycle, taint, claim/evidence relations, alternatives, deployment identity and observability unknowns.
- [x] Reject unsupported negative assertions, causal assertions based only on temporal ordering, and evidence relations that misuse DERIVED_FROM as SUPPORTS.
- [x] Add an offline CLI and unit tests for ready-for-review, inconclusive and rejected outcomes.
- [ ] Bind independently reviewed, production-derived redacted fixtures to the manifests and run both complete historical case replays.
- [ ] Add verified deployment/build attestations and a real ES 7.7.1 integration environment before claiming end-to-end golden-case acceptance.

The tests use synthetic metadata only to exercise evaluator behavior. They are not the
historical incidents, not ground truth, and not evidence that either case is solved.


### Phase 1.2 — Golden Case adapter

- [x] Add authenticated, project-scoped read-only evaluation preview over an Investigation dossier.
- [x] Link only Claims that share evidence IDs with the investigation dossier; preserve typed evidence relations and open conflicts.
- [x] Keep case checks UNKNOWN until a persisted case-check assessment exists; never translate a hypothesis-test PASS into a case-check PASS.
- [x] Preserve unresolved runtime identity and observability coverage; do not invent source locator/version metadata.
- [x] Feed latest case-check assessments and current evidence lifecycle/provenance into the evaluator preview.
- [x] Persist append-only, authenticated-principal-attributed case-check assessments with typed evidence references and latest-revision correction chains.
- [ ] Extend evidence dossier records with canonical source locator and source version, then connect trusted runtime/build attestation and observability coverage providers.

### Phase 1.4 — Golden Case evaluation snapshots

- [x] Persist server-derived evaluation snapshots with manifest/evaluator identity and SHA-256 input/result fingerprints.
- [x] Capture assessment revision IDs and evidence IDs/content hashes/source versions/lifecycle/taint metadata used by the evaluation.
- [x] Commit snapshot rows and Investigation hash-chain events atomically; reject snapshot UPDATE/DELETE.
- [x] Add bounded snapshot list/detail endpoints with integrity re-verification.
- [x] Add a human-facing snapshot history/detail workspace and metadata comparison against the latest capture, including assessment and evidence fingerprint changes.
- [x] Record and display snapshot capture start/end timestamps and an explicit sequential-read consistency label.
- [x] Add controlled, version-pinned re-evaluation against the exact historical Manifest and Report captured in a selected snapshot; persist append-only result history and Investigation events.
- [x] Reject tampered/mismatched source snapshots and unavailable historical evaluator versions without silently substituting a newer evaluator.
- [ ] Provide a cross-service consistent read boundary or explicit source revision tokens before describing snapshots as a globally atomic point-in-time.

Snapshot hashes are tamper-evident consistency metadata only. They are not signatures, source authenticity attestations or root-cause confirmation. The current adapter records exactly the data returned by its sequential reads and makes that limitation explicit.


### Phase 1.5 — evaluator semantic-contract identity

- [x] Derive a deterministic evaluator contract fingerprint from evaluator version, manually maintained implementation revision, schema versions and the embedded manifest-catalog digest.
- [x] Register evaluator contract descriptors in an immutable PostgreSQL registry during API startup.
- [x] Bind the evaluator contract fingerprint and best-effort Go VCS/build metadata into snapshot and historical re-evaluation hash envelopes.
- [x] Expose evaluator identity through runtime capabilities and the snapshot review workspace.
- [x] Reject historical re-evaluation when the source snapshot has no contract fingerprint or the active evaluator contract differs; retain read-only access and internal integrity verification for legacy snapshots.
- [ ] Add compiled artifact SHA-256, signed build provenance, trusted issuer verification, trust-root rotation and revocation.
- [ ] Verify that the deployed runtime binary corresponds to the attested build artifact before upgrading runtime identity to verified.
