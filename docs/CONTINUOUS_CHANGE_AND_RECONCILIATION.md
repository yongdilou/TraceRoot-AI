# Continuous Change, Impact Analysis and Knowledge Reconciliation

## 1. Core rule

A Git change is not automatically a business requirement change. A changed file, symbol or line triggers impact analysis; only evidence-backed semantic change candidates create requirement proposals.

## 2. Change sources

Git push/merge/release webhooks, scheduled read-only polling by controlled ingestion, operator sync, deployment events, parser/analyzer/prompt/model upgrades, configuration/feature-flag changes and external rule/document revisions. All events are idempotent and tied to exact before/after revisions.

## 3. Multi-repository snapshots

Each snapshot records exact repository commit/tree independently, plus environment, deployments, configs, feature flags, dependency manifests and analyzer versions. Never assume multiple repositories represent one synchronized instant unless an explicit release manifest proves it.

## 4. Symbol-level invalidation

Resolve base/target ancestry; diff each repository; parse changed blobs; compare normalized symbols; remove stale edges only in candidate snapshot; compute reverse dependants; expand impact closure by typed edge family; invalidate semantic cache entries whose context changed; mark dependent validation/evidence freshness stale; create RequirementChangeProposal and Conflict candidates; run consistency/integrity checks; publish atomically.

## 5. Cache keys

File parser: Git blob SHA + parser version + parser configuration hash.

Symbol analysis: normalized AST hash + dependency context hash.

API mapping: normalized route/method/schema + gateway configuration version.

LLM semantic result: normalized input + provider/model + prompt/schema/inference parameters.

Rule/test result: exact source snapshot + rule/test version + environment/container image.

Do not reuse cached results when model, prompt, parser, dependency context or schema changes.

## 6. Reanchoring

For code evidence, map using repository, commit, blob SHA, qualified symbol and symbol content hash. If a new unique equivalent exists, record REANCHORED_FROM. If absent, changed semantically or ambiguous, mark stale. Never silently update old citation.

For ES evidence, retain source locator and a redacted bounded snapshot subject to retention policy. Expiry marks UNAVAILABLE/EXPIRED; it does not erase historic investigation.

## 7. Parser upgrades

A parser upgrade creates a new full parse generation: preserve prior output, parse exact snapshots, compare symbols/edges/coverage, reanchor only unique matches, create conflicts for material mapping changes, keep ambiguous edges unresolved, publish only after validation.

## 8. Full reconciliation

Run periodically and after high-impact parser/model changes. Detect missed webhooks, inventory drift, deleted symbols, orphan edges, cache mismatch, stale evidence and knowledge referencing superseded snapshots. Produce reconciliation run ID, old/new snapshot IDs, candidate changes, affected Claims/Reports/Tests/Negative Knowledge, unresolved differences, repair proposals, reviewer and outcome.

No silent mutation. Corrections use append-only revision/decision events.

## 9. Snapshot activation

Only READY snapshots become ACTIVE. Atomic pointer swap after checks. Failed candidates remain FAILED and never displace active. Reports pin the snapshot used for analysis.

## 10. Impact semantics

Direct source evidence overlap means POTENTIALLY_AFFECTED, not disproven. Transitive call-graph reachability is structural impact, not proof a claim became false or a branch executed. Requirement proposals need bounded semantic re-analysis and evidence.
