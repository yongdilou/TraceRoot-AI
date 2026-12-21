package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeimpact"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
)

type CodeImpactRepository struct { db *pgxpool.Pool }

func NewCodeImpactRepository(db *pgxpool.Pool) *CodeImpactRepository {
	return &CodeImpactRepository{db:db}
}

func (r *CodeImpactRepository) AnalyzeChangedPaths(
	ctx context.Context, projectID, repositoryID, baselineSHA, candidateSHA string,
	changed []gitreadonly.ChangedPath,
) ([]codeimpact.FileChange, []codeimpact.Impact, bool, error) {
	if len(changed)==0{return []codeimpact.FileChange{},[]codeimpact.Impact{},false,nil}
	paths:=make([]string,0,len(changed))
	changeTypes:=make(map[string]string,len(changed))
	for _,item:=range changed{paths=append(paths,item.Path);changeTypes[item.Path]=item.ChangeType}

	const filesQuery=`
WITH base_snapshot AS (
	SELECT ss.id,ss.status FROM source_snapshots ss
	JOIN repositories r ON r.id=ss.repository_id
	WHERE r.project_id=$1 AND ss.repository_id=$2 AND ss.commit_sha=$3
	LIMIT 1
),
candidate_snapshot AS (
	SELECT ss.id,ss.status FROM source_snapshots ss
	JOIN repositories r ON r.id=ss.repository_id
	WHERE r.project_id=$1 AND ss.repository_id=$2 AND ss.commit_sha=$4
	LIMIT 1
),
requested AS (
	SELECT unnest($5::text[]) AS path
)
SELECT
	p.path,
	COALESCE((SELECT status FROM base_snapshot),'NOT_INDEXED'),
	COALESCE((SELECT status FROM candidate_snapshot),'NOT_INDEXED'),
	COALESCE(bf.content_sha256,''),
	COALESCE(cf.content_sha256,''),
	COALESCE(bf.parse_status,CASE WHEN (SELECT status FROM base_snapshot) IS NULL THEN 'NOT_INDEXED' ELSE 'FILE_NOT_INDEXED' END),
	COALESCE(cf.parse_status,CASE WHEN (SELECT status FROM candidate_snapshot) IS NULL THEN 'NOT_INDEXED' ELSE 'FILE_NOT_INDEXED' END),
	COALESCE((
		SELECT array_agg(symbol_key ORDER BY symbol_key) FROM (
			SELECT symbol_key FROM code_symbols WHERE source_file_id=bf.id ORDER BY symbol_key LIMIT 100
		) before_symbols
	),ARRAY[]::text[]),
	COALESCE((
		SELECT array_agg(symbol_key ORDER BY symbol_key) FROM (
			SELECT symbol_key FROM code_symbols WHERE source_file_id=cf.id ORDER BY symbol_key LIMIT 100
		) after_symbols
	),ARRAY[]::text[])
FROM requested p
LEFT JOIN base_snapshot bs ON TRUE
LEFT JOIN candidate_snapshot cs ON TRUE
LEFT JOIN code_source_files bf ON bf.snapshot_id=bs.id AND bf.path=p.path
LEFT JOIN code_source_files cf ON cf.snapshot_id=cs.id AND cf.path=p.path
ORDER BY p.path
`
	rows,err:=r.db.Query(ctx,filesQuery,projectID,repositoryID,baselineSHA,candidateSHA,paths)
	if err!=nil{return nil,nil,false,err}
	files:=make([]codeimpact.FileChange,0,len(changed))
	for rows.Next(){
		var item codeimpact.FileChange
		if err:=rows.Scan(&item.Path,&item.BaseIndexStatus,&item.CandidateIndexStatus,
			&item.BaseContentSHA256,&item.CandidateContentSHA256,&item.BaseParseStatus,&item.CandidateParseStatus,
			&item.SymbolsBefore,&item.SymbolsAfter);err!=nil{rows.Close();return nil,nil,false,err}
		item.ChangeType=changeTypes[item.Path]
		files=append(files,item)
	}
	if err:=rows.Err();err!=nil{rows.Close();return nil,nil,false,err}
	rows.Close()

	const impactsQuery=`
WITH base_snapshot AS (
	SELECT ss.id FROM source_snapshots ss
	JOIN repositories r ON r.id=ss.repository_id
	WHERE r.project_id=$1 AND ss.repository_id=$2 AND ss.commit_sha=$3 AND $4<>''
	LIMIT 1
),
base_files AS (
	SELECT p.path, f.content_sha256
	FROM unnest($5::text[]) p(path)
	LEFT JOIN base_snapshot bs ON TRUE
	LEFT JOIN code_source_files f ON f.snapshot_id=bs.id AND f.path=p.path
),
matched_evidence AS (
	SELECT DISTINCT
		p.path,e.id::text AS evidence_id,e.content_hash,e.lifecycle_status,
		COALESCE(e.expires_at::text,'') AS expires_at,e.taint_labels,
		COALESCE(e.source_locator->>'commit_sha','') AS evidence_commit_sha,
		CASE WHEN e.source_locator->>'commit_sha'=$3 THEN 'BASELINE_COMMIT_MATCH'
			ELSE 'BASELINE_CONTENT_HASH_MATCH' END AS match_basis
	FROM base_files p
	JOIN evidence e ON e.project_id=$1
		AND e.evidence_type='GIT_BLOB'
		AND e.source_locator->>'repository_id'=$2
		AND e.source_locator->>'path'=p.path
		AND (
			e.source_locator->>'commit_sha'=$3
			OR (p.content_sha256 IS NOT NULL AND p.content_sha256<>'' AND e.content_hash=p.content_sha256)
		)
),
dependencies AS (
	SELECT 'CLAIM'::text AS subject_kind,c.id::text AS subject_id,
		c.claim_key||' · r'||c.revision::text AS subject_label,c.epistemic_status AS subject_status,
		ce.relation_type,me.*
	FROM matched_evidence me
	JOIN evidence e ON e.id::text=me.evidence_id
	JOIN claim_evidence ce ON ce.evidence_id=e.id AND ce.project_id=$1
	JOIN claims c ON c.id=ce.claim_id AND c.project_id=$1

	UNION ALL

	SELECT 'HYPOTHESIS',h.id::text,left(h.statement,180),h.status,
		he.relation_type,me.*
	FROM matched_evidence me
	JOIN evidence e ON e.id::text=me.evidence_id
	JOIN hypothesis_evidence he ON he.evidence_id=e.id AND he.project_id=$1
	JOIN hypotheses h ON h.id=he.hypothesis_id AND h.project_id=$1

	UNION ALL

	SELECT 'HYPOTHESIS_TEST',ht.id::text,ht.test_key,ht.result_status,
		hte.relation_type,me.*
	FROM matched_evidence me
	JOIN evidence e ON e.id::text=me.evidence_id
	JOIN hypothesis_test_evidence hte ON hte.evidence_id=e.id AND hte.project_id=$1
	JOIN hypothesis_tests ht ON ht.id=hte.test_id AND ht.project_id=$1

	UNION ALL

	SELECT 'NEGATIVE_KNOWLEDGE',nk.id::text,
		nk.category||' · '||left(nk.statement,140),
		CASE WHEN latest.event_type='INVALIDATED' THEN 'INVALIDATED'
			WHEN nk.expires_at IS NOT NULL AND nk.expires_at<=now() THEN 'EXPIRED'
			WHEN latest.event_type IS NULL THEN 'LEGACY_UNAUDITED' ELSE 'ACTIVE' END,
		nke.relation_type,me.*
	FROM matched_evidence me
	JOIN evidence e ON e.id::text=me.evidence_id
	JOIN negative_knowledge_evidence nke ON nke.evidence_id=e.id AND nke.project_id=$1
	JOIN negative_knowledge nk ON nk.id=nke.negative_knowledge_id AND nk.project_id=$1
	LEFT JOIN LATERAL (
		SELECT event_type FROM negative_knowledge_events
		WHERE negative_knowledge_id=nk.id ORDER BY sequence_no DESC LIMIT 1
	) latest ON TRUE
)
SELECT subject_kind,subject_id,subject_label,subject_status,relation_type,
	evidence_id,evidence_commit_sha,content_hash,lifecycle_status,expires_at,taint_labels,
	path,match_basis
FROM dependencies
ORDER BY path,subject_kind,subject_id,evidence_id
LIMIT 1001
`
	rows,err=r.db.Query(ctx,impactsQuery,projectID,repositoryID,baselineSHA,candidateSHA,paths)
	if err!=nil{return nil,nil,false,err}
	defer rows.Close()
	impacts:=make([]codeimpact.Impact,0)
	for rows.Next(){
		var item codeimpact.Impact
		var taints []byte
		if err:=rows.Scan(&item.SubjectKind,&item.SubjectID,&item.SubjectLabel,&item.SubjectStatus,&item.RelationType,
			&item.EvidenceID,&item.EvidenceCommitSHA,&item.EvidenceContentHash,&item.EvidenceLifecycleStatus,
			&item.EvidenceExpiresAt,&taints,&item.SourcePath,&item.MatchBasis);err!=nil{return nil,nil,false,err}
		_ = json.Unmarshal(taints,&item.EvidenceTaintLabels)
		if item.EvidenceTaintLabels==nil{item.EvidenceTaintLabels=[]string{}}
		item.ImpactStatus="POTENTIALLY_AFFECTED"
		impacts=append(impacts,item)
	}
	if err:=rows.Err();err!=nil{return nil,nil,false,err}
	truncated:=len(impacts)>1000
	if truncated{impacts=impacts[:1000]}
	if files==nil{files=[]codeimpact.FileChange{}}
	if impacts==nil{impacts=[]codeimpact.Impact{}}
	return files,impacts,truncated,nil
}
