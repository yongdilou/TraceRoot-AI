package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
)

type createInvestigationRequest struct {
	Title string `json:"title" binding:"required"`
	ProblemStatement string `json:"problem_statement" binding:"required"`
	Anchors investigation.Anchors `json:"input_anchors"`
	Budget investigation.Budget `json:"budget"`
}
type createHypothesisRequest struct {
	Statement string `json:"statement" binding:"required"`
	Rationale string `json:"rationale"`
	ExpectedEvidence []string `json:"expected_evidence"`
	FalsificationConditions []string `json:"falsification_conditions"`
	Alternatives []string `json:"alternatives"`
	Uncertainty string `json:"uncertainty"`
	NextAction string `json:"next_action"`
	ActorType string `json:"actor_type" binding:"required"`
	ActorID string `json:"actor_id"`
}
type updateHypothesisStatusRequest struct {
	Status investigation.HypothesisStatus `json:"status" binding:"required"`
	ActorType string `json:"actor_type" binding:"required"`
	ActorID string `json:"actor_id"`
}
type createHypothesisTestRequest struct {
	TestKey string `json:"test_key" binding:"required"`
	TestKind string `json:"test_kind" binding:"required"`
	Proposition string `json:"proposition" binding:"required"`
	ExpectedIfTrue string `json:"expected_if_true"`
	ExpectedIfFalse string `json:"expected_if_false"`
	Method map[string]any `json:"method"`
	ActorType string `json:"actor_type" binding:"required"`
	ActorID string `json:"actor_id"`
}
type attachHypothesisEvidenceRequest struct {
	EvidenceID string `json:"evidence_id" binding:"required"`
	RelationType investigation.EvidenceRelationType `json:"relation_type" binding:"required"`
	Rationale string `json:"rationale"`
	ActorType string `json:"actor_type" binding:"required"`
	ActorID string `json:"actor_id"`
	AssessmentVersion string `json:"assessment_version"`
}
type recordHypothesisTestResultRequest struct {
	Status investigation.TestStatus `json:"status" binding:"required"`
	Summary string `json:"summary" binding:"required"`
	EvidenceIDs []string `json:"evidence_ids"`
	ActorType string `json:"actor_type" binding:"required"`
	ActorID string `json:"actor_id"`
}

