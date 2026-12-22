package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/authn"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldenassessment"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldensnapshot"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/projectaccess"
)

const authzTestProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"

type subjectTestAuthenticator struct {
	subject string
}

func (a subjectTestAuthenticator) Authenticate(_ context.Context, token string) (authn.Principal, error) {
	if token != "valid-test-token" {
		return authn.Principal{}, authn.ErrUnauthenticated
	}
	return authn.Principal{Subject: a.subject, Issuer: "https://issuer.test"}, nil
}

type failingTestAuthenticator struct {
	err error
}

func (a failingTestAuthenticator) Authenticate(context.Context, string) (authn.Principal, error) {
	return authn.Principal{}, a.err
}

type testProjectAccessStore struct {
	roles map[string]string
	resolved map[string]string
	members []projectaccess.Membership
	membershipEvents []projectaccess.MembershipEvent
	membershipEventCalls int
	projectSummaries []projectaccess.ProjectSummary
	listedSubject string
	upsertCalls int
	revokeCalls int
}

func (s *testProjectAccessStore) GetProjectRole(_ context.Context, projectID, subject string) (string, error) {
	if role := s.roles[projectID+"|"+subject]; role != "" {
		return role, nil
	}
	return "", projectaccess.ErrMembershipNotFound
}
func (s *testProjectAccessStore) ResolveResourceProjectID(_ context.Context, kind, id string) (string, error) {
	if projectID := s.resolved[kind+"|"+id]; projectID != "" {
		return projectID, nil
	}
	return "", projectaccess.ErrResourceNotFound
}
func (s *testProjectAccessStore) ListProjectsForSubject(_ context.Context, subject string, limit, offset int) ([]projectaccess.ProjectSummary, error) {
	s.listedSubject = subject
	return s.projectSummaries, nil
}
func (s *testProjectAccessStore) ListProjectMembers(_ context.Context, projectID string) ([]projectaccess.Membership, error) {
	return s.members, nil
}
func (s *testProjectAccessStore) ListProjectMembershipEvents(_ context.Context, _, _ string, _ int) ([]projectaccess.MembershipEvent, error) {
	s.membershipEventCalls++
	return s.membershipEvents, nil
}
func (s *testProjectAccessStore) UpsertProjectMember(_ context.Context, _, _, _, _, _, _ string) (projectaccess.Membership, error) {
	s.upsertCalls++
	return projectaccess.Membership{}, nil
}
func (s *testProjectAccessStore) RevokeProjectMember(_ context.Context, _, _, _, _, _ string) error {
	s.revokeCalls++
	return nil
}

func TestProjectAuthorizationAllowsViewerReadButDeniesMemberManagement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &testProjectAccessStore{
		roles: map[string]string{authzTestProjectID + "|viewer-1": "VIEWER"},
	}
	projects := &projectMemoryStore{items: []project.Project{{
		ID: authzTestProjectID, Key: "demo", Name: "Demo", Status: "ACTIVE",
	}}}
	router := NewRouter(Dependencies{
		Authenticator: subjectTestAuthenticator{subject: "viewer-1"},
		ProjectAccess: store,
		ProjectService: project.NewService(projects),
	})

	read := httptest.NewRecorder()
	readReq := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+authzTestProjectID, nil)
	readReq.Header.Set("Authorization", "Bearer valid-test-token")
	router.ServeHTTP(read, readReq)
	if read.Code != http.StatusOK {
		t.Fatalf("viewer read should succeed, got %d: %s", read.Code, read.Body.String())
	}

	write := httptest.NewRecorder()
	writeReq := httptest.NewRequest(http.MethodPut, "/api/v1/projects/"+authzTestProjectID+"/members/another-user", strings.NewReader("{\"role\":\"VIEWER\"}"))
	writeReq.Header.Set("Authorization", "Bearer valid-test-token")
	router.ServeHTTP(write, writeReq)
	if write.Code != http.StatusForbidden {
		t.Fatalf("viewer member management should be denied, got %d: %s", write.Code, write.Body.String())
	}
	if store.upsertCalls != 0 {
		t.Fatal("membership store must not be called after authorization denial")
	}
}

func TestProjectMembershipAuditIsOwnerAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &testProjectAccessStore{
		roles: map[string]string{
			authzTestProjectID + "|owner-1": "OWNER",
			authzTestProjectID + "|viewer-1": "VIEWER",
		},
		membershipEvents: []projectaccess.MembershipEvent{{
			ID: "event-1", ProjectID: authzTestProjectID, Subject: "member-1",
			EventType: "GRANTED", NewRole: "VIEWER", NewStatus: "ACTIVE",
			ActorSubject: "owner-1",
		}},
	}
	newRouter := func(subject string) *gin.Engine {
		return NewRouter(Dependencies{
			Authenticator: subjectTestAuthenticator{subject: subject},
			ProjectAccess: store,
		})
	}

	ownerRec := httptest.NewRecorder()
	ownerReq := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/projects/"+authzTestProjectID+"/members/member-1/events?limit=10",
		nil,
	)
	ownerReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("owner-1").ServeHTTP(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner should read membership audit, got %d: %s", ownerRec.Code, ownerRec.Body.String())
	}
	if ownerRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("membership audit must not be cached, got %q", ownerRec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(ownerRec.Body.String(), "\"actor_subject\":\"owner-1\"") {
		t.Fatalf("audit actor missing from response: %s", ownerRec.Body.String())
	}

	beforeViewer := store.membershipEventCalls
	viewerRec := httptest.NewRecorder()
	viewerReq := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/projects/"+authzTestProjectID+"/members/member-1/events",
		nil,
	)
	viewerReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusForbidden {
		t.Fatalf("viewer must not read membership audit, got %d: %s", viewerRec.Code, viewerRec.Body.String())
	}
	if store.membershipEventCalls != beforeViewer {
		t.Fatal("membership audit store must not be queried after viewer authorization denial")
	}
}

func TestProjectAuthorizationDeniesCrossProjectAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	otherProject := "c3c38888-122b-4c91-b2c5-7e4f2e7f4c33"
	store := &testProjectAccessStore{
		roles: map[string]string{authzTestProjectID + "|viewer-1": "VIEWER"},
	}
	projects := &projectMemoryStore{items: []project.Project{{
		ID: otherProject, Key: "other", Name: "Other", Status: "ACTIVE",
	}}}
	router := NewRouter(Dependencies{
		Authenticator: subjectTestAuthenticator{subject: "viewer-1"},
		ProjectAccess: store,
		ProjectService: project.NewService(projects),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+otherProject, nil)
	req.Header.Set("Authorization", "Bearer valid-test-token")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-project access should be denied, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestProtectedRoutesRejectMissingAndInvalidBearerTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deps := Dependencies{
		Authenticator: subjectTestAuthenticator{subject: "viewer-1"},
		ProjectAccess: &testProjectAccessStore{roles: map[string]string{}},
		ProjectService: project.NewService(&projectMemoryStore{}),
	}
	for _, tt := range []struct{name string; header string; want int}{
		{name:"missing bearer", want:http.StatusUnauthorized},
		{name:"invalid token", header:"Bearer bad-token", want:http.StatusUnauthorized},
	} {
		t.Run(tt.name,func(t *testing.T){
			router:=NewRouter(deps)
			rec:=httptest.NewRecorder()
			req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects/"+authzTestProjectID,nil)
			if tt.header!="" { req.Header.Set("Authorization",tt.header) }
			router.ServeHTTP(rec,req)
			if rec.Code!=tt.want {t.Fatalf("expected %d, got %d: %s",tt.want,rec.Code,rec.Body.String())}
		})
	}
}

func TestProtectedRoutesFailClosedWhenAuthenticationIsNotConfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router:=NewRouter(Dependencies{ProjectService:project.NewService(&projectMemoryStore{})})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects/"+authzTestProjectID,nil)
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusServiceUnavailable {t.Fatalf("expected 503, got %d: %s",rec.Code,rec.Body.String())}
}

