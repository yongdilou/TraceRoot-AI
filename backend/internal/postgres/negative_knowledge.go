package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/negativeknowledge"
)

type NegativeKnowledgeRepository struct { db *pgxpool.Pool }

func NewNegativeKnowledgeRepository(db *pgxpool.Pool) *NegativeKnowledgeRepository {
	return &NegativeKnowledgeRepository{db:db}
}

type negativeKnowledgeEventEnvelope struct {
	NegativeKnowledgeID string `json:"negative_knowledge_id"`
	SequenceNo int64 `json:"sequence_no"`
	EventType string `json:"event_type"`
	ActorType string `json:"actor_type"`
	ActorID string `json:"actor_id"`
	Payload json.RawMessage `json:"payload"`
	OccurredAt string `json:"occurred_at"`
	RequestID string `json:"request_id"`
	PreviousEventHash string `json:"previous_event_hash"`
}

func (r *NegativeKnowledgeRepository) Create(ctx context.Context, input negativeknowledge.CreateInput) (negativeknowledge.Record, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return negativeknowledge.Record{}, err }
	defer tx.Rollback(ctx)

	evidenceJSON, err := json.Marshal(input.EvidenceIDs)
	if err != nil { return negativeknowledge.Record{}, err }
	invalidationJSON, err := json.Marshal(input.InvalidationConditions)
	if err != nil { return negativeknowledge.Record{}, err }
	var expiresAt any
	if input.ExpiresAt != "" { parsed, parseErr := time.Parse(time.RFC3339Nano,input.ExpiresAt); if parseErr != nil { return negativeknowledge.Record{}, negativeknowledge.ErrInvalidInput }; expiresAt = parsed }

	var item negativeknowledge.Record
	var scopeJSON, conditionsJSON, invalidationRaw, evidenceRaw []byte
	err = tx.QueryRow(ctx,
		"INSERT INTO negative_knowledge (project_id,category,statement,scope,conditions,owner,evidence_ids,expires_at,invalidation_conditions) "+
			"VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) "+
			"RETURNING id::text,project_id::text,category,statement,scope,conditions,COALESCE(owner,''),evidence_ids,invalidation_conditions,COALESCE(expires_at::text,''),created_at::text",
		input.ProjectID,string(input.Category),input.Statement,[]byte(input.Scope),[]byte(input.Conditions),input.Owner,evidenceJSON,expiresAt,invalidationJSON,
	).Scan(&item.ID,&item.ProjectID,&item.Category,&item.Statement,&scopeJSON,&conditionsJSON,&item.Owner,&evidenceRaw,&invalidationRaw,&item.ExpiresAt,&item.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err,&pgErr) && pgErr.Code=="23503" { return negativeknowledge.Record{}, negativeknowledge.ErrNotFound }
		return negativeknowledge.Record{}, err
	}
	item.Scope, item.Conditions = scopeJSON, conditionsJSON
	if err := json.Unmarshal(evidenceRaw,&item.EvidenceIDs); err != nil { return negativeknowledge.Record{}, fmt.Errorf("decode negative knowledge evidence IDs: %w",err) }
	if err := json.Unmarshal(invalidationRaw,&item.InvalidationConditions); err != nil { return negativeknowledge.Record{}, fmt.Errorf("decode invalidation conditions: %w",err) }
	item.Evidence = make([]negativeknowledge.EvidenceLink,0,len(input.EvidenceIDs))
	for _, evidenceID := range input.EvidenceIDs {
		_, insertErr := tx.Exec(ctx,
			"INSERT INTO negative_knowledge_evidence (negative_knowledge_id,project_id,evidence_id,relation_type,rationale) VALUES ($1,$2,$3,'SUPPORTS',$4)",
			item.ID,item.ProjectID,evidenceID,input.EvidenceRationale)
		if insertErr != nil {
			var pgErr *pgconn.PgError
			if errors.As(insertErr,&pgErr) && pgErr.Code=="23503" { return negativeknowledge.Record{}, negativeknowledge.ErrEvidenceNotFound }
			if errors.As(insertErr,&pgErr) && pgErr.Code=="P0001" { return negativeknowledge.Record{}, negativeknowledge.ErrEvidenceInactive }
			return negativeknowledge.Record{}, insertErr
		}
		var link negativeknowledge.EvidenceLink
		var taintJSON []byte
		err = tx.QueryRow(ctx,
			"SELECT evidence_type,content_hash,lifecycle_status,taint_labels FROM evidence WHERE id=$1 AND project_id=$2",
			evidenceID,item.ProjectID).Scan(&link.EvidenceType,&link.ContentHash,&link.LifecycleStatus,&taintJSON)
		if err != nil { return negativeknowledge.Record{}, err }
		if err := json.Unmarshal(taintJSON,&link.TaintLabels); err != nil { return negativeknowledge.Record{}, err }
		if link.TaintLabels==nil { link.TaintLabels=[]string{} }
		link.EvidenceID=evidenceID
		link.RelationType="SUPPORTS"
		link.Rationale=input.EvidenceRationale
		link.Freshness="CURRENT"
		item.Evidence=append(item.Evidence,link)
	}
	payload, _ := json.Marshal(map[string]any{
		"category":item.Category,"statement":item.Statement,"evidence_count":len(input.EvidenceIDs),
	})
	if _, err := appendNegativeKnowledgeEventTx(ctx,tx,item.ID,"CREATED",input.RequestID,payload); err != nil {
		return negativeknowledge.Record{}, err
	}
	if err := tx.Commit(ctx); err != nil { return negativeknowledge.Record{}, err }
	item.Status = "ACTIVE"
	item.DependencyStatus = "CURRENT"
	return item,nil
}

