package investigation

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type memoryInvestigationRepository struct { item Investigation }

func (m *memoryInvestigationRepository) Create(_ context.Context, input CreateInput, anchorsJSON, budgetJSON []byte) (Investigation,error) {
	m.item=Investigation{
		ID:"a1a18888-122b-4c91-b2c5-7e4f2e7f4c11",ProjectID:input.ProjectID,
		Title:input.Title,ProblemStatement:input.ProblemStatement,Status:"CREATED",
		InputAnchors:json.RawMessage(anchorsJSON),Budget:json.RawMessage(budgetJSON),
		CreatedAt:time.Now(),UpdatedAt:time.Now(),
	}
	return m.item,nil
}
func (m *memoryInvestigationRepository) GetByID(context.Context,string)(Investigation,error){return m.item,nil}

func TestCreateNormalizesAndBoundsInvestigation(t *testing.T) {
	repo:=&memoryInvestigationRepository{}
	service:=NewService(repo)
	got,err:=service.Create(context.Background(),CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Title:"  Invoice amount mismatch ",
		ProblemStatement:"Invoice total differs from the amount shown in the UI.",
		Anchors:Anchors{RequestID:" req-1 ",Expected:"3579.84",Actual:"3573.98"},
	})
	if err!=nil {t.Fatal(err)}
	if got.Title!="Invoice amount mismatch" || got.Status!="CREATED" {t.Fatalf("unexpected record: %#v",got)}
	var budget Budget
	if err:=json.Unmarshal(got.Budget,&budget);err!=nil{t.Fatal(err)}
	if budget.MaxQueries!=20 || budget.MaxDurationSeconds!=600 {t.Fatalf("unexpected default budget: %#v",budget)}
}

func TestCreateRejectsUnboundedBudgetAndInvalidTimestamp(t *testing.T) {
	service:=NewService(&memoryInvestigationRepository{})
	base:=CreateInput{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		Title:"Bug report",ProblemStatement:"A sufficiently long defect description.",
		Anchors:Anchors{OccurredAt:"not-a-time"},
	}
	if _,err:=service.Create(context.Background(),base);err==nil {t.Fatal("expected invalid timestamp rejection")}
	base.Anchors=Anchors{}
	base.Budget=Budget{MaxQueries:1000}
	if _,err:=service.Create(context.Background(),base);err==nil {t.Fatal("expected excessive query budget rejection")}
}

func TestCreateRequiresValidProjectAndProblem(t *testing.T) {
	service:=NewService(&memoryInvestigationRepository{})
	_,err:=service.Create(context.Background(),CreateInput{ProjectID:"bad",Title:"x",ProblemStatement:"short"})
	if err==nil {t.Fatal("expected invalid input rejection")}
}
