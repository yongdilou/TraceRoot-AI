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
		RequestID: "req-123", TraceID: "trace-456",
		CommitSHA: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		DeploymentID: "deploy-123", Environment: "staging", Limit: 25,
	})
	if err != nil { t.Fatal(err) }
	body, err := BuildQuery(input, DefaultFieldNames())
	if err != nil { t.Fatal(err) }
	var value map[string]any
	if err := json.Unmarshal(body,&value); err != nil { t.Fatal(err) }
	if value["size"] != float64(25) { t.Fatalf("unexpected size: %v",value["size"]) }
	raw:=string(body)
	for _, expected := range []string{"request_id.keyword","trace_id.keyword","git_commit_sha.keyword","deployment_id.keyword","environment.keyword","@timestamp","req-123","trace-456","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","deploy-123","staging"} {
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

func TestNormalizeRejectsMultiIndexAndWildcardInputs(t *testing.T) {
	now:=time.Now().UTC()
	for _, index:=range []string{"app-*","app-a,secret","app/a","UpperCase","../logs"} {
		input:=SearchInput{
			ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
			Index:index,From:now.Add(-time.Minute).Format(time.RFC3339),
			To:now.Format(time.RFC3339),RequestID:"req",
		}
		if _,err:=Normalize(input);err==nil {t.Fatalf("expected index %q to be rejected",index)}
	}
}

func TestBuildQueryRejectsUnsafeConfiguredFieldNames(t *testing.T) {
	now:=time.Now().UTC()
	input,err:=Normalize(SearchInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",Index:"app-logs",
		From:now.Add(-time.Minute).Format(time.RFC3339),To:now.Format(time.RFC3339),
		RequestID:"req",
	})
	if err!=nil {t.Fatal(err)}
	fields:=DefaultFieldNames()
	fields.RequestID="request_id] } , \"match_all\": {"
	if _,err:=BuildQuery(input,fields);err==nil {t.Fatal("unsafe configured field name must be rejected")}
}

func TestNormalizeValidatesCommitSHAAndAcceptsDeploymentAnchors(t *testing.T) {
	now := time.Now().UTC()
	input := SearchInput{ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11", Index:"app-logs",
		From:now.Add(-time.Minute).Format(time.RFC3339), To:now.Format(time.RFC3339),
		CommitSHA:"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", DeploymentID:"deploy-123", Environment:"staging"}
	normalized, err := Normalize(input)
	if err != nil { t.Fatal(err) }
	if normalized.CommitSHA != strings.ToLower(input.CommitSHA) { t.Fatalf("commit SHA not normalized: %q", normalized.CommitSHA) }
	for _, invalid := range []string{"abc", strings.Repeat("g",40), strings.Repeat("a",39)} {
		input.CommitSHA = invalid
		if _, err := Normalize(input); err == nil { t.Fatalf("expected invalid SHA %q to fail", invalid) }
	}
}