func (r *NegativeKnowledgeRepository) Invalidate(ctx context.Context, input negativeknowledge.InvalidateInput) (negativeknowledge.Event,error) {
	tx,err:=r.db.Begin(ctx)
	if err!=nil { return negativeknowledge.Event{},err }
	defer tx.Rollback(ctx)

	var id string
	if err:=tx.QueryRow(ctx,"SELECT id::text FROM negative_knowledge WHERE id=$1 AND project_id=$2 FOR UPDATE",input.RecordID,input.ProjectID).Scan(&id); err!=nil {
		if errors.Is(err,pgx.ErrNoRows) { return negativeknowledge.Event{},negativeknowledge.ErrNotFound }
		return negativeknowledge.Event{},err
	}
	var lastType string
	err=tx.QueryRow(ctx,"SELECT event_type FROM negative_knowledge_events WHERE negative_knowledge_id=$1 ORDER BY sequence_no DESC LIMIT 1",id).Scan(&lastType)
	if err!=nil && !errors.Is(err,pgx.ErrNoRows) { return negativeknowledge.Event{},err }
	if lastType=="INVALIDATED" { return negativeknowledge.Event{},negativeknowledge.ErrAlreadyInvalidated }
	payload,err:=json.Marshal(map[string]string{"reason":input.Reason})
	if err!=nil { return negativeknowledge.Event{},err }
	event,err:=appendNegativeKnowledgeEventTx(ctx,tx,id,"INVALIDATED",input.RequestID,payload)
	if err!=nil { return negativeknowledge.Event{},err }
	if err:=tx.Commit(ctx); err!=nil { return negativeknowledge.Event{},err }
	return event,nil
}