func registerInvestigationRoutes(api *gin.RouterGroup, service *investigation.Service) {
	if service == nil { return }
	api.POST("/projects/:projectID/investigations", func(c *gin.Context) {
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,64<<10)
		var req createInvestigationRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_REQUEST","A valid investigation title and problem statement are required.");return}
		created,err:=service.Create(c.Request.Context(),investigation.CreateInput{RequestID:c.GetString("request_id"),ProjectID:c.Param("projectID"),Title:req.Title,ProblemStatement:req.ProblemStatement,Anchors:req.Anchors,Budget:req.Budget})
		if err!=nil{writeInvestigationError(c,err);return};c.JSON(http.StatusCreated,created)
	})
	api.GET("/investigations/:id",func(c *gin.Context){item,err:=service.GetByID(c.Request.Context(),c.Param("id"));if err!=nil{writeInvestigationError(c,err);return};c.JSON(http.StatusOK,item)})
	api.GET("/investigations/:id/events",func(c *gin.Context){
		after,err:=strconv.ParseInt(c.DefaultQuery("after","0"),10,64);if err!=nil||after<0{writeAPIError(c,http.StatusBadRequest,"INVALID_EVENT_CURSOR","after must be a non-negative event sequence number.");return}
		limit:=50;if raw:=c.Query("limit");raw!=""{parsed,e:=strconv.Atoi(raw);if e!=nil||parsed<1||parsed>100{writeAPIError(c,http.StatusBadRequest,"INVALID_EVENT_LIMIT","limit must be between 1 and 100.");return};limit=parsed}
		page,err:=service.ListEvents(c.Request.Context(),c.Param("id"),after,limit)
		if err!=nil{if errors.Is(err,investigation.ErrEventStoreUnavailable){writeAPIError(c,http.StatusServiceUnavailable,"EVENT_TIMELINE_NOT_READY","The investigation event store is not configured.");return};writeInvestigationError(c,err);return}
		c.Header("Cache-Control","no-store");c.JSON(http.StatusOK,page)
	})
	api.POST("/investigations/:id/hypotheses",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,64<<10);var req createHypothesisRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_REQUEST","A valid hypothesis statement and actor type are required.");return}
		item,err:=service.CreateHypothesis(c.Request.Context(),investigation.CreateHypothesisInput{
			InvestigationID:c.Param("id"),Statement:req.Statement,Rationale:req.Rationale,ExpectedEvidence:req.ExpectedEvidence,
			FalsificationConditions:req.FalsificationConditions,Alternatives:req.Alternatives,Uncertainty:req.Uncertainty,
			NextAction:req.NextAction,CreatedByType:req.ActorType,CreatedBy:req.ActorID})
		if err!=nil{writeWorkflowError(c,err);return};c.JSON(http.StatusCreated,item)
	})
	api.GET("/investigations/:id/hypotheses",func(c *gin.Context){items,err:=service.ListHypotheses(c.Request.Context(),c.Param("id"));if err!=nil{writeWorkflowError(c,err);return};c.Header("Cache-Control","no-store");c.JSON(http.StatusOK,gin.H{"items":items})})
	api.PATCH("/hypotheses/:id/status",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,16<<10);var req updateHypothesisStatusRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_REQUEST","A valid status and actor type are required.");return}
		item,err:=service.UpdateHypothesisStatus(c.Request.Context(),c.Param("id"),req.Status,req.ActorType,req.ActorID)
		if err!=nil{writeWorkflowError(c,err);return};c.JSON(http.StatusOK,item)
	})
	api.POST("/hypotheses/:id/tests",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,32<<10);var req createHypothesisTestRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_REQUEST","A valid test proposition and actor type are required.");return}
		method:=req.Method;if method==nil{method=map[string]any{}}
		raw,err:=json.Marshal(method);if err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_TEST_METHOD","The test method must be a JSON object.");return}
		item,err:=service.CreateHypothesisTest(c.Request.Context(),investigation.CreateTestInput{
			HypothesisID:c.Param("id"),TestKey:req.TestKey,TestKind:req.TestKind,Proposition:req.Proposition,
			ExpectedIfTrue:req.ExpectedIfTrue,ExpectedIfFalse:req.ExpectedIfFalse,Method:raw,
			PerformedByType:req.ActorType,PerformedBy:req.ActorID})
		if err!=nil{writeWorkflowError(c,err);return};c.JSON(http.StatusCreated,item)
	})
	api.GET("/hypotheses/:id/tests",func(c *gin.Context){items,err:=service.ListHypothesisTests(c.Request.Context(),c.Param("id"));if err!=nil{writeWorkflowError(c,err);return};c.Header("Cache-Control","no-store");c.JSON(http.StatusOK,gin.H{"items":items})})
	api.POST("/hypotheses/:id/evidence",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,24<<10);var req attachHypothesisEvidenceRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_REQUEST","Evidence ID, relation type and actor type are required.");return}
		item,err:=service.AttachHypothesisEvidence(c.Request.Context(),investigation.AttachEvidenceInput{
			HypothesisID:c.Param("id"),EvidenceID:req.EvidenceID,RelationType:req.RelationType,Rationale:req.Rationale,
			AssessedByType:req.ActorType,AssessedBy:req.ActorID,AssessmentVersion:req.AssessmentVersion})
		if err!=nil{writeWorkflowError(c,err);return};c.JSON(http.StatusCreated,item)
	})
	api.GET("/hypotheses/:id/evidence",func(c *gin.Context){
		items,err:=service.ListHypothesisEvidence(c.Request.Context(),c.Param("id"))
		if err!=nil{writeWorkflowError(c,err);return};c.Header("Cache-Control","no-store");c.JSON(http.StatusOK,gin.H{"items":items})
	})
	api.PATCH("/hypothesis-tests/:id/result",func(c *gin.Context){
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,32<<10);var req recordHypothesisTestResultRequest
		if err:=c.ShouldBindJSON(&req);err!=nil{writeAPIError(c,http.StatusBadRequest,"INVALID_REQUEST","A test result, summary and actor type are required.");return}
		item,err:=service.RecordHypothesisTestResult(c.Request.Context(),investigation.RecordTestResultInput{
			TestID:c.Param("id"),Status:req.Status,Summary:req.Summary,EvidenceIDs:req.EvidenceIDs,
			PerformedByType:req.ActorType,PerformedBy:req.ActorID})
		if err!=nil{writeWorkflowError(c,err);return};c.JSON(http.StatusOK,item)
	})
}

func writeWorkflowError(c *gin.Context,err error){
	switch{
	case errors.Is(err,investigation.ErrInvalidHypothesis),errors.Is(err,investigation.ErrInvalidTest),errors.Is(err,investigation.ErrInvalidEvidenceRelation):
		writeAPIError(c,http.StatusBadRequest,"INVALID_WORKFLOW_INPUT",err.Error())
	case errors.Is(err,investigation.ErrNotFound),errors.Is(err,investigation.ErrEvidenceUnavailable):
		writeAPIError(c,http.StatusNotFound,"WORKFLOW_RESOURCE_NOT_FOUND","The investigation or evidence resource is unavailable in this project.")
	default:writeAPIError(c,http.StatusInternalServerError,"WORKFLOW_ERROR","The workflow operation could not be completed.")
	}
}
func writeAPIError(c *gin.Context,status int,code,message string){c.JSON(status,gin.H{"error":gin.H{"code":code,"message":message}})}
func writeInvestigationError(c *gin.Context,err error){
	switch{
	case errors.Is(err,investigation.ErrInvalidInput):writeAPIError(c,http.StatusBadRequest,"INVALID_INVESTIGATION",err.Error())
	case errors.Is(err,investigation.ErrProjectNotFound):writeAPIError(c,http.StatusNotFound,"PROJECT_NOT_FOUND","Project was not found.")
	case errors.Is(err,investigation.ErrNotFound):writeAPIError(c,http.StatusNotFound,"INVESTIGATION_NOT_FOUND","Investigation was not found.")
	default:writeAPIError(c,http.StatusInternalServerError,"INTERNAL_ERROR","The investigation request could not be completed.")
	}
}
