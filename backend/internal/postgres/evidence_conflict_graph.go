package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/evidencegraph"
)

type EvidenceConflictGraphRepository struct { db *pgxpool.Pool }
func NewEvidenceConflictGraphRepository(db *pgxpool.Pool)*EvidenceConflictGraphRepository{return &EvidenceConflictGraphRepository{db:db}}

type graphEdgeRow struct {
	EdgeID string
	SourceKind string
	SourceID string
	SourceLabel string
	SourceStatus string
	TargetKind string
	TargetID string
	TargetLabel string
	TargetStatus string
	RelationType string
	EdgeStatus string
	Description string
	ContentHash string
	EvidenceType string
	LifecycleStatus string
	TaintLabels []byte
	ExpiresAt string
	SourceVersion string
}

func (r *EvidenceConflictGraphRepository) ListContradictions(ctx context.Context,projectID string,limit int)([]evidencegraph.Node,[]evidencegraph.Edge,bool,error){
	const query=`
WITH contradiction_rows AS (
	SELECT
		'conflict:'||c.id::text AS edge_id,
		'CLAIM'::text AS source_kind,l.id::text AS source_id,
		l.claim_key||' · r'||l.revision::text AS source_label,l.epistemic_status AS source_status,
		'CLAIM'::text AS target_kind,rr.id::text AS target_id,
		rr.claim_key||' · r'||rr.revision::text AS target_label,rr.epistemic_status AS target_status,
		'CLAIM_CONFLICT:'||c.conflict_type AS relation_type,c.status AS edge_status,c.description,
		''::text AS content_hash,''::text AS evidence_type,''::text AS lifecycle_status,
		'[]'::jsonb AS taint_labels,''::text AS expires_at,''::text AS source_version
	FROM conflicts c
	JOIN claims l ON l.id=c.left_claim_id AND l.project_id=c.project_id
	JOIN claims rr ON rr.id=c.right_claim_id AND rr.project_id=c.project_id
	WHERE c.project_id=$1

	UNION ALL

	SELECT
		'claim-evidence:'||ce.claim_id::text||':'||ce.evidence_id::text AS edge_id,
		'CLAIM',c.id::text,c.claim_key||' · r'||c.revision::text,c.epistemic_status,
		'EVIDENCE',e.id::text,e.evidence_type,
		CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'CURRENT' ELSE 'STALE' END,
		'CLAIM_EVIDENCE_CONTRADICTS',
		CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'OPEN' ELSE 'STALE_EVIDENCE' END,
		ce.rationale,e.content_hash,e.evidence_type,e.lifecycle_status,e.taint_labels,
		COALESCE(e.expires_at::text,''),COALESCE(e.source_version,'')
	FROM claim_evidence ce
	JOIN claims c ON c.id=ce.claim_id AND c.project_id=ce.project_id
	JOIN evidence e ON e.id=ce.evidence_id AND e.project_id=ce.project_id
	WHERE ce.project_id=$1 AND ce.relation_type='CONTRADICTS'

	UNION ALL

	SELECT
		'hypothesis-evidence:'||he.hypothesis_id::text||':'||he.evidence_id::text AS edge_id,
		'HYPOTHESIS',h.id::text,left(h.statement,180),h.status,
		'EVIDENCE',e.id::text,e.evidence_type,
		CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'CURRENT' ELSE 'STALE' END,
		'HYPOTHESIS_EVIDENCE_CONTRADICTS',
		CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'OPEN' ELSE 'STALE_EVIDENCE' END,
		he.rationale,e.content_hash,e.evidence_type,e.lifecycle_status,e.taint_labels,
		COALESCE(e.expires_at::text,''),COALESCE(e.source_version,'')
	FROM hypothesis_evidence he
	JOIN hypotheses h ON h.id=he.hypothesis_id AND h.project_id=he.project_id
	JOIN evidence e ON e.id=he.evidence_id AND e.project_id=he.project_id
	WHERE he.project_id=$1 AND he.relation_type='CONTRADICTS'

	UNION ALL

	SELECT
		'hypothesis-test-evidence:'||hte.test_id::text||':'||hte.evidence_id::text AS edge_id,
		'HYPOTHESIS_TEST',ht.id::text,ht.test_key,ht.result_status,
		'EVIDENCE',e.id::text,e.evidence_type,
		CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'CURRENT' ELSE 'STALE' END,
		'HYPOTHESIS_TEST_EVIDENCE_CONTRADICTS',
		CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'OPEN' ELSE 'STALE_EVIDENCE' END,
		hte.rationale,e.content_hash,e.evidence_type,e.lifecycle_status,e.taint_labels,
		COALESCE(e.expires_at::text,''),COALESCE(e.source_version,'')
	FROM hypothesis_test_evidence hte
	JOIN hypothesis_tests ht ON ht.id=hte.test_id AND ht.project_id=hte.project_id
	JOIN evidence e ON e.id=hte.evidence_id AND e.project_id=hte.project_id
	WHERE hte.project_id=$1 AND hte.relation_type='CONTRADICTS'
)
SELECT edge_id,source_kind,source_id,source_label,source_status,
	target_kind,target_id,target_label,target_status,relation_type,edge_status,COALESCE(description,''),
	content_hash,evidence_type,lifecycle_status,taint_labels,expires_at,source_version
FROM contradiction_rows
ORDER BY edge_id
LIMIT $2
`
	rows,err:=r.db.Query(ctx,query,projectID,limit+1)
	if err!=nil{return nil,nil,false,err}
	defer rows.Close()
	rowItems:=make([]graphEdgeRow,0,limit+1)
	for rows.Next(){
		var item graphEdgeRow
		if err:=rows.Scan(&item.EdgeID,&item.SourceKind,&item.SourceID,&item.SourceLabel,&item.SourceStatus,
			&item.TargetKind,&item.TargetID,&item.TargetLabel,&item.TargetStatus,&item.RelationType,&item.EdgeStatus,&item.Description,
			&item.ContentHash,&item.EvidenceType,&item.LifecycleStatus,&item.TaintLabels,&item.ExpiresAt,&item.SourceVersion);err!=nil{return nil,nil,false,err}
		rowItems=append(rowItems,item)
	}
	if err:=rows.Err();err!=nil{return nil,nil,false,err}
	truncated:=len(rowItems)>limit
	if truncated{rowItems=rowItems[:limit]}
	nodeByID:=make(map[string]evidencegraph.Node)
	edges:=make([]evidencegraph.Edge,0,len(rowItems))
	addNode:=func(node evidencegraph.Node){
		key:=node.Kind+":"+node.ID
		if existing,ok:=nodeByID[key];ok{
			if node.ContentHash!="" {existing.ContentHash=node.ContentHash}
			if node.TaintLabels!=nil {existing.TaintLabels=node.TaintLabels}
			if node.Freshness!="" {existing.Freshness=node.Freshness}
			nodeByID[key]=existing
			return
		}
		nodeByID[key]=node
	}
	for _,item:=range rowItems{
		sourceID:=item.SourceKind+":"+item.SourceID
		targetID:=item.TargetKind+":"+item.TargetID
		addNode(evidencegraph.Node{ID:item.SourceID,Kind:item.SourceKind,Label:item.SourceLabel,Status:item.SourceStatus})
		target:=evidencegraph.Node{ID:item.TargetID,Kind:item.TargetKind,Label:item.TargetLabel,Status:item.TargetStatus}
		if item.TargetKind=="EVIDENCE"{
			var taints []string
			_ = json.Unmarshal(item.TaintLabels,&taints)
			target.ContentHash=item.ContentHash
			target.EvidenceType=item.EvidenceType
			target.LifecycleStatus=item.LifecycleStatus
			target.TaintLabels=taints
			target.ExpiresAt=item.ExpiresAt
			target.SourceVersion=item.SourceVersion
			if item.EdgeStatus=="STALE_EVIDENCE"{target.Freshness="STALE"}else{target.Freshness="CURRENT"}
		}
		addNode(target)
		edges=append(edges,evidencegraph.Edge{ID:item.EdgeID,SourceNodeID:sourceID,TargetNodeID:targetID,
			RelationType:item.RelationType,Status:item.EdgeStatus,Description:item.Description})
	}
	nodes:=make([]evidencegraph.Node,0,len(nodeByID))
	for _,node:=range nodeByID{nodes=append(nodes,node)}
	sort.Slice(nodes,func(i,j int)bool{if nodes[i].Kind==nodes[j].Kind{return nodes[i].ID<nodes[j].ID};return nodes[i].Kind<nodes[j].Kind})
	if nodes==nil{nodes=[]evidencegraph.Node{}}
	if edges==nil{edges=[]evidencegraph.Edge{}}
	if len(nodes)>0&&len(edges)==0{return nil,nil,false,fmt.Errorf("evidence graph nodes exist without edges")}
	return nodes,edges,truncated,nil
}