func TestSystemAdminIsConfiguredBySubjectAndCanCreateProject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store:=&projectMemoryStore{}
	router:=NewRouter(Dependencies{
		Authenticator:subjectTestAuthenticator{subject:"system-admin-sub"},
		SystemAdminSubjects:[]string{"system-admin-sub"},
		ProjectService:project.NewService(store),
	})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/projects",strings.NewReader("{\"key\":\"new_project\",\"name\":\"New Project\"}"))
	req.Header.Set("Authorization","Bearer valid-test-token")
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusCreated {t.Fatalf("system admin create expected 201, got %d: %s",rec.Code,rec.Body.String())}
}

func TestNonAdminProjectListUsesMembershipScopedStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &testProjectAccessStore{
		projectSummaries: []projectaccess.ProjectSummary{{
			ID: authzTestProjectID, Key: "visible-project", Name: "Visible Project", Status: "ACTIVE",
		}},
	}
	router:=NewRouter(Dependencies{
		Authenticator:subjectTestAuthenticator{subject:"viewer-1"},
		ProjectAccess:store,
		ProjectService:project.NewService(&projectMemoryStore{}),
	})
	rec:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/projects",nil)
	req.Header.Set("Authorization","Bearer valid-test-token")
	router.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK {t.Fatalf("membership-scoped project list expected 200, got %d: %s",rec.Code,rec.Body.String())}
	if store.listedSubject!="viewer-1" {t.Fatalf("project list must be scoped to verified subject, got %q",store.listedSubject)}
	if !strings.Contains(rec.Body.String(),"visible-project") {t.Fatalf("membership project missing from response: %s",rec.Body.String())}
}

func TestProjectIDResolutionForRepositoryAndLogBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store:=&testProjectAccessStore{resolved:map[string]string{"repository|repo-1":authzTestProjectID}}
	rec:=httptest.NewRecorder()
	ctx,_:=gin.CreateTestContext(rec)
	ctx.Request=httptest.NewRequest(http.MethodGet,"/api/v1/repositories/repo-1/files?commit=abc",nil)
	ctx.Params=gin.Params{{Key:"id",Value:"repo-1"}}
	got,err:=projectIDForRequest(ctx,store)
	if err!=nil||got!=authzTestProjectID {t.Fatalf("repository scope got=%q err=%v",got,err)}

	body:="{\"project_id\":\""+authzTestProjectID+"\",\"request_id\":\"req-1\"}"
	ctx.Request=httptest.NewRequest(http.MethodPost,"/api/v1/logs/search",strings.NewReader(body))
	got,err=projectIDForRequest(ctx,store)
	if err!=nil||got!=authzTestProjectID {t.Fatalf("log scope got=%q err=%v",got,err)}
	restored,err:=io.ReadAll(ctx.Request.Body)
	if err!=nil||string(restored)!=body {t.Fatalf("log request body was not restored: %q err=%v",restored,err)}
}

func TestProjectRolePermissionMatrix(t *testing.T) {
	tests:=[]struct{role string; permission projectPermission; allowed bool}{
		{"OWNER",permissionRead,true},{"ADMIN",permissionManageMembers,true},
		{"INVESTIGATOR",permissionWrite,true},{"VIEWER",permissionRead,true},
		{"VIEWER",permissionWrite,false},{"INGESTOR",permissionIngest,true},
		{"INGESTOR",permissionRead,false},{"INVESTIGATOR",permissionManageMembers,false},
	}
	for _,tt:=range tests {
		if got:=roleAllows(tt.role,tt.permission);got!=tt.allowed {
			t.Errorf("roleAllows(%s,%d)=%v want %v",tt.role,tt.permission,got,tt.allowed)
		}
	}
}

func TestMembershipAdministratorsCanManageMembers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &testProjectAccessStore{
		roles: map[string]string{authzTestProjectID + "|owner-1": "OWNER"},
	}
	router := NewRouter(Dependencies{
		Authenticator: subjectTestAuthenticator{subject: "owner-1"},
		ProjectAccess: store,
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/"+authzTestProjectID+"/members/new-user", strings.NewReader("{\"role\":\"INVESTIGATOR\"}"))
	req.Header.Set("Authorization", "Bearer valid-test-token")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner membership update should succeed, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.upsertCalls != 1 {
		t.Fatalf("expected one membership upsert, got %d", store.upsertCalls)
	}
}

