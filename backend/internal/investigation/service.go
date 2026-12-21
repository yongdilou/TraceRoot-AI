package investigation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

var (
	ErrInvalidInput = errors.New("invalid investigation input")
	ErrNotFound = errors.New("investigation not found")
	ErrProjectNotFound = errors.New("project not found")
	ErrEventStoreUnavailable = errors.New("investigation event store is not configured")
)

type Anchors struct {
	RequestID string `json:"request_id,omitempty"`
	TraceID string `json:"trace_id,omitempty"`
	BusinessID string `json:"business_id,omitempty"`
	Service string `json:"service,omitempty"`
	Environment string `json:"environment,omitempty"`
	OccurredAt string `json:"occurred_at,omitempty"`
	Expected string `json:"expected,omitempty"`
	Actual string `json:"actual,omitempty"`
}
type Budget struct {
	MaxQueries int `json:"max_queries"`
	MaxTokens int `json:"max_tokens"`
	MaxDurationSeconds int `json:"max_duration_seconds"`
}
type CreateInput struct {
	RequestID string
	ProjectID string
	Title string
	ProblemStatement string
	Anchors Anchors
	Budget Budget
}
type Investigation struct {
	ID string `json:"id"`
	ProjectID string `json:"project_id"`
	Title string `json:"title"`
	ProblemStatement string `json:"problem_statement"`
	Status string `json:"status"`
	InputAnchors json.RawMessage `json:"input_anchors"`
	Budget json.RawMessage `json:"budget"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Repository interface {
	Create(context.Context,CreateInput,[]byte,[]byte)(Investigation,error)
	GetByID(context.Context,string)(Investigation,error)
}
type EventRepository interface {
	List(context.Context,string,int64,int)(investigationevent.Page,error)
}
type Service struct {
	repository Repository
	events EventRepository
	workflow WorkflowRepository
}
func NewService(repository Repository)*Service{return &Service{repository:repository}}
func NewServiceWithEvents(repository Repository,events EventRepository)*Service{return &Service{repository:repository,events:events}}
func NewServiceWithWorkflow(repository Repository,events EventRepository,workflow WorkflowRepository)*Service{return &Service{repository:repository,events:events,workflow:workflow}}
func(s *Service)EventsEnabled()bool{return s!=nil&&s.events!=nil}
func(s *Service)WorkflowEnabled()bool{return s!=nil&&s.workflow!=nil}

func(s *Service)ListEvents(ctx context.Context,id string,after int64,limit int)(investigationevent.Page,error){
	if s==nil||s.repository==nil{return investigationevent.Page{},errors.New("investigation repository is not configured")}
	if !isUUID(strings.TrimSpace(id)){return investigationevent.Page{},ErrNotFound}
	if s.events==nil{return investigationevent.Page{},ErrEventStoreUnavailable}
	if after<0||limit<1||limit>100{return investigationevent.Page{},ErrInvalidInput}
	return s.events.List(ctx,strings.TrimSpace(id),after,limit)
}
func(s *Service)Create(ctx context.Context,input CreateInput)(Investigation,error){
	if s==nil||s.repository==nil{return Investigation{},errors.New("investigation repository is not configured")}
	input.ProjectID=strings.TrimSpace(input.ProjectID);input.Title=strings.TrimSpace(input.Title);input.ProblemStatement=strings.TrimSpace(input.ProblemStatement)
	if !isUUID(input.ProjectID)||input.Title==""||len(input.Title)>200||len(input.ProblemStatement)<8||len(input.ProblemStatement)>12000{return Investigation{},ErrInvalidInput}
	input.Anchors=normalizeAnchors(input.Anchors);if err:=validateAnchors(input.Anchors);err!=nil{return Investigation{},err}
	input.Budget=normalizeBudget(input.Budget);if err:=input.Budget.validate();err!=nil{return Investigation{},err}
	anchorsJSON,err:=json.Marshal(input.Anchors);if err!=nil{return Investigation{},fmt.Errorf("encode investigation anchors: %w",err)}
	budgetJSON,err:=json.Marshal(input.Budget);if err!=nil{return Investigation{},fmt.Errorf("encode investigation budget: %w",err)}
	return s.repository.Create(ctx,input,anchorsJSON,budgetJSON)
}
func(s *Service)GetByID(ctx context.Context,id string)(Investigation,error){
	if s==nil||s.repository==nil{return Investigation{},errors.New("investigation repository is not configured")}
	if !isUUID(strings.TrimSpace(id)){return Investigation{},ErrNotFound}
	return s.repository.GetByID(ctx,strings.TrimSpace(id))
}
func(s *Service)CreateHypothesis(ctx context.Context,input CreateHypothesisInput)(Hypothesis,error){
	if s==nil||s.repository==nil||s.workflow==nil{return Hypothesis{},errors.New("investigation workflow is not configured")}
	normalized,err:=input.NormalizeAndValidate();if err!=nil{return Hypothesis{},err}
	if _,err:=s.GetByID(ctx,normalized.InvestigationID);err!=nil{return Hypothesis{},err}
	return s.workflow.CreateHypothesis(ctx,normalized)
}
func(s *Service)ListHypotheses(ctx context.Context,id string)([]Hypothesis,error){
	if s==nil||s.repository==nil||s.workflow==nil{return nil,errors.New("investigation workflow is not configured")}
	if !isUUID(strings.TrimSpace(id)){return nil,ErrNotFound}
	if _,err:=s.GetByID(ctx,id);err!=nil{return nil,err}
	return s.workflow.ListHypotheses(ctx,id)
}
func(s *Service)UpdateHypothesisStatus(ctx context.Context,id string,status HypothesisStatus,actorType,actorID string)(Hypothesis,error){
	if s==nil||s.workflow==nil{return Hypothesis{},errors.New("investigation workflow is not configured")}
	if !isUUID(strings.TrimSpace(id))||!validHypothesisStatus(status)||!validActorType(strings.ToUpper(strings.TrimSpace(actorType))){return Hypothesis{},ErrInvalidHypothesis}
	actorID=strings.TrimSpace(actorID);if len(actorID)>200{return Hypothesis{},ErrInvalidHypothesis}
	return s.workflow.UpdateHypothesisStatus(ctx,strings.TrimSpace(id),status,strings.ToUpper(strings.TrimSpace(actorType)),actorID)
}
func(s *Service)CreateHypothesisTest(ctx context.Context,input CreateTestInput)(HypothesisTest,error){
	if s==nil||s.workflow==nil{return HypothesisTest{},errors.New("investigation workflow is not configured")}
	normalized,err:=input.NormalizeAndValidate();if err!=nil{return HypothesisTest{},err}
	return s.workflow.CreateHypothesisTest(ctx,normalized)
}
func(s *Service)ListHypothesisTests(ctx context.Context,id string)([]HypothesisTest,error){
	if s==nil||s.workflow==nil{return nil,errors.New("investigation workflow is not configured")}
	if !isUUID(strings.TrimSpace(id)){return nil,ErrNotFound}
	return s.workflow.ListHypothesisTests(ctx,strings.TrimSpace(id))
}
func(s *Service)AttachHypothesisEvidence(ctx context.Context,input AttachEvidenceInput)(HypothesisEvidence,error){
	if s==nil||s.workflow==nil{return HypothesisEvidence{},errors.New("investigation workflow is not configured")}
	normalized,err:=input.NormalizeAndValidate();if err!=nil{return HypothesisEvidence{},err}
	return s.workflow.AttachHypothesisEvidence(ctx,normalized)
}
func(s *Service)ListHypothesisEvidence(ctx context.Context,id string)([]HypothesisEvidence,error){
	if s==nil||s.workflow==nil{return nil,errors.New("investigation workflow is not configured")}
	if !isUUID(strings.TrimSpace(id)){return nil,ErrNotFound}
	return s.workflow.ListHypothesisEvidence(ctx,strings.TrimSpace(id))
}
func(s *Service)RecordHypothesisTestResult(ctx context.Context,input RecordTestResultInput)(HypothesisTest,error){
	if s==nil||s.workflow==nil{return HypothesisTest{},errors.New("investigation workflow is not configured")}
	normalized,err:=input.NormalizeAndValidate();if err!=nil{return HypothesisTest{},err}
	return s.workflow.RecordHypothesisTestResult(ctx,normalized)
}

func normalizeAnchors(a Anchors)Anchors{
	a.RequestID=strings.TrimSpace(a.RequestID);a.TraceID=strings.TrimSpace(a.TraceID);a.BusinessID=strings.TrimSpace(a.BusinessID)
	a.Service=strings.TrimSpace(a.Service);a.Environment=strings.TrimSpace(a.Environment);a.OccurredAt=strings.TrimSpace(a.OccurredAt)
	a.Expected=strings.TrimSpace(a.Expected);a.Actual=strings.TrimSpace(a.Actual);return a
}
func validateAnchors(a Anchors)error{
	values:=map[string]string{"request_id":a.RequestID,"trace_id":a.TraceID,"business_id":a.BusinessID,"service":a.Service,"environment":a.Environment}
	for key,value:=range values{if len(value)>256{return fmt.Errorf("%w: %s exceeds 256 characters",ErrInvalidInput,key)}}
	if len(a.Expected)>4000||len(a.Actual)>4000{return fmt.Errorf("%w: expected/actual description exceeds 4000 characters",ErrInvalidInput)}
	if a.OccurredAt!=""{if _,err:=time.Parse(time.RFC3339,a.OccurredAt);err!=nil{return fmt.Errorf("%w: occurred_at must be RFC3339",ErrInvalidInput)}}
	return nil
}
func normalizeBudget(b Budget)Budget{if b.MaxQueries==0{b.MaxQueries=20};if b.MaxTokens==0{b.MaxTokens=30000};if b.MaxDurationSeconds==0{b.MaxDurationSeconds=600};return b}
func(b Budget)validate()error{if b.MaxQueries<1||b.MaxQueries>100||b.MaxTokens<1000||b.MaxTokens>200000||b.MaxDurationSeconds<30||b.MaxDurationSeconds>1800{return fmt.Errorf("%w: budget exceeds permitted limits",ErrInvalidInput)};return nil}
func isUUID(value string)bool{
	if len(value)!=36{return false}
	for i,r:=range value{switch i{case 8,13,18,23:if r!='-'{return false};default:if !((r>='0'&&r<='9')||(r>='a'&&r<='f')||(r>='A'&&r<='F')){return false}}}
	return true
}
