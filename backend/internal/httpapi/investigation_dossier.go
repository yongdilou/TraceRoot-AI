package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationrunner"
)

const (
	dossierMaxHypotheses = 100
	dossierMaxTestsPerHypothesis = 100
	dossierMaxSteps = 100
	dossierMaxEvents = 1000
)

type dossierHypothesis struct {
	investigation.Hypothesis
	Evidence []investigation.HypothesisEvidence `json:"evidence"`
	EvidenceTruncated bool `json:"evidence_truncated"`
	Tests []investigation.HypothesisTestDetail `json:"tests"`
	TestsTruncated bool `json:"tests_truncated"`
}
type dossierRun struct {
	RunID string `json:"run_id"`
	StepCount int `json:"step_count"`
	CollectedEvidenceIDs []string `json:"collected_evidence_ids"`
	Steps []investigationrunner.Step `json:"steps"`
}
type dossierEvidenceReference struct {
	SourceType string `json:"source_type"`
	SourceID string `json:"source_id"`
	RelationType string `json:"relation_type,omitempty"`
	Rationale string `json:"rationale,omitempty"`
}
type dossierEvidence struct {
	EvidenceID string `json:"evidence_id"`
	EvidenceType string `json:"evidence_type,omitempty"`
	ContentHash string `json:"content_hash,omitempty"`
	LifecycleStatus string `json:"lifecycle_status,omitempty"`
	TaintLabels []string `json:"taint_labels"`
	MetadataAvailable bool `json:"metadata_available"`
	References []dossierEvidenceReference `json:"references"`
}
type dossierEventLedger struct {
	VerificationStatus string `json:"verification_status"`
	VerificationNote string `json:"verification_note"`
	LoadedEvents int `json:"loaded_events"`
	Truncated bool `json:"truncated"`
	Items []investigationevent.Event `json:"items"`
}
type dossierCompleteness struct {
	HypothesesTruncated bool `json:"hypotheses_truncated"`
	TestsTruncated bool `json:"tests_truncated"`
	StepsMayBeTruncated bool `json:"steps_may_be_truncated"`
	EventsTruncated bool `json:"events_truncated"`
}
type investigationDossier struct {
	SchemaVersion string `json:"schema_version"`
	GeneratedAt time.Time `json:"generated_at"`
	Investigation investigation.Investigation `json:"investigation"`
	Hypotheses []dossierHypothesis `json:"hypotheses"`
	Runs []dossierRun `json:"runs"`
	EvidenceManifest []dossierEvidence `json:"evidence_manifest"`
	EventLedger dossierEventLedger `json:"event_ledger"`
	Completeness dossierCompleteness `json:"completeness"`
	Semantics []string `json:"semantics"`
}

