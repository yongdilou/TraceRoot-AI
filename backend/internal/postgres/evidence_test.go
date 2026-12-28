package postgres

import (
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
)

func TestQueryAnchorHashIncludesRuntimeVersionFields(t *testing.T) {
	base := logsearch.NormalizedSearch{
		SearchInput: logsearch.SearchInput{
			From: "2026-12-18T09:00:00Z",
			To:   "2026-12-18T09:15:00Z",
		},
	}
	baseHash := queryAnchorHash(base)
	cases := map[string]func(*logsearch.NormalizedSearch){
		"commit_sha": func(value *logsearch.NormalizedSearch) { value.CommitSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" },
		"deployment_id": func(value *logsearch.NormalizedSearch) { value.DeploymentID = "deploy-123" },
		"environment": func(value *logsearch.NormalizedSearch) { value.Environment = "staging" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := base
			mutate(&candidate)
			if got := queryAnchorHash(candidate); got == baseHash {
				t.Fatalf("changing %s must change the evidence query anchor hash", name)
			}
		})
	}
}
