package runtimetrace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidOTLP = errors.New("invalid OTLP/HTTP JSON trace payload")

var (
	traceIDPattern = regexp.MustCompile("^[a-fA-F0-9]{32}$")
	spanIDPattern  = regexp.MustCompile("^[a-fA-F0-9]{16}$")
	commitPattern  = regexp.MustCompile("^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})$")
)

type otlpPayload struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []otlpAttribute `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type otlpAttribute struct {
	Key   string   `json:"key"`
	Value anyValue `json:"value"`
}

type anyValue struct {
	StringValue *string         `json:"stringValue"`
	IntValue    json.RawMessage `json:"intValue"`
	BoolValue   *bool           `json:"boolValue"`
	DoubleValue *float64        `json:"doubleValue"`
}

type otlpSpan struct {
	TraceID        string          `json:"traceId"`
	SpanID         string          `json:"spanId"`
	ParentSpanID   string          `json:"parentSpanId"`
	Name           string          `json:"name"`
	Kind           int32           `json:"kind"`
	StartTime      json.RawMessage `json:"startTimeUnixNano"`
	EndTime        json.RawMessage `json:"endTimeUnixNano"`
	Attributes     []otlpAttribute `json:"attributes"`
	Status         struct {
		Code int32 `json:"code"`
	} `json:"status"`
}

var allowedSpanAttributes = map[string]bool{
	"rpc.system": true,
	"rpc.service": true,
	"rpc.method": true,
	"http.request.method": true,
	"http.route": true,
	"http.response.status_code": true,
	"db.system": true,
	"db.operation.name": true,
	"messaging.system": true,
	"messaging.operation": true,
}

func ParseOTLPJSON(data []byte) ([]Span, error) {
	if len(data) == 0 || len(data) > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload size must be between 1 byte and %d bytes", ErrInvalidOTLP, MaxPayloadBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	var payload otlpPayload
	if err := decoder.Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: malformed JSON", ErrInvalidOTLP)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("%w: trailing JSON content", ErrInvalidOTLP)
	}

	spans := make([]Span, 0)
	seenSpanIDs := make(map[string]bool)
	for _, resourceGroup := range payload.ResourceSpans {
		resource := stringAttributes(resourceGroup.Resource.Attributes)
		serviceName := boundedString(resource["service.name"], 256)
		if serviceName == "" {
			return nil, fmt.Errorf("%w: resource service.name is required", ErrInvalidOTLP)
		}
		serviceNamespace := boundedString(resource["service.namespace"], 256)
		serviceVersion := boundedString(resource["service.version"], 128)
		deploymentID := firstBounded(resource, 256, "deployment.id", "k8s.deployment.name", "process.deployment.id")
		environment := firstBounded(resource, 128, "deployment.environment.name", "deployment.environment")
		commitSHA, commitConflict := resourceCommit(resource)

		for _, scope := range resourceGroup.ScopeSpans {
			for _, source := range scope.Spans {
				if len(spans) >= MaxSpansPerBatch {
					return nil, fmt.Errorf("%w: span count exceeds %d", ErrInvalidOTLP, MaxSpansPerBatch)
				}
				span, err := normalizeSpan(source, serviceName, serviceNamespace, serviceVersion, deploymentID, environment, commitSHA, commitConflict)
				if err != nil {
					return nil, err
				}
				uniqueKey := span.TraceID + ":" + span.SpanID
				if seenSpanIDs[uniqueKey] {
					return nil, fmt.Errorf("%w: duplicate traceId/spanId in one export batch", ErrInvalidOTLP)
				}
				seenSpanIDs[uniqueKey] = true
				spans = append(spans, span)
			}
		}
	}
	if len(spans) == 0 {
		return nil, fmt.Errorf("%w: at least one span is required", ErrInvalidOTLP)
	}
	return spans, nil
}

func normalizeSpan(source otlpSpan, serviceName, namespace, version, deploymentID, environment, commitSHA string, commitConflict bool) (Span, error) {
	traceID := strings.ToLower(strings.TrimSpace(source.TraceID))
	spanID := strings.ToLower(strings.TrimSpace(source.SpanID))
	parentID := strings.ToLower(strings.TrimSpace(source.ParentSpanID))
	if !traceIDPattern.MatchString(traceID) || isZeroHex(traceID) {
		return Span{}, fmt.Errorf("%w: traceId must be a non-zero 16-byte hexadecimal value", ErrInvalidOTLP)
	}
	if !spanIDPattern.MatchString(spanID) || isZeroHex(spanID) {
		return Span{}, fmt.Errorf("%w: spanId must be a non-zero 8-byte hexadecimal value", ErrInvalidOTLP)
	}
	if parentID != "" && (!spanIDPattern.MatchString(parentID) || isZeroHex(parentID)) {
		return Span{}, fmt.Errorf("%w: parentSpanId must be an empty or non-zero 8-byte hexadecimal value", ErrInvalidOTLP)
	}
	name := boundedString(strings.TrimSpace(source.Name), 256)
	if name == "" {
		return Span{}, fmt.Errorf("%w: span name is required", ErrInvalidOTLP)
	}
	if source.Kind < 0 || source.Kind > 5 || source.Status.Code < 0 || source.Status.Code > 2 {
		return Span{}, fmt.Errorf("%w: span kind or status code is outside the OTLP range", ErrInvalidOTLP)
	}
	start, err := parseUnixNano(source.StartTime)
	if err != nil {
		return Span{}, fmt.Errorf("%w: invalid startTimeUnixNano", ErrInvalidOTLP)
	}
	end, err := parseUnixNano(source.EndTime)
	if err != nil || end < start {
		return Span{}, fmt.Errorf("%w: endTimeUnixNano must be >= startTimeUnixNano", ErrInvalidOTLP)
	}
	attributes := make(map[string]string)
	for _, attribute := range source.Attributes {
		if !allowedSpanAttributes[attribute.Key] || attribute.Value.StringValue == nil {
			continue
		}
		maxLength := 256
		if attribute.Key == "http.route" {
			maxLength = 512
		}
		value := boundedString(strings.TrimSpace(*attribute.Value.StringValue), maxLength)
		if value != "" {
			if attribute.Key == "http.request.method" {
				value = strings.ToUpper(value)
			}
			attributes[attribute.Key] = value
		}
	}
	if commitConflict {
		commitSHA = ""
	}
	return Span{
		TraceID: traceID, SpanID: spanID, ParentSpanID: parentID,
		ServiceName: serviceName, ServiceNamespace: namespace, ServiceVersion: version,
		DeploymentID: deploymentID, Environment: environment, CommitSHA: commitSHA,
		Name: name, Kind: source.Kind, StatusCode: source.Status.Code,
		StartTime: time.Unix(0, int64(start)).UTC(), EndTime: time.Unix(0, int64(end)).UTC(),
		DurationNS: int64(end - start), Attributes: attributes,
	}, nil
}

func parseUnixNano(raw json.RawMessage) (uint64, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return 0, ErrInvalidOTLP
	}
	value := strings.TrimSpace(string(raw))
	if len(value) > 0 && value[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return 0, err
		}
	}
	nanos, err := strconv.ParseUint(value, 10, 64)
	if err != nil || nanos == 0 || nanos > uint64(1<<63-1) {
		return 0, ErrInvalidOTLP
	}
	return nanos, nil
}

func resourceCommit(values map[string]string) (string, bool) {
	candidates := make(map[string]bool)
	for _, key := range []string{"vcs.ref.head.revision", "git.commit.id", "service.version"} {
		value := strings.ToLower(strings.TrimSpace(values[key]))
		if commitPattern.MatchString(value) {
			candidates[value] = true
		}
	}
	if len(candidates) > 1 {
		return "", true
	}
	for value := range candidates {
		return value, false
	}
	return "", false
}

func stringAttributes(attributes []otlpAttribute) map[string]string {
	values := make(map[string]string)
	for _, attribute := range attributes {
		if attribute.Value.StringValue != nil {
			values[attribute.Key] = strings.TrimSpace(*attribute.Value.StringValue)
		}
	}
	return values
}

func firstBounded(values map[string]string, max int, keys ...string) string {
	for _, key := range keys {
		if value := boundedString(strings.TrimSpace(values[key]), max); value != "" {
			return value
		}
	}
	return ""
}

func boundedString(value string, max int) string {
	// Do not truncate identity values: a shortened service or RPC field could
	// accidentally match a different registered repository or static symbol.
	if len(value) > max {
		return ""
	}
	return value
}

func isZeroHex(value string) bool {
	for _, char := range value {
		if char != '0' {
			return false
		}
	}
	return true
}