func appendNegativeKnowledgeEventTx(ctx context.Context, tx pgx.Tx, recordID, eventType, requestID string, payload json.RawMessage) (negativeknowledge.Event,error) {
	var sequence int64=1
	previousHash:=""
	err:=tx.QueryRow(ctx,
		"SELECT sequence_no,event_hash FROM negative_knowledge_events WHERE negative_knowledge_id=$1 ORDER BY sequence_no DESC LIMIT 1",
		recordID).Scan(&sequence,&previousHash)
	if err!=nil && !errors.Is(err,pgx.ErrNoRows) { return negativeknowledge.Event{},err }
	if err==nil { sequence++ }
	var object map[string]any
	if err:=json.Unmarshal(payload,&object); err!=nil || object==nil { return negativeknowledge.Event{},fmt.Errorf("negative knowledge event payload must be a JSON object") }
	canonical,err:=json.Marshal(object)
	if err!=nil { return negativeknowledge.Event{},err }
	occurredAt:=time.Now().UTC().Truncate(time.Microsecond)
	envelope:=negativeKnowledgeEventEnvelope{
		NegativeKnowledgeID:recordID,SequenceNo:sequence,EventType:eventType,
		ActorType:"ANONYMOUS",ActorID:"",Payload:canonical,
		OccurredAt:occurredAt.Format(time.RFC3339Nano),RequestID:requestID,PreviousEventHash:previousHash,
	}
	raw,err:=json.Marshal(envelope)
	if err!=nil { return negativeknowledge.Event{},err }
	sum:=sha256.Sum256(raw)
	hash:=hex.EncodeToString(sum[:])
	var item negativeknowledge.Event
	item.NegativeKnowledgeID=recordID
	err=tx.QueryRow(ctx,
		"INSERT INTO negative_knowledge_events (negative_knowledge_id,sequence_no,event_type,actor_type,actor_id,payload,occurred_at,request_id,previous_event_hash,event_hash) "+
			"VALUES ($1,$2,$3,'ANONYMOUS','',$4,$5,$6,NULLIF($7,''),$8) "+
			"RETURNING id::text,sequence_no,event_type,actor_type,actor_id,payload,occurred_at::text,request_id,COALESCE(previous_event_hash,''),event_hash",
		recordID,sequence,eventType,canonical,occurredAt,requestID,previousHash,hash,
	).Scan(&item.ID,&item.SequenceNo,&item.EventType,&item.ActorType,&item.ActorID,&item.Payload,&item.OccurredAt,&item.RequestID,&item.PreviousEventHash,&item.EventHash)
	if err!=nil { return negativeknowledge.Event{},err }
	return item,nil
}