func TestProjectListIsScopedToAuthenticatedMemberships(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &testProjectAccessStore{
		projectSummaries: []projectaccess.ProjectSummary{{
			ID: authzTestProjectID, Key: "member-project", Name: "Member Project", Status: "ACTIVE",
		}},
	}
	router := NewRouter(Dependencies{
		Authenticator: subjectTestAuthenticator{subject: "viewer-1"},
		ProjectAccess: store,
		ProjectService: project.NewService(&projectMemoryStore{}),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects?limit=20&offset=0", nil)
	req.Header.Set("Authorization", "Bearer valid-test-token")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("membership project list should succeed, got %d: %s", rec.Code, rec.Body.String())
	}
	if store.listedSubject != "viewer-1" {
		t.Fatalf("project list was not scoped to verified subject: %q", store.listedSubject)
	}
	if !strings.Contains(rec.Body.String(), "member-project") {
		t.Fatalf("membership project missing from list response: %s", rec.Body.String())
	}
}

var _ = errors.Is


func TestProtectedRoutesReturn503WhenIdentityProviderIsUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(Dependencies{
		Authenticator: failingTestAuthenticator{err: authn.ErrUnavailable},
		ProjectAccess: &testProjectAccessStore{roles: map[string]string{}},
		ProjectService: project.NewService(&projectMemoryStore{}),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+authzTestProjectID, nil)
	req.Header.Set("Authorization", "Bearer opaque-token")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("provider outage should return 503, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "AUTHENTICATION_PROVIDER_UNAVAILABLE") {
		t.Fatalf("provider outage code missing: %s", rec.Body.String())
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != "" {
		t.Fatalf("provider outage must not tell the client its token is invalid, got WWW-Authenticate=%q", got)
	}
}

func TestUnexpectedAuthenticatorErrorsFailAsUnavailableNotUnauthenticated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(Dependencies{
		Authenticator: failingTestAuthenticator{err: errors.New("temporary transport error")},
		ProjectAccess: &testProjectAccessStore{roles: map[string]string{}},
		ProjectService: project.NewService(&projectMemoryStore{}),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+authzTestProjectID, nil)
	req.Header.Set("Authorization", "Bearer opaque-token")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected authenticator error should return 503, got %d: %s", rec.Code, rec.Body.String())
	}
}


// TestGoldenCaseAssessmentRoutesEnforceProjectReadAndWriteRoles exercises the
// actual API router so a future route-registration change cannot silently
// bypass the shared project authorization middleware.
func TestGoldenCaseAssessmentRoutesEnforceProjectReadAndWriteRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const investigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"

	investigationStore := &fakeLifecycleRepository{}
	investigationStore.item = investigation.Investigation{
		ID: investigationID,
		ProjectID: authzTestProjectID,
		Title: "Invoice mismatch",
		ProblemStatement: "Persisted amount differs from submitted amount.",
	}
	catalog, err := goldencase.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	assessmentStore := &fakeGoldenCaseAssessmentRepository{}
	assessmentService := goldenassessment.NewService(
		assessmentStore,
		investigation.NewService(investigationStore),
		catalog,
	)
	access := &testProjectAccessStore{
		roles: map[string]string{
			authzTestProjectID + "|viewer-1": "VIEWER",
			authzTestProjectID + "|investigator-1": "INVESTIGATOR",
		},
		resolved: map[string]string{
			"investigation|" + investigationID: authzTestProjectID,
		},
	}
	newRouter := func(subject string) *gin.Engine {
		return NewRouter(Dependencies{
			Authenticator: subjectTestAuthenticator{subject: subject},
			ProjectAccess: access,
			GoldenCaseAssessmentService: assessmentService,
		})
	}
	assessmentURL := "/api/v1/investigations/" + investigationID + "/golden-case-check-assessments"

	viewerRead := httptest.NewRecorder()
	viewerReadReq := httptest.NewRequest(
		http.MethodGet,
		assessmentURL+"?case_id=invoice-amount-recalculation",
		nil,
	)
	viewerReadReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerRead, viewerReadReq)
	if viewerRead.Code != http.StatusOK {
		t.Fatalf("project viewer should read assessments, got %d: %s", viewerRead.Code, viewerRead.Body.String())
	}

	body := `{"case_id":"invoice-amount-recalculation","check_id":"currency_minor_units","status":"PASS","rationale":"Currency scale and minor-unit conversion were checked against the source snapshot.","evidence":[{"evidence_id":"c3c38888-122b-4c91-b2c5-7e4f2e7f4c33","relation_type":"SUPPORTS","rationale":"This pinned source snapshot supports the currency conversion check."}]}`
	viewerWrite := httptest.NewRecorder()
	viewerWriteReq := httptest.NewRequest(http.MethodPost, assessmentURL, strings.NewReader(body))
	viewerWriteReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerWrite, viewerWriteReq)
	if viewerWrite.Code != http.StatusForbidden {
		t.Fatalf("project viewer must not record assessments, got %d: %s", viewerWrite.Code, viewerWrite.Body.String())
	}
	if assessmentStore.recordCalls != 0 {
		t.Fatal("viewer write must be denied before assessment persistence")
	}

	investigatorWrite := httptest.NewRecorder()
	investigatorWriteReq := httptest.NewRequest(http.MethodPost, assessmentURL, strings.NewReader(body))
	investigatorWriteReq.Header.Set("Authorization", "Bearer valid-test-token")
	investigatorWriteReq.Header.Set("X-Request-ID", "golden-case-authz-1")
	newRouter("investigator-1").ServeHTTP(investigatorWrite, investigatorWriteReq)
	if investigatorWrite.Code != http.StatusCreated {
		t.Fatalf("project investigator should record assessments, got %d: %s", investigatorWrite.Code, investigatorWrite.Body.String())
	}
	if assessmentStore.recordCalls != 1 || len(assessmentStore.items) != 1 {
		t.Fatalf("investigator write was not persisted exactly once: %+v", assessmentStore)
	}
	if assessmentStore.items[0].ActorSubject != "investigator-1" {
		t.Fatalf("actor must come from the authenticated principal, got %q", assessmentStore.items[0].ActorSubject)
	}
	if assessmentStore.items[0].RequestID != "golden-case-authz-1" {
		t.Fatalf("request correlation was not preserved: %q", assessmentStore.items[0].RequestID)
	}
}

