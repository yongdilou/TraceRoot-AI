package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
)

// InsertTraceEvidence stores a sanitized OTLP batch and its span index atomically.
// Raw OTLP payloads and non-allowlisted span attributes are never persisted.
func (r *EvidenceRepository) InsertTraceEvidence(
	ctx context.Context,
	projectID string,
	spans []runtimetrace.Span,
) (runtimetrace.IngestResult, error) {
	if len(spans) == 0 || len(spans) > runtimetrace.MaxSpansPerBatch {
		return runtimetrace.IngestResult{}, runtimetrace.ErrInvalidOTLP
	}
	payload := map[string]any{
		"protocol": "OTLP_HTTP_JSON",
		"spans": spans,
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}
	sum := sha256.Sum256(payloadJSON)
	payloadHash := hex.EncodeToString(sum[:])

	traceIDs := make(map[string]bool)
	for _, span := range spans {
		traceIDs[span.TraceID] = true
	}
	locator, err := json.Marshal(map[string]any{
		"protocol": "OTLP_HTTP_JSON",
		"span_count": len(spans),
		"trace_count": len(traceIDs),
	})
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}
	provenance, err := json.Marshal(map[string]any{
		"source_type": "OPENTELEMETRY",
		"transport": "OTLP_HTTP_JSON",
		"collection_method": "PUSH_RECEIVER",
		"captured_at": time.Now().UTC().Format(time.RFC3339Nano),
		"normalization_profile": "otlp-safe-attributes-v1",
	})
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}
	taint, _ := json.Marshal([]string{"untrusted_runtime_telemetry", "external_source", "allowlisted_attributes"})

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}
	defer tx.Rollback(ctx)

	var evidenceID string
	err = tx.QueryRow(ctx, `
		INSERT INTO evidence (
			project_id, evidence_type, source_locator, source_version,
			content_hash, provenance, taint_labels, lifecycle_status
		) VALUES ($1, 'OTEL_TRACE', $2, NULL, $3, $4, $5, 'ACTIVE')
		RETURNING id::text
	`, projectID, locator, payloadHash, provenance, taint).Scan(&evidenceID)
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO evidence_payloads (evidence_id, payload, payload_sha256)
		VALUES ($1, $2, $3)
	`, evidenceID, payloadJSON, payloadHash)
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}
	var batchID string
	err = tx.QueryRow(ctx, `
		INSERT INTO runtime_trace_batches (project_id, evidence_id, protocol, span_count)
		VALUES ($1, $2, 'OTLP_HTTP_JSON', $3)
		RETURNING id::text
	`, projectID, evidenceID, len(spans)).Scan(&batchID)
	if err != nil {
		return runtimetrace.IngestResult{}, err
	}

	result := runtimetrace.IngestResult{EvidenceID: evidenceID, IngestedSpans: len(spans)}
	for _, span := range spans {
		snapshotID, snapshotStatus, err := resolveRuntimeSnapshot(ctx, tx, projectID, span)
		if err != nil {
			return runtimetrace.IngestResult{}, err
		}
		if snapshotStatus == "RESOLVED" {
			result.SnapshotLinkedSpans++
		}
		symbolID, symbolStatus, err := resolveRuntimeSymbol(ctx, tx, snapshotID, span)
		if err != nil {
			return runtimetrace.IngestResult{}, err
		}
		if symbolStatus == "RESOLVED" {
			result.SymbolLinkedSpans++
		}
		attributes, err := json.Marshal(span.Attributes)
		if err != nil {
			return runtimetrace.IngestResult{}, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO runtime_spans (
				batch_id, project_id, trace_id, span_id, parent_span_id,
				service_name, service_namespace, service_version, deployment_id,
				environment, commit_sha, operation_name, span_kind, status_code,
				start_time, end_time, duration_ns, attributes,
				snapshot_id, snapshot_match_status, symbol_id, symbol_match_status
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
				$13, $14, $15, $16, $17, $18, NULLIF($19, '')::uuid, $20,
				NULLIF($21, '')::uuid, $22
			)
		`, batchID, projectID, span.TraceID, span.SpanID, span.ParentSpanID,
			span.ServiceName, span.ServiceNamespace, span.ServiceVersion, span.DeploymentID,
			span.Environment, span.CommitSHA, span.Name, span.Kind, span.StatusCode,
			span.StartTime, span.EndTime, span.DurationNS, attributes,
			snapshotID, snapshotStatus, symbolID, symbolStatus)
		if err != nil {
			return runtimetrace.IngestResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return runtimetrace.IngestResult{}, err
	}
	return result, nil
}

// Snapshot linking is intentionally exact: resource service.name must equal
// repositories.name and a full commit SHA must match one indexed snapshot.
func resolveRuntimeSnapshot(
	ctx context.Context,
	tx pgx.Tx,
	projectID string,
	span runtimetrace.Span,
) (string, string, error) {
	if span.CommitSHA == "" || span.ServiceName == "" {
		return "", "UNRESOLVED", nil
	}
	rows, err := tx.Query(ctx, `
		SELECT ss.id::text
		FROM repositories r
		JOIN source_snapshots ss ON ss.repository_id = r.id
		WHERE r.project_id = $1 AND r.name = $2 AND ss.commit_sha = $3
		LIMIT 2
	`, projectID, span.ServiceName, span.CommitSHA)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	var matches []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", "", err
		}
		matches = append(matches, id)
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	if len(matches) == 1 {
		return matches[0], "RESOLVED", nil
	}
	if len(matches) > 1 {
		return "", "AMBIGUOUS", nil
	}
	return "", "UNRESOLVED", nil
}