func registerInvestigationDossierRoutes(api *gin.RouterGroup, service *investigation.Service, runner *investigationrunner.Service) {
	if service == nil || !service.LifecycleEnabled() || !service.HypothesisTestsEnabled() { return }
	api.GET("/investigations/:id/dossier", func(c *gin.Context) {
		ctx, id := c.Request.Context(), c.Param("id")
		item, err := service.GetByID(ctx, id)
		if err != nil { writeInvestigationError(c, err); return }

		details, err := service.ListHypotheses(ctx, id)
		if err != nil { writeInvestigationLifecycleError(c, err); return }
		completeness := dossierCompleteness{}
		if len(details) > dossierMaxHypotheses { details = details[:dossierMaxHypotheses]; completeness.HypothesesTruncated = true }

		hypotheses := make([]dossierHypothesis, 0, len(details))
		for _, detail := range details {
			tests, listErr := service.ListHypothesisTests(ctx, id, detail.ID)
			if listErr != nil { writeInvestigationLifecycleError(c, listErr); return }
			testsTruncated := len(tests) > dossierMaxTestsPerHypothesis
			if testsTruncated { tests = tests[:dossierMaxTestsPerHypothesis]; completeness.TestsTruncated = true }
			hypotheses = append(hypotheses, dossierHypothesis{
				Hypothesis: detail.Hypothesis, Evidence: detail.Evidence,
				EvidenceTruncated: detail.EvidenceTruncated, Tests: tests, TestsTruncated: testsTruncated,
			})
		}

		runs := make([]dossierRun, 0)
		if runner != nil && runner.Enabled() {
			steps, stepsErr := runner.ListSteps(ctx, id, "", dossierMaxSteps)
			if stepsErr != nil { writeInvestigationRunError(c, stepsErr); return }
			completeness.StepsMayBeTruncated = len(steps) == dossierMaxSteps
			runs = groupDossierSteps(steps)
		}

		ledger := dossierEventLedger{
			VerificationStatus: "UNAVAILABLE",
			VerificationNote: "The event store is not configured; no event-chain integrity statement is available.",
			Items: []investigationevent.Event{},
		}
		if service.EventsEnabled() {
			events, truncated, eventErr := collectDossierEvents(ctx, service, id)
			if eventErr != nil { writeInvestigationError(c, eventErr); return }
			ledger.Items, ledger.LoadedEvents, ledger.Truncated = events, len(events), truncated
			completeness.EventsTruncated = truncated
			switch {
			case truncated:
				ledger.VerificationStatus = "NOT_VERIFIED_TRUNCATED"
				ledger.VerificationNote = "The event history exceeded the dossier read cap; the available prefix is not treated as a complete chain."
			case len(events) == 0:
				ledger.VerificationStatus = "EMPTY"
				ledger.VerificationNote = "No event rows were returned; an empty history does not prove no prior activity occurred."
			case investigationevent.Verify(events) != nil:
				ledger.VerificationStatus = "BROKEN"
				ledger.VerificationNote = "Sequence continuity, previous-event links, or an event digest did not verify. Treat the ledger as inconsistent."
			default:
				ledger.VerificationStatus = "VERIFIED"
				ledger.VerificationNote = "Sequence continuity, previous-event links, and SHA-256 event digests verified for the complete returned history. This is tamper-evident consistency, not a digital signature or proof of actor identity/source truth."
			}
		}
		report := investigationDossier{
			SchemaVersion: "traceroot.investigation-dossier.v1", GeneratedAt: time.Now().UTC(),
			Investigation: item, Hypotheses: hypotheses, Runs: runs,
			EvidenceManifest: buildDossierEvidenceManifest(hypotheses, runs),
			EventLedger: ledger, Completeness: completeness,
			Semantics: []string{
				"This dossier is a read-only consolidation of records already stored by TraceRoot; generating it does not mutate investigation state.",
				"Hypothesis status and PASS/FAIL test outcomes are recorded assessments, not root-cause verdicts or proof of business truth.",
				"Evidence lifecycle, content hashes and taint labels are preserved as recorded metadata; they do not independently attest source authenticity.",
				"Collection-step evidence IDs are references only when the step summary does not include evidence metadata.",
				"Claims and project-level conflicts are not merged into this investigation-scoped dossier.",
				"Actor identity remains ANONYMOUS where the underlying record says so; a HUMAN_REVIEW test kind does not verify a human identity.",
			},
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.JSON(http.StatusOK, report)
	})
}

func collectDossierEvents(ctx context.Context, service *investigation.Service, investigationID string) ([]investigationevent.Event, bool, error) {
	events := make([]investigationevent.Event, 0)
	var after int64
	for len(events) < dossierMaxEvents {
		limit := 100
		if remaining := dossierMaxEvents-len(events); remaining < limit { limit = remaining }
		page, err := service.ListEvents(ctx, investigationID, after, limit)
		if err != nil { return nil, false, err }
		events = append(events, page.Items...)
		if !page.HasMore { return events, false, nil }
		if page.NextAfter <= after || len(page.Items) == 0 { return events, true, nil }
		after = page.NextAfter
	}
	return events, true, nil
}

func groupDossierSteps(steps []investigationrunner.Step) []dossierRun {
	runs := make([]dossierRun, 0)
	indexByRun := make(map[string]int)
	for _, step := range steps {
		runID := step.RunID
		if runID == "" { runID = "UNKNOWN_RUN_ID" }
		index, ok := indexByRun[runID]
		if !ok {
			index = len(runs); indexByRun[runID] = index
			runs = append(runs, dossierRun{RunID: runID, CollectedEvidenceIDs: []string{}, Steps: []investigationrunner.Step{}})
		}
		runs[index].Steps = append(runs[index].Steps, step)
		runs[index].StepCount++
		for _, evidenceID := range stepEvidenceIDs(step.OutputSummary) {
			if !containsString(runs[index].CollectedEvidenceIDs, evidenceID) { runs[index].CollectedEvidenceIDs = append(runs[index].CollectedEvidenceIDs, evidenceID) }
		}
	}
	return runs
}

func stepEvidenceIDs(raw json.RawMessage) []string {
	if len(raw) == 0 { return nil }
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil { return nil }
	ids := make([]string, 0)
	if encoded, ok := payload["evidence_ids"]; ok { _ = json.Unmarshal(encoded, &ids) }
	if encoded, ok := payload["evidence_id"]; ok {
		var single string
		if json.Unmarshal(encoded, &single) == nil && single != "" { ids = append(ids, single) }
	}
	unique := make([]string, 0, len(ids))
	for _, id := range ids { if id != "" && !containsString(unique, id) { unique = append(unique, id) } }
	return unique
}

func buildDossierEvidenceManifest(hypotheses []dossierHypothesis, runs []dossierRun) []dossierEvidence {
	byID := make(map[string]*dossierEvidence)
	add := func(id, evidenceType, hash, lifecycle string, taints []string, ref dossierEvidenceReference) {
		if id == "" { return }
		entry, ok := byID[id]
		if !ok { entry = &dossierEvidence{EvidenceID:id, TaintLabels:[]string{}, References:[]dossierEvidenceReference{}}; byID[id] = entry }
		if evidenceType != "" { entry.EvidenceType = evidenceType; entry.MetadataAvailable = true }
		if hash != "" { entry.ContentHash = hash }
		if lifecycle != "" { entry.LifecycleStatus = lifecycle }
		for _, label := range taints { if label != "" && !containsString(entry.TaintLabels,label) { entry.TaintLabels = append(entry.TaintLabels,label) } }
		if !containsDossierReference(entry.References,ref) { entry.References = append(entry.References,ref) }
	}
	for _, h := range hypotheses {
		for _, ev := range h.Evidence {
			add(ev.EvidenceID,ev.EvidenceType,ev.ContentHash,ev.LifecycleStatus,ev.TaintLabels,
				dossierEvidenceReference{SourceType:"HYPOTHESIS",SourceID:h.ID,RelationType:string(ev.RelationType),Rationale:ev.Rationale})
		}
		for _, test := range h.Tests {
			for _, ev := range test.Evidence {
				add(ev.EvidenceID,ev.EvidenceType,ev.ContentHash,ev.LifecycleStatus,ev.TaintLabels,
					dossierEvidenceReference{SourceType:"HYPOTHESIS_TEST",SourceID:test.ID,RelationType:string(ev.RelationType),Rationale:ev.Rationale})
			}
		}
	}
	for _, run := range runs {
		for _, id := range run.CollectedEvidenceIDs {
			add(id,"","","",nil,dossierEvidenceReference{SourceType:"INVESTIGATION_RUN_STEP",SourceID:run.RunID})
		}
	}
	ids := make([]string,0,len(byID))
	for id := range byID { ids = append(ids,id) }
	sort.Strings(ids)
	out := make([]dossierEvidence,0,len(ids))
	for _, id := range ids { entry:=byID[id]; sort.Strings(entry.TaintLabels); out=append(out,*entry) }
	return out
}
func containsString(values []string, value string) bool { for _, v := range values { if v==value { return true } }; return false }
func containsDossierReference(values []dossierEvidenceReference, candidate dossierEvidenceReference) bool {
	for _, v := range values { if v.SourceType==candidate.SourceType && v.SourceID==candidate.SourceID && v.RelationType==candidate.RelationType { return true } }
	return false
}