// TestGoldenCaseSnapshotRoutesEnforceProjectReadAndWriteRoles covers the
// snapshot and historical re-evaluation endpoints through the shared API
// authentication/authorization middleware.
func TestGoldenCaseSnapshotRoutesEnforceProjectReadAndWriteRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const investigationID = "a1a18888-122b-4c91-b2c5-7e4f2e7f4c11"

	investigationStore := &fakeLifecycleRepository{}
	investigationStore.item = investigation.Investigation{
		ID: investigationID,
		ProjectID: authzTestProjectID,
		Title: "Invoice mismatch",
		ProblemStatement: "Persisted amount differs from submitted amount.",
	}
	snapshotStore := &fakeGoldenSnapshotRepository{}
	snapshotService := goldensnapshot.NewService(snapshotStore)
	access := &testProjectAccessStore{
		roles: map[string]string{
			authzTestProjectID + "|viewer-1": "VIEWER",
			authzTestProjectID + "|investigator-1": "INVESTIGATOR",
		},
		resolved: map[string]string{
			"investigation|" + investigationID: authzTestProjectID,
		},
	}
	newRouter := func(subject string) *gin.Engine {
		return NewRouter(Dependencies{
			Authenticator: subjectTestAuthenticator{subject: subject},
			ProjectAccess: access,
			InvestigationService: investigation.NewServiceWithEvents(investigationStore, nil),
			GoldenCaseSnapshotService: snapshotService,
		})
	}

	snapshotURL := "/api/v1/investigations/" + investigationID + "/golden-case-evaluation-snapshots"
	createBody := `{"case_id":"invoice-amount-recalculation"}`

	viewerCreate := httptest.NewRecorder()
	viewerCreateReq := httptest.NewRequest(http.MethodPost, snapshotURL, strings.NewReader(createBody))
	viewerCreateReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerCreate, viewerCreateReq)
	if viewerCreate.Code != http.StatusForbidden {
		t.Fatalf("project viewer must not create a snapshot, got %d: %s", viewerCreate.Code, viewerCreate.Body.String())
	}
	if snapshotStore.recordCalls != 0 {
		t.Fatal("viewer snapshot creation must be denied before persistence")
	}

	create := httptest.NewRecorder()
	createReq := httptest.NewRequest(http.MethodPost, snapshotURL, strings.NewReader(createBody))
	createReq.Header.Set("Authorization", "Bearer valid-test-token")
	createReq.Header.Set("X-Request-ID", "snapshot-role-check-1")
	newRouter("investigator-1").ServeHTTP(create, createReq)
	if create.Code != http.StatusCreated {
		t.Fatalf("project investigator should create a snapshot, got %d: %s", create.Code, create.Body.String())
	}
	if snapshotStore.recordCalls != 1 || snapshotStore.item.ActorSubject != "investigator-1" {
		t.Fatalf("investigator snapshot actor/persistence mismatch: calls=%d item=%+v", snapshotStore.recordCalls, snapshotStore.item)
	}

	viewerList := httptest.NewRecorder()
	viewerListReq := httptest.NewRequest(http.MethodGet, snapshotURL+"?case_id=invoice-amount-recalculation", nil)
	viewerListReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerList, viewerListReq)
	if viewerList.Code != http.StatusOK {
		t.Fatalf("project viewer should read snapshot history, got %d: %s", viewerList.Code, viewerList.Body.String())
	}

	nonMemberRead := httptest.NewRecorder()
	nonMemberReadReq := httptest.NewRequest(http.MethodGet, snapshotURL+"?case_id=invoice-amount-recalculation", nil)
	nonMemberReadReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("non-member-1").ServeHTTP(nonMemberRead, nonMemberReadReq)
	if nonMemberRead.Code != http.StatusForbidden {
		t.Fatalf("non-project member must not read snapshot history, got %d: %s", nonMemberRead.Code, nonMemberRead.Body.String())
	}

	reevaluationURL := snapshotURL + "/" + snapshotStore.item.ID + "/reevaluations"
	viewerWrite := httptest.NewRecorder()
	viewerWriteReq := httptest.NewRequest(http.MethodPost, reevaluationURL,
		strings.NewReader(`{"reason":"Viewer must not write a historical re-evaluation."}`))
	viewerWriteReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerWrite, viewerWriteReq)
	if viewerWrite.Code != http.StatusForbidden {
		t.Fatalf("project viewer must not re-evaluate a snapshot, got %d: %s", viewerWrite.Code, viewerWrite.Body.String())
	}
	if len(snapshotStore.reevaluations) != 0 {
		t.Fatal("viewer re-evaluation must be denied before persistence")
	}

	investigatorWrite := httptest.NewRecorder()
	investigatorWriteReq := httptest.NewRequest(http.MethodPost, reevaluationURL,
		strings.NewReader(`{"reason":"Recheck the archived invoice calculation under its pinned evaluator."}`))
	investigatorWriteReq.Header.Set("Authorization", "Bearer valid-test-token")
	investigatorWriteReq.Header.Set("X-Request-ID", "reevaluation-role-check-1")
	newRouter("investigator-1").ServeHTTP(investigatorWrite, investigatorWriteReq)
	if investigatorWrite.Code != http.StatusCreated {
		t.Fatalf("project investigator should re-evaluate a snapshot, got %d: %s", investigatorWrite.Code, investigatorWrite.Body.String())
	}
	if len(snapshotStore.reevaluations) != 1 || snapshotStore.reevaluations[0].ActorSubject != "investigator-1" ||
		snapshotStore.reevaluations[0].RequestID != "reevaluation-role-check-1" {
		t.Fatalf("investigator re-evaluation attribution mismatch: %+v", snapshotStore.reevaluations)
	}

	viewerHistory := httptest.NewRecorder()
	viewerHistoryReq := httptest.NewRequest(http.MethodGet, reevaluationURL+"?limit=20", nil)
	viewerHistoryReq.Header.Set("Authorization", "Bearer valid-test-token")
	newRouter("viewer-1").ServeHTTP(viewerHistory, viewerHistoryReq)
	if viewerHistory.Code != http.StatusOK {
		t.Fatalf("project viewer should read re-evaluation history, got %d: %s", viewerHistory.Code, viewerHistory.Body.String())
	}
}
