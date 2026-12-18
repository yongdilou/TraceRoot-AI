package logsearch

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuildQueryUsesOnlyTypedFilters(t *testing.T) {
	now := time.Now().UTC()
	input, err := Normalize(SearchInput{
		ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Index: "app-logs-2026",
		From: now.Add(-10*time.Minute).Format(time.RFC3339),
		To: now.Format(time.RFC3339),
		RequestID: "req-123", TraceID: "trace-456", Limit: 25,
	})
	if err != nil { t.Fatal(err) }
	body, err := BuildQuery(input, DefaultFieldNames())
	if err != nil { t.Fatal(err) }
	var value map[string]any
	if err := json.Unmarshal(body,&value); err != nil { t.Fatal(err) }
	if value["size"] != float64(25) { t.Fatalf("unexpected size: %v",value["size"]) }
	raw:=string(body)
	for _, expected := range []string{"request_id.keyword","trace_id.keyword","@timestamp","req-123","trace-456"} {
		if !strings.Contains(raw,expected) { t.Fatalf("expected %q in query %s",expected,raw) }
	}
	if strings.Contains(raw,"script") { t.Fatalf("query builder must not emit script DSL: %s",raw) }
}

func TestNormalizeRejectsMissingAnchorAndLargeWindow(t *testing.T) {
	now:=time.Now().UTC()
	base:=SearchInput{ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",Index:"app-logs"}
	base.From=now.Add(-time.Hour).Format(time.RFC3339)
	base.To=now.Format(time.RFC3339)
	if _,err:=Normalize(base); err==nil { t.Fatal("expected missing correlation anchor rejection") }
	base.RequestID="req"
	base.From=now.Add(-8*24*time.Hour).Format(time.RFC3339)
	if _,err:=Normalize(base); err==nil { t.Fatal("expected overlong window rejection") }
}

func TestNormalizeRejectsInvalidProjectAndLimit(t *testing.T) {
	now:=time.Now().UTC()
	base:=SearchInput{ProjectID:"bad",Index:"index",From:now.Add(-time.Minute).Format(time.RFC3339),To:now.Format(time.RFC3339),RequestID:"r"}
	if _,err:=Normalize(base); err==nil { t.Fatal("expected invalid project ID rejection") }
	base.ProjectID="d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	base.Limit=101
	if _,err:=Normalize(base); err==nil { t.Fatal("expected excessive limit rejection") }
}
