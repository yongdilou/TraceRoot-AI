package evidencegraph

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("evidence graph repository is unavailable")
	ErrInvalidInput = errors.New("invalid evidence graph input")
)
var uuidPattern=regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Node struct {
	ID string `json:"id"`
	Kind string `json:"kind"`
	Label string `json:"label"`
	Status string `json:"status"`
	ContentHash string `json:"content_hash,omitempty"`
	EvidenceType string `json:"evidence_type,omitempty"`
	LifecycleStatus string `json:"lifecycle_status,omitempty"`
	Freshness string `json:"freshness,omitempty"`
	TaintLabels []string `json:"taint_labels,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	SourceVersion string `json:"source_version,omitempty"`
}
type Edge struct {
	ID string `json:"id"`
	SourceNodeID string `json:"source_node_id"`
	TargetNodeID string `json:"target_node_id"`
	RelationType string `json:"relation_type"`
	Status string `json:"status"`
	Description string `json:"description,omitempty"`
}
type Graph struct {
	ProjectID string `json:"project_id"`
	GeneratedAt time.Time `json:"generated_at"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	Truncated bool `json:"truncated"`
	Semantics []string `json:"semantics"`
}
type Repository interface {
	ListContradictions(context.Context,string,int)([]Node,[]Edge,bool,error)
}
type Service struct { repository Repository }
func NewService(repository Repository)*Service{return &Service{repository:repository}}
func (s *Service) Enabled()bool{return s!=nil&&s.repository!=nil}
func (s *Service) Build(ctx context.Context,projectID string,limit int)(Graph,error){
	if !s.Enabled(){return Graph{},ErrUnavailable}
	projectID=strings.TrimSpace(projectID)
	if !uuidPattern.MatchString(projectID)||limit<1||limit>500{return Graph{},ErrInvalidInput}
	nodes,edges,truncated,err:=s.repository.ListContradictions(ctx,projectID,limit)
	if err!=nil{return Graph{},err}
	if nodes==nil{nodes=[]Node{}}
	if edges==nil{edges=[]Edge{}}
	return Graph{
		ProjectID:projectID,GeneratedAt:time.Now().UTC(),Nodes:nodes,Edges:edges,Truncated:truncated,
		Semantics:[]string{
			"Only explicitly recorded CONTRADICTS relations and project conflict records are included; no semantic contradiction is inferred by the API.",
			"Evidence freshness is derived from its current lifecycle status and expires_at at read time. It is not a prediction that the content changed.",
			"An OPEN conflict or contradiction edge is an unresolved recorded relationship, not a verified defect or root-cause verdict.",
			"Resolved conflicts remain visible as historical graph edges; edge status mirrors the recorded conflict status.",
			"Nodes and edges are project-scoped. Authentication and project-level authorization are not implemented yet.",
		},
	},nil
}