// Runtime spans link only to exact static declarations in the exactly matched
// commit snapshot: Proto RPC metadata or a Gin route template for SERVER spans.
func resolveRuntimeSymbol(
	ctx context.Context,
	tx pgx.Tx,
	snapshotID string,
	span runtimetrace.Span,
) (string, string, error) {
	if snapshotID == "" {
		return "", "UNRESOLVED", nil
	}
	serviceName := span.Attributes["rpc.service"]
	methodName := span.Attributes["rpc.method"]
	if serviceName != "" && methodName != "" {
		rows, err := tx.Query(ctx, `
			SELECT id::text
			FROM code_symbols
			WHERE snapshot_id = $1
			  AND symbol_kind = 'PROTO_RPC'
			  AND name = $2
			  AND metadata->>'service_name' = $3
			LIMIT 2
		`, snapshotID, methodName, serviceName)
		if err != nil {
			return "", "", err
		}
		defer rows.Close()
		var matches []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return "", "", err
			}
			matches = append(matches, id)
		}
		if err := rows.Err(); err != nil {
			return "", "", err
		}
		if len(matches) == 1 {
			return matches[0], "RESOLVED", nil
		}
		if len(matches) > 1 {
			return "", "AMBIGUOUS", nil
		}
		return "", "UNRESOLVED", nil
	}

	// Gin routes are linked only from SERVER spans with an explicit HTTP method
	// and OpenTelemetry http.route template. Span names and raw URLs are ignored.
	if span.Kind != 2 {
		return "", "UNRESOLVED", nil
	}
	httpMethod := strings.ToUpper(strings.TrimSpace(span.Attributes["http.request.method"]))
	switch httpMethod {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return "", "UNRESOLVED", nil
	}
	httpRoute, validRoute := runtimetrace.CanonicalHTTPRoute(span.Attributes["http.route"])
	if !validRoute {
		return "", "UNRESOLVED", nil
	}

	rows, err := tx.Query(ctx, `
		SELECT cs.id::text, e.target_ref
		FROM code_edges e
		JOIN code_symbols cs ON cs.id = e.source_symbol_id
		WHERE e.snapshot_id = $1
		  AND e.relation_type = 'DECLARES_ROUTE'
		  AND e.metadata->>'http_method' = $2
		  AND e.metadata->>'route_path_resolved' = 'true'
		LIMIT 1001
	`, snapshotID, httpMethod)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	var matches []string
	candidateCount := 0
	for rows.Next() {
		var id, targetRef string
		if err := rows.Scan(&id, &targetRef); err != nil {
			return "", "", err
		}
		candidateCount++
		parts := strings.SplitN(targetRef, " ", 2)
		if len(parts) != 2 || parts[0] != httpMethod {
			continue
		}
		candidateRoute, ok := runtimetrace.CanonicalHTTPRoute(parts[1])
		if ok && candidateRoute == httpRoute {
			matches = append(matches, id)
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	if candidateCount > 1000 {
		// The route candidate set was truncated; do not claim uniqueness.
		return "", "AMBIGUOUS", nil
	}
	if len(matches) == 1 {
		return matches[0], "RESOLVED", nil
	}
	if len(matches) > 1 {
		return "", "AMBIGUOUS", nil
	}
	return "", "UNRESOLVED", nil
}

func (r *EvidenceRepository) ListRuntimeSpans(
	ctx context.Context,
	filter runtimetrace.SpanFilter,
) ([]runtimetrace.SpanView, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			b.evidence_id::text,
			rs.trace_id, rs.span_id, rs.parent_span_id,
			rs.service_name, rs.service_namespace, rs.service_version,
			rs.deployment_id, rs.environment, rs.commit_sha,
			rs.operation_name, rs.span_kind, rs.status_code,
			rs.start_time, rs.end_time, rs.duration_ns, rs.attributes,
			COALESCE(rs.snapshot_id::text, ''),
			rs.snapshot_match_status,
			COALESCE(cs.symbol_key, ''),
			COALESCE(cs.symbol_kind, ''),
			rs.symbol_match_status
		FROM runtime_spans rs
		JOIN runtime_trace_batches b ON b.id = rs.batch_id
		LEFT JOIN code_symbols cs ON cs.id = rs.symbol_id
		WHERE rs.project_id = $1
		  AND ($2 = '' OR rs.trace_id = $2)
		  AND ($3 = '' OR rs.service_name = $3)
		ORDER BY rs.start_time DESC
		LIMIT $4
	`, filter.ProjectID, filter.TraceID, filter.ServiceName, filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]runtimetrace.SpanView, 0)
	for rows.Next() {
		var item runtimetrace.SpanView
		var attributes []byte
		if err := rows.Scan(
			&item.EvidenceID, &item.TraceID, &item.SpanID, &item.ParentSpanID,
			&item.ServiceName, &item.ServiceNamespace, &item.ServiceVersion,
			&item.DeploymentID, &item.Environment, &item.CommitSHA,
			&item.Name, &item.Kind, &item.StatusCode,
			&item.StartTime, &item.EndTime, &item.DurationNS, &attributes,
			&item.SnapshotID, &item.SnapshotMatchStatus, &item.SymbolKey, &item.SymbolKind, &item.SymbolMatchStatus,
		); err != nil {
			return nil, err
		}
		if len(attributes) > 0 {
			if err := json.Unmarshal(attributes, &item.Attributes); err != nil {
				return nil, err
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
