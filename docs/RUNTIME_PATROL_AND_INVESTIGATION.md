# Runtime Intelligence, Scheduled Patrol and Investigation Workflow

## 1. Runtime truth boundary

Runtime telemetry is an observation channel, not absolute truth. It may be sampled, delayed, incomplete, forged, malformed or linked to an incorrect deployment declaration. Every conclusion includes source identity, coverage, sampling, retention, time quality and deployment mapping.

## 2. Log source registry

Each ES index pattern records project/environment/service, allowed index pattern, timestamp field/timezone, request/trace/business/entity IDs, error/level/message fields, instance/build/deployment fields, retention/ingestion delay, sampling policy and sensitive-field redaction policy.

The Elasticsearch connector is version-tested for ES 7.7.1. Search templates are typed and bounded; the LLM does not send arbitrary DSL or URLs.

## 3. Log normalization

Normalize event ID, project/environment/service/instance, event and ingestion timestamps, request/trace/span/parent IDs, business IDs, event name/type, level/message template, source file/symbol/line, deployment/build metadata and raw Evidence ID.

Original raw content is retained only as a bounded, redacted snapshot when policy allows.

## 4. Correlation

Priority: Trace ID + parent/span; exact Request ID; explicit event/correlation ID; business ID + scoped time window; service/instance/time/known call pattern as weak correlation.

Each edge stores method, input fields, window, coverage and uncertainty. SAME_REQUEST does not mean CAUSED_BY. BEFORE does not mean CAUSED_BY. If sampling or fields are incomplete, the edge is partial/ambiguous.

## 5. Observability Coverage

For each API/business flow/service track entry coverage, trace propagation, entity ID completeness, business event coverage, outcome coverage, sampling, ingestion delay, retention, timestamp quality, per-instance deployment identity and external dependency visibility.

States: FULL, PARTIAL, LOW, UNKNOWN, NOT_INSTRUMENTED. Define denominators and evidence source. Do not manufacture a single coverage percentage where dimensions are not comparable.

“Not observed in available logs” is the default negative statement. Claiming absence requires demonstrated completeness for that event, scope and time window.

## 6. Deployment identity

Store per-instance build/image/commit/config/feature-flag metadata and validity intervals. Strongest identity: signed build provenance + image digest + deployment inventory. OTel resource attributes are external declarations, not binary attestation. Anonymous/manual declarations remain unverified. Conflicts produce DEPLOYMENT_SOURCE_CONFLICT. Missing identity means VERSION_UNRESOLVED.

## 7. Patrol plans

A PatrolSchedule defines project/environment/service/index scope, timezone/schedule, time-window semantics, query templates/rule versions, checkpoint/cursor, maximum queries/hits/bytes/time/tokens/concurrency, deduplication, severity/escalation, failure/retry, shadow mode and notification policy.

Runs are idempotent; checkpoints advance only after durable result persistence. Retries do not duplicate anomalies.

## 8. Detection layers

Operational: errors, panics, timeouts, retry storms, queue backlogs.

Business: state transitions, amount/quantity invariants, duplicate operations, missing linked entities.

Data access: query fan-out, suspicious empty filters, unusual result size, mass update evidence.

Change-aware: regression after deployment, changed symbol, new contract mismatch.

A code risk is not automatically a runtime defect. A log ERROR is not automatically a business defect. Separate Signal, Anomaly, Investigation, Hypothesis and Defect.

## 9. Negative knowledge and deduplication

Fingerprint candidates use service, environment, event type, normalized message, route/symbol, entity type, deployment and time pattern. Similarity is not identity; grouping retains constituent events.

Before escalating, check active known behavior matching exact scope/conditions, prior false-positive/accepted-risk record, existing investigation/defect, expiry/invalidation and contradictory evidence.

High-risk security/data-integrity events bypass ordinary suppression or require explicit elevated review.

## 10. Investigation workflow

Intake; validate project/environment/permissions; extract anchors; load pinned System Snapshot and boundary; query ES/trace; normalize/build timeline; estimate observability/deployment coverage; identify frontend route/page/API; resolve backend route/handler/call graph; inspect exact source revision/Git history; create competing hypotheses; define expected-if-true/false; search discriminating evidence; attach support/contradiction/context evidence; create conflicts; inspect patterns/reproduction candidates; assess causal support; produce dossier/report with unknowns and next steps.

## 11. Investigation outcome

CONFIRMED means the defined causal chain has been verified with adequate evidence and scope; it does not imply business policy approval. SUPPORTED means evidence favors an explanation but material uncertainty remains. REFUTED means a specific hypothesis was contradicted. INCONCLUSIVE means available evidence cannot discriminate. BLOCKED means access/permission/tool/environment prevents required investigation.

A completed evidence collection is never automatically a root-cause conclusion.

## 12. Patrol-to-investigation gate

Deep investigation is triggered by severity, novelty, recurrence, business impact, evidence quality, coverage and budget. Low-impact duplicates may be summarized; critical high-impact signals with weak evidence must still be surfaced as UNKNOWN rather than silently discarded.

## 13. Shadow mode

Before broad rollout, run patrol without external alerts. Compare with human investigation outcomes, annotate false positives and misses, refine rules and evaluate. Only then expand notification/escalation.