func (r *NegativeKnowledgeRepository) List(ctx context.Context, projectID string, limit, offset int) ([]negativeknowledge.Record,error) {
	const query=`
		SELECT nk.id::text,nk.project_id::text,nk.category,nk.statement,nk.scope,nk.conditions,
			COALESCE(nk.owner,''),nk.evidence_ids,nk.invalidation_conditions,
			COALESCE(nk.expires_at::text,''),nk.created_at::text,
			CASE
				WHEN le.event_type IS NULL THEN 'LEGACY_UNAUDITED'
				WHEN le.event_type='INVALIDATED' THEN 'INVALIDATED'
				WHEN nk.expires_at IS NOT NULL AND nk.expires_at<=now() THEN 'EXPIRED'
				ELSE 'ACTIVE'
			END AS record_status,
			CASE WHEN COUNT(e.id) FILTER (WHERE e.lifecycle_status<>'ACTIVE' OR (e.expires_at IS NOT NULL AND e.expires_at<=now()))>0
				THEN 'STALE_DEPENDENCIES' ELSE 'CURRENT' END AS dependency_status,
			COALESCE(le.payload->>'reason',''),
			COALESCE(jsonb_agg(jsonb_build_object(
				'evidence_id',e.id::text,'relation_type',nke.relation_type,'rationale',nke.rationale,'evidence_type',e.evidence_type,
				'content_hash',e.content_hash,'lifecycle_status',e.lifecycle_status,
				'taint_labels',e.taint_labels,
				'freshness',CASE WHEN e.lifecycle_status='ACTIVE' AND (e.expires_at IS NULL OR e.expires_at>now()) THEN 'CURRENT' ELSE 'STALE' END
			)) FILTER (WHERE e.id IS NOT NULL),'[]'::jsonb)
		FROM negative_knowledge nk
		LEFT JOIN LATERAL (
			SELECT event_type,payload FROM negative_knowledge_events
			WHERE negative_knowledge_id=nk.id ORDER BY sequence_no DESC LIMIT 1
		) le ON true
		LEFT JOIN negative_knowledge_evidence nke ON nke.negative_knowledge_id=nk.id AND nke.project_id=nk.project_id
		LEFT JOIN evidence e ON e.id=nke.evidence_id AND e.project_id=nke.project_id
		WHERE nk.project_id=$1
		GROUP BY nk.id,le.event_type,le.payload
		ORDER BY nk.created_at DESC,nk.id
		LIMIT $2 OFFSET $3
	`
	rows,err:=r.db.Query(ctx,query,projectID,limit,offset)
	if err!=nil { return nil,err }
	defer rows.Close()
	items:=make([]negativeknowledge.Record,0)
	for rows.Next(){
		var item negativeknowledge.Record
		var scope,conditions,evidenceIDs,invalidations,evidenceJSON []byte
		err:=rows.Scan(&item.ID,&item.ProjectID,&item.Category,&item.Statement,&scope,&conditions,&item.Owner,
			&evidenceIDs,&invalidations,&item.ExpiresAt,&item.CreatedAt,&item.Status,&item.DependencyStatus,
			&item.InvalidationReason,&evidenceJSON)
		if err!=nil { return nil,err }
		item.Scope,item.Conditions=scope,conditions
		if err:=json.Unmarshal(evidenceIDs,&item.EvidenceIDs);err!=nil{return nil,err}
		if err:=json.Unmarshal(invalidations,&item.InvalidationConditions);err!=nil{return nil,err}
		if err:=json.Unmarshal(evidenceJSON,&item.Evidence);err!=nil{return nil,err}
		if item.Evidence==nil { item.Evidence=[]negativeknowledge.EvidenceLink{} }
		if item.Status=="LEGACY_UNAUDITED" && len(item.EvidenceIDs)>0 && len(item.Evidence)==0 { item.DependencyStatus="UNVERIFIED_LEGACY_REFERENCES" }
		items=append(items,item)
	}
	if err:=rows.Err();err!=nil{return nil,err}
	return items,nil
}

func (r *NegativeKnowledgeRepository) ListEvents(ctx context.Context, projectID, recordID string, after int64, limit int) (negativeknowledge.Page,error) {
	rows,err:=r.db.Query(ctx,
		"SELECT e.id::text,e.negative_knowledge_id::text,e.sequence_no,e.event_type,e.actor_type,e.actor_id,e.payload,e.occurred_at::text,e.request_id,COALESCE(e.previous_event_hash,''),e.event_hash "+
			"FROM negative_knowledge_events e JOIN negative_knowledge n ON n.id=e.negative_knowledge_id AND n.project_id=$1 "+
			"WHERE e.negative_knowledge_id=$2 AND e.sequence_no>$3 ORDER BY e.sequence_no LIMIT $4",
		projectID,recordID,after,limit+1)
	if err!=nil{return negativeknowledge.Page{},err}
	defer rows.Close()
	items:=make([]negativeknowledge.Event,0,limit)
	for rows.Next(){
		var item negativeknowledge.Event
		if err:=rows.Scan(&item.ID,&item.NegativeKnowledgeID,&item.SequenceNo,&item.EventType,&item.ActorType,&item.ActorID,
			&item.Payload,&item.OccurredAt,&item.RequestID,&item.PreviousEventHash,&item.EventHash);err!=nil{return negativeknowledge.Page{},err}
		items=append(items,item)
	}
	if err:=rows.Err();err!=nil{return negativeknowledge.Page{},err}
	page:=negativeknowledge.Page{Items:items,After:after}
	if len(items)>limit { page.Items=items[:limit];page.HasMore=true }
	if len(page.Items)>0 { page.NextAfter=page.Items[len(page.Items)-1].SequenceNo }
	return page,nil
}
