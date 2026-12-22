<script setup lang="ts">
import { computed, ref, watch } from "vue";

type AssessmentStatus = "PASS" | "FAIL" | "UNKNOWN" | "BLOCKED";
type RelationType = "SUPPORTS" | "CONTRADICTS" | "QUALIFIES" | "CONTEXTUALIZES" | "DERIVED_FROM";
type EvidenceLink = {
  assessment_id:string; evidence_id:string; relation_type:RelationType; rationale:string;
  evidence_type:string; source_version?:string; content_hash:string; lifecycle_status:string;
  taint_labels:string[]; created_at:string;
};
type Assessment = {
  id:string; investigation_id:string; case_id:string; check_id:string; revision_no:number;
  supersedes_assessment_id?:string; status:AssessmentStatus; rationale:string;
  actor_subject:string; request_id?:string; created_at:string; evidence:EvidenceLink[];
};
type APIRequest = <T>(url:string,init?:RequestInit)=>Promise<T>;
type SnapshotSummary = {
 id:string; case_id:string; evaluation_status:string; snapshot_sha256:string;
 input_sha256:string; created_at:string; actor_subject:string; manifest_version:string;
 evaluator_version:string;
 evaluator_contract_sha256?:string; evaluator_implementation_revision?:string;
 evaluator_manifest_catalog_sha256?:string; evaluator_source_revision?:string;
 evaluator_source_dirty?:string; evaluator_go_version?:string; evaluator_platform?:string;
};
type SnapshotCheckRef = {assessment_id:string;check_id:string;revision_no:number;status:string};
type SnapshotEvidenceRef = {evidence_id:string;content_hash:string;source_version?:string;lifecycle_status:string;taint_labels:string[]};
type SnapshotInput = Record<string,unknown> & {
 capture_started_at?:string; capture_completed_at?:string; consistency_model?:string;
 verification_pass_started_at?:string; verification_pass_completed_at?:string;
 consistency_status?:string; read_set_sha256?:string; verification_read_set_sha256?:string;
};
type SnapshotDetail = SnapshotSummary & {
 investigation_id:string; project_id:string; schema_version:string; manifest_sha256:string;
 integrity_status:"VERIFIED"|"BROKEN"; input_snapshot:SnapshotInput;
 evaluation_snapshot:{evaluation?:{status:string;passed_checks:number;required_checks:number;findings?:unknown[]}};
 assessment_revisions:SnapshotCheckRef[];
 evidence_fingerprints:SnapshotEvidenceRef[];
};
type SnapshotCheckDiff = {checkID:string;change:"ADDED"|"REMOVED"|"CHANGED";older?:SnapshotCheckRef;newer?:SnapshotCheckRef};
type SnapshotEvidenceDiff = {evidenceID:string;change:"ADDED"|"REMOVED"|"CHANGED";older?:SnapshotEvidenceRef;newer?:SnapshotEvidenceRef};
type SnapshotComparison = {older:SnapshotDetail;newer:SnapshotDetail};
type SnapshotReevaluation = {
 id:string; investigation_id:string; project_id:string; snapshot_id:string;
 source_snapshot_sha256:string; manifest_sha256:string; evaluator_version:string;
 evaluator_contract_sha256?:string; evaluator_implementation_revision?:string;
 evaluator_manifest_catalog_sha256?:string; evaluator_source_revision?:string;
 evaluator_source_dirty?:string; evaluator_go_version?:string; evaluator_platform?:string;
 evaluation_status:string; evaluation_result:{status:string;passed_checks:number;required_checks:number;generated_at:string;interpretation:string};
 result_sha256:string; reason:string; actor_subject:string; request_id?:string;
 integrity_status:"VERIFIED"|"BROKEN"; created_at:string;
};

const props=defineProps<{investigationId:string;request:APIRequest;snapshotsEnabled?:boolean;reevaluationsEnabled?:boolean}>();
const caseID=ref("invoice-amount-recalculation");
const checkID=ref("currency_minor_units");
const status=ref<AssessmentStatus>("UNKNOWN");
const rationale=ref("");
const evidenceID=ref("");
const relation=ref<RelationType>("SUPPORTS");
const evidenceRationale=ref("");
const items=ref<Assessment[]>([]);
const loading=ref(false),saving=ref(false),error=ref(""),message=ref("");
const snapshotLoading=ref(false),snapshotSaving=ref(false),snapshotError=ref("");
const snapshotItems=ref<SnapshotSummary[]>([]);
const selectedSnapshot=ref<SnapshotDetail|null>(null);
const openingSnapshotID=ref("");
const comparisonLoading=ref(false);
const comparison=ref<SnapshotComparison|null>(null);
const comparingSnapshotID=ref("");
const reevaluationReason=ref("");
const reevaluationSavingID=ref("");
const reevaluationError=ref("");
const reevaluationItems=ref<SnapshotReevaluation[]>([]);
const reevaluationLoading=ref(false);
const current=computed(()=>items.value.find(item=>item.check_id===checkID.value)??null);
const statuses:AssessmentStatus[]=["PASS","FAIL","UNKNOWN","BLOCKED"];
const relations:RelationType[]=["SUPPORTS","CONTRADICTS","QUALIFIES","CONTEXTUALIZES","DERIVED_FROM"];

const comparisonDiff=computed(()=>{
 const pair=comparison.value;
 if(!pair)return null;
 const oldChecks=new Map(pair.older.assessment_revisions.map(item=>[item.check_id,item]));
 const newChecks=new Map(pair.newer.assessment_revisions.map(item=>[item.check_id,item]));
 const checkIDs=[...new Set([...oldChecks.keys(),...newChecks.keys()])].sort();
 const checks:SnapshotCheckDiff[]=[];
 for(const checkID of checkIDs){
  const older=oldChecks.get(checkID),newer=newChecks.get(checkID);
  if(!older)checks.push({checkID,change:"ADDED",newer});
  else if(!newer)checks.push({checkID,change:"REMOVED",older});
  else if(older.assessment_id!==newer.assessment_id||older.revision_no!==newer.revision_no||older.status!==newer.status)
   checks.push({checkID,change:"CHANGED",older,newer});
 }
 const oldEvidence=new Map(pair.older.evidence_fingerprints.map(item=>[item.evidence_id,item]));
 const newEvidence=new Map(pair.newer.evidence_fingerprints.map(item=>[item.evidence_id,item]));
 const evidenceIDs=[...new Set([...oldEvidence.keys(),...newEvidence.keys()])].sort();
 const evidence:SnapshotEvidenceDiff[]=[];
 for(const evidenceID of evidenceIDs){
  const older=oldEvidence.get(evidenceID),newer=newEvidence.get(evidenceID);
  if(!older)evidence.push({evidenceID,change:"ADDED",newer});
  else if(!newer)evidence.push({evidenceID,change:"REMOVED",older});
  else{
   const oldLabels=[...older.taint_labels].sort().join("|");
   const newLabels=[...newer.taint_labels].sort().join("|");
   if(older.content_hash!==newer.content_hash||older.source_version!==newer.source_version||
      older.lifecycle_status!==newer.lifecycle_status||oldLabels!==newLabels)
    evidence.push({evidenceID,change:"CHANGED",older,newer});
  }
 }
 return {
  checks,evidence,
  evaluationStatusChanged:pair.older.evaluation_status!==pair.newer.evaluation_status,
  inputChanged:pair.older.input_sha256!==pair.newer.input_sha256,
  manifestChanged:pair.older.manifest_sha256!==pair.newer.manifest_sha256||pair.older.manifest_version!==pair.newer.manifest_version,
  evaluatorChanged:pair.older.evaluator_version!==pair.newer.evaluator_version
 };
});

async function load(){
 if(!props.investigationId||!caseID.value.trim())return;
 loading.value=true;error.value="";
 try{
  const result=await props.request<{items:Assessment[];case_id:string}>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+"/golden-case-check-assessments?case_id="+encodeURIComponent(caseID.value.trim())
  );
  items.value=result.items??[];
 }catch(e){error.value=e instanceof Error?e.message:"Assessment history could not be loaded.";}
 finally{loading.value=false;}
}
async function loadSnapshots(){
 if(!props.snapshotsEnabled||!props.investigationId||!caseID.value.trim())return;
 snapshotLoading.value=true;snapshotError.value="";
 try{
  const result=await props.request<{items:SnapshotSummary[];case_id:string}>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+
   "/golden-case-evaluation-snapshots?case_id="+encodeURIComponent(caseID.value.trim())+"&limit=20"
  );
  snapshotItems.value=result.items??[];
 }catch(e){snapshotError.value=e instanceof Error?e.message:"Snapshot history could not be loaded.";}
 finally{snapshotLoading.value=false;}
}
async function createSnapshot(){
 if(!props.snapshotsEnabled||!caseID.value.trim())return;
 snapshotSaving.value=true;snapshotError.value="";error.value="";
 try{
  const created=await props.request<SnapshotDetail>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+"/golden-case-evaluation-snapshots",
   {method:"POST",body:JSON.stringify({case_id:caseID.value.trim()})}
  );
  selectedSnapshot.value=created;
  message.value="Immutable evaluation snapshot recorded. Integrity: "+created.integrity_status+".";
  await loadSnapshots();
 }catch(e){snapshotError.value=e instanceof Error?e.message:"Evaluation snapshot could not be recorded.";}
 finally{snapshotSaving.value=false;}
}
async function openSnapshot(snapshotID:string){
 if(!props.snapshotsEnabled)return;
 openingSnapshotID.value=snapshotID;snapshotError.value="";
 try{
  selectedSnapshot.value=await props.request<SnapshotDetail>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+
   "/golden-case-evaluation-snapshots/"+encodeURIComponent(snapshotID)
  );
  await loadReevaluations(snapshotID);
 }catch(e){snapshotError.value=e instanceof Error?e.message:"Snapshot details could not be loaded.";}
 finally{openingSnapshotID.value="";}
}

async function compareWithLatest(snapshotID:string){
 if(!props.snapshotsEnabled||snapshotItems.value.length<2)return;
 const newest=snapshotItems.value[0];
 const selected=snapshotItems.value.find(item=>item.id===snapshotID);
 if(!selected||!newest)return;
 const other=selected.id===newest.id?snapshotItems.value[1]:newest;
 if(!other)return;
 comparisonLoading.value=true;comparingSnapshotID.value=snapshotID;snapshotError.value="";
 try{
  const base="/api/v1/investigations/"+encodeURIComponent(props.investigationId)+"/golden-case-evaluation-snapshots/";
  const [first,second]=await Promise.all([
   props.request<SnapshotDetail>(base+encodeURIComponent(selected.id)),
   props.request<SnapshotDetail>(base+encodeURIComponent(other.id))
  ]);
  const [older,newer]=new Date(first.created_at).getTime()<=new Date(second.created_at).getTime()?[first,second]:[second,first];
  comparison.value={older,newer};
 }catch(e){
  snapshotError.value=e instanceof Error?e.message:"Snapshot comparison could not be loaded.";
 }finally{
  comparisonLoading.value=false;
  comparingSnapshotID.value="";
 }
}

async function loadReevaluations(snapshotID:string){
 if(!props.reevaluationsEnabled||!props.investigationId)return;
 reevaluationLoading.value=true;reevaluationError.value="";
 try{
  const result=await props.request<{items:SnapshotReevaluation[];snapshot_id:string}>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+
   "/golden-case-evaluation-snapshots/"+encodeURIComponent(snapshotID)+"/reevaluations?limit=20"
  );
  reevaluationItems.value=result.items??[];
 }catch(e){
  reevaluationError.value=e instanceof Error?e.message:"Historical re-evaluation history could not be loaded.";
 }finally{
  reevaluationLoading.value=false;
 }
}
async function reevaluateSnapshot(snapshotID:string){
 if(!props.reevaluationsEnabled||reevaluationReason.value.trim().length<10)return;
 reevaluationSavingID.value=snapshotID;reevaluationError.value="";snapshotError.value="";
 try{
  await props.request<SnapshotReevaluation>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+
   "/golden-case-evaluation-snapshots/"+encodeURIComponent(snapshotID)+"/reevaluations",
   {method:"POST",body:JSON.stringify({reason:reevaluationReason.value.trim()})}
  );
  reevaluationReason.value="";
  await loadReevaluations(snapshotID);
  message.value="A new immutable historical re-evaluation was recorded.";
 }catch(e){
  reevaluationError.value=e instanceof Error?e.message:"Historical snapshot re-evaluation could not be completed.";
 }finally{
  reevaluationSavingID.value="";
 }
}
async function record(){
 if(!caseID.value.trim()||!checkID.value.trim()||rationale.value.trim().length<10)return;
 saving.value=true;error.value="";message.value="";
 try{
  const evidence=evidenceID.value.trim()? [{
   evidence_id:evidenceID.value.trim(),relation_type:relation.value,rationale:evidenceRationale.value.trim()
  }]:[];
  const payload={
   case_id:caseID.value.trim(),check_id:checkID.value.trim(),status:status.value,
   rationale:rationale.value.trim(),
   ...(current.value?{supersedes_assessment_id:current.value.id}:{}),
   evidence
  };
  await props.request<Assessment>(
   "/api/v1/investigations/"+encodeURIComponent(props.investigationId)+"/golden-case-check-assessments",
   {method:"POST",body:JSON.stringify(payload)}
  );
  message.value="A new immutable assessment revision was recorded.";
  rationale.value="";evidenceID.value="";evidenceRationale.value="";
  await load();
 }catch(e){error.value=e instanceof Error?e.message:"Assessment could not be recorded.";}
 finally{saving.value=false;}
}
watch(()=>props.investigationId,async()=>{items.value=[];snapshotItems.value=[];selectedSnapshot.value=null;comparison.value=null;reevaluationItems.value=[];await load();await loadSnapshots();},{immediate:true});
watch(caseID,async()=>{items.value=[];snapshotItems.value=[];selectedSnapshot.value=null;comparison.value=null;reevaluationItems.value=[];await load();await loadSnapshots();});
</script>

<template>
 <section class="panel golden-assessment-panel">
  <div class="section-heading">
   <div><span class="eyebrow">HUMAN REVIEW / APPEND-ONLY</span><h3>Golden-case check assessments</h3></div>
   <div class="snapshot-toolbar">
    <button type="button" class="secondary-button" :disabled="loading" @click="load">{{loading?"Loading…":"Refresh"}}</button>
    <button v-if="snapshotsEnabled" type="button" class="secondary-button" :disabled="snapshotSaving||snapshotLoading" @click="createSnapshot">{{snapshotSaving?"Capturing…":"Capture evaluation snapshot"}}</button>
   </div>
  </div>
  <p class="muted">A recorded PASS is a reviewer assessment, not proof of root cause. Corrections create a new revision; previous records remain immutable.</p>
  <p v-if="error" class="message error" role="alert">{{error}}</p>
  <p v-if="message" class="message success" role="status">{{message}}</p>
  <form class="form-grid" @submit.prevent="record">
   <div><label>Manifest case ID</label><input v-model="caseID" required maxlength="80" placeholder="invoice-amount-recalculation"/></div>
   <div><label>Required check ID</label><input v-model="checkID" required maxlength="80" placeholder="currency_minor_units"/></div>
   <div><label>Assessment status</label><select v-model="status"><option v-for="item in statuses" :key="item" :value="item">{{item}}</option></select></div>
   <div class="full"><label>Assessment rationale (10–2000 characters)</label><textarea v-model="rationale" required minlength="10" maxlength="2000" rows="2" placeholder="Describe what was inspected and why this status is justified."/></div>
   <div><label>Evidence UUID (optional for UNKNOWN/BLOCKED)</label><input v-model="evidenceID" maxlength="36" placeholder="Existing same-project ACTIVE evidence ID"/></div>
   <div><label>Evidence relation</label><select v-model="relation"><option v-for="item in relations" :key="item" :value="item">{{item}}</option></select></div>
   <div class="full"><label>Evidence rationale</label><textarea v-model="evidenceRationale" minlength="10" maxlength="2000" rows="2" placeholder="Explain how this evidence relates to the check."/></div>
   <div class="full actions">
    <button type="submit" :disabled="saving||loading||rationale.trim().length<10">{{saving?"Recording…":current?"Record correction (revision "+(current.revision_no+1)+")":"Record assessment"}}</button>
    <span class="muted" v-if="current">Latest revision {{current.revision_no}} · {{current.status}} · {{current.actor_subject}}</span>
    <span class="muted" v-else>No assessment recorded for this check.</span>
   </div>
  </form>
  <div class="assessment-history">
   <h4>Latest recorded checks · {{items.length}}</h4>
   <article v-for="item in items" :key="item.id" class="assessment-row">
    <div class="dossier-row"><strong>{{item.check_id}}</strong><span class="tag" :class="{enabled:item.status==='PASS',warning:item.status==='FAIL'||item.status==='BLOCKED'}">{{item.status}}</span></div>
    <p>{{item.rationale}}</p>
    <small>Revision {{item.revision_no}} · {{new Date(item.created_at).toLocaleString()}} · {{item.actor_subject}}</small>
    <div v-for="ev in item.evidence" :key="ev.evidence_id" class="dossier-evidence-row">
     <code>{{ev.evidence_id}}</code><span class="tag">{{ev.relation_type}}</span><small>{{ev.evidence_type}} · {{ev.lifecycle_status}} · {{ev.content_hash}}</small>
    </div>
   </article>
   <p v-if="!items.length&&!loading" class="muted">No check assessments have been recorded for this manifest yet.</p>
  </div>
  <div v-if="snapshotsEnabled" class="assessment-history snapshot-history">
   <div class="snapshot-heading">
    <h4>Immutable evaluation snapshots · {{snapshotItems.length}}</h4>
    <button type="button" class="secondary-button" :disabled="snapshotLoading" @click="loadSnapshots">{{snapshotLoading?"Loading…":"Refresh snapshots"}}</button>
   </div>
   <p v-if="snapshotError" class="message error" role="alert">{{snapshotError}}</p>
   <article v-for="snapshot in snapshotItems" :key="snapshot.id" class="assessment-row snapshot-row">
    <div class="dossier-row">
     <strong>{{snapshot.evaluation_status}}</strong>
     <span class="tag">{{snapshot.manifest_version}}</span>
    </div>
    <small>{{snapshot.id}} · {{new Date(snapshot.created_at).toLocaleString()}} · {{snapshot.actor_subject}}</small>
    <small>Snapshot SHA-256 · {{snapshot.snapshot_sha256}}</small>
    <div class="snapshot-card-actions">
     <button type="button" class="secondary-button" :disabled="openingSnapshotID===snapshot.id" @click="openSnapshot(snapshot.id)">{{openingSnapshotID===snapshot.id?"Opening…":"Inspect snapshot"}}</button>
     <button type="button" class="secondary-button" :disabled="snapshotItems.length<2||comparisonLoading" @click="compareWithLatest(snapshot.id)">{{comparisonLoading&&comparingSnapshotID===snapshot.id?"Comparing…":"Compare with latest"}}</button>
    </div>
   </article>
   <p v-if="!snapshotItems.length&&!snapshotLoading" class="muted">No immutable evaluation snapshots have been created for this case.</p>
   <article v-if="selectedSnapshot" class="assessment-row snapshot-detail">
    <div class="dossier-row">
     <strong>Snapshot integrity</strong>
     <span class="tag" :class="{enabled:selectedSnapshot.integrity_status==='VERIFIED',warning:selectedSnapshot.integrity_status==='BROKEN'}">{{selectedSnapshot.integrity_status}}</span>
    </div>
    <small>Evaluator {{selectedSnapshot.evaluator_version}} · Manifest SHA-256 {{selectedSnapshot.manifest_sha256}}</small>
    <small>Evaluator contract SHA-256 · {{selectedSnapshot.evaluator_contract_sha256??"LEGACY — no semantic contract fingerprint"}}</small>
    <small>Evaluator implementation revision · {{selectedSnapshot.evaluator_implementation_revision??"Not pinned"}} · Manifest catalog SHA-256 · {{selectedSnapshot.evaluator_manifest_catalog_sha256??"Not pinned"}}</small>
    <small>Build source revision · {{selectedSnapshot.evaluator_source_revision??"Unavailable"}} · Working tree dirty · {{selectedSnapshot.evaluator_source_dirty??"Unknown"}}</small>
    <small>Build toolchain · {{selectedSnapshot.evaluator_go_version??"Unknown"}} · {{selectedSnapshot.evaluator_platform??"Unknown"}}</small>
    <small>The contract fingerprint is not a compiled-binary hash or signed build attestation.</small>
    <small>Input SHA-256 {{selectedSnapshot.input_sha256}}</small>
    <small>Assessment revisions {{selectedSnapshot.assessment_revisions.length}} · Evidence fingerprints {{selectedSnapshot.evidence_fingerprints.length}}</small>
    <small>Observed window · {{selectedSnapshot.input_snapshot.capture_started_at?new Date(selectedSnapshot.input_snapshot.capture_started_at).toLocaleString():"Unavailable"}} → {{selectedSnapshot.input_snapshot.capture_completed_at?new Date(selectedSnapshot.input_snapshot.capture_completed_at).toLocaleString():"Unavailable"}}</small>
    <small>Consistency model · {{selectedSnapshot.input_snapshot.consistency_model??"Not recorded"}}</small>
    <small>Second read pass · {{selectedSnapshot.input_snapshot.consistency_status??"Not recorded"}} · {{selectedSnapshot.input_snapshot.verification_pass_started_at?new Date(selectedSnapshot.input_snapshot.verification_pass_started_at).toLocaleString():"Unavailable"}} → {{selectedSnapshot.input_snapshot.verification_pass_completed_at?new Date(selectedSnapshot.input_snapshot.verification_pass_completed_at).toLocaleString():"Unavailable"}}</small>
    <small>Read-set SHA-256 · {{selectedSnapshot.input_snapshot.read_set_sha256??"Unavailable"}} · Verification SHA-256 · {{selectedSnapshot.input_snapshot.verification_read_set_sha256??"Unavailable"}}</small>
    <small>Matching read sets detect changes visible across the two passes; they do not prove a globally atomic point-in-time or exclude change-and-revert races.</small>
    <small>Integrity verification proves stored hash consistency only; it is not a signature or source-authenticity attestation.</small>
    <p>Evaluation result: {{selectedSnapshot.evaluation_snapshot.evaluation?.status??selectedSnapshot.evaluation_status}}</p>
    <div v-if="reevaluationsEnabled" class="snapshot-reevaluation-controls">
     <label>Reason for historical re-evaluation (10–2000 characters)</label>
     <textarea v-model="reevaluationReason" rows="2" minlength="10" maxlength="2000" placeholder="Explain what review question the pinned historical evaluator should re-check." />
     <button type="button" class="secondary-button" :disabled="reevaluationSavingID===selectedSnapshot.id||reevaluationReason.trim().length<10" @click="reevaluateSnapshot(selectedSnapshot.id)">{{reevaluationSavingID===selectedSnapshot.id?"Re-evaluating…":"Re-evaluate this historical snapshot"}}</button>
    </div>
    <div v-if="reevaluationsEnabled" class="snapshot-reevaluation-history">
     <div class="snapshot-heading"><strong>Historical re-evaluations · {{reevaluationItems.length}}</strong><button type="button" class="secondary-button" :disabled="reevaluationLoading" @click="loadReevaluations(selectedSnapshot.id)">{{reevaluationLoading?"Loading…":"Refresh history"}}</button></div>
     <p v-if="reevaluationError" class="message error" role="alert">{{reevaluationError}}</p>
     <article v-for="item in reevaluationItems" :key="item.id" class="snapshot-reevaluation-row">
      <div class="dossier-row"><strong>{{item.evaluation_status}}</strong><span class="tag" :class="{enabled:item.integrity_status==='VERIFIED',warning:item.integrity_status==='BROKEN'}">{{item.integrity_status}}</span><span class="tag" :class="{enabled:item.evaluation_status===selectedSnapshot.evaluation_status,warning:item.evaluation_status!==selectedSnapshot.evaluation_status}">{{item.evaluation_status===selectedSnapshot.evaluation_status?"SAME AS SOURCE STATUS":"STATUS CHANGED"}}</span></div>
      <small>{{item.id}} · {{new Date(item.created_at).toLocaleString()}} · {{item.evaluator_version}}</small>
      <small>Checks · {{item.evaluation_result.passed_checks}} / {{item.evaluation_result.required_checks}} passed</small>
      <small>Source snapshot SHA-256 · {{item.source_snapshot_sha256}}</small>
      <small>Result SHA-256 · {{item.result_sha256}}</small>
      <p>{{item.reason}}</p>
      <small>Actor · {{item.actor_subject}}</small>
     </article>
     <p v-if="!reevaluationItems.length&&!reevaluationLoading" class="muted">No historical re-evaluations have been recorded for this snapshot.</p>
    </div>
   </article>
   <article v-if="comparison&&comparisonDiff" class="assessment-row snapshot-comparison">
    <div class="snapshot-heading">
     <h4>Snapshot comparison</h4>
     <button type="button" class="secondary-button" @click="comparison=null">Close comparison</button>
    </div>
    <p class="muted">Older snapshot {{comparison.older.id}} ({{new Date(comparison.older.created_at).toLocaleString()}}) → newer snapshot {{comparison.newer.id}} ({{new Date(comparison.newer.created_at).toLocaleString()}})</p>
    <div class="snapshot-diff-grid">
     <div class="snapshot-diff-cell"><small>Evaluation status</small><strong>{{comparison.older.evaluation_status}} → {{comparison.newer.evaluation_status}}</strong><span class="tag" :class="{enabled:!comparisonDiff.evaluationStatusChanged}">{{comparisonDiff.evaluationStatusChanged?"CHANGED":"UNCHANGED"}}</span></div>
     <div class="snapshot-diff-cell"><small>Input fingerprint</small><strong>{{comparisonDiff.inputChanged?"Changed":"Unchanged"}}</strong><span class="tag" :class="{warning:comparisonDiff.inputChanged,enabled:!comparisonDiff.inputChanged}">{{comparisonDiff.inputChanged?"DIFFERENT":"SAME"}}</span></div>
     <div class="snapshot-diff-cell"><small>Manifest / evaluator</small><strong>{{comparisonDiff.manifestChanged?"Manifest changed":"Manifest same"}} · {{comparisonDiff.evaluatorChanged?"Evaluator changed":"Evaluator same"}}</strong></div>
     <div class="snapshot-diff-cell"><small>Reference changes</small><strong>{{comparisonDiff.checks.length}} checks · {{comparisonDiff.evidence.length}} evidence records</strong></div>
    </div>
    <div class="snapshot-diff-section">
     <strong>Assessment changes · {{comparisonDiff.checks.length}}</strong>
     <div v-for="item in comparisonDiff.checks" :key="item.checkID" class="snapshot-diff-row">
      <code>{{item.checkID}}</code><span class="tag">{{item.change}}</span>
      <small>{{item.older?("r"+item.older.revision_no+" "+item.older.status):"—"}} → {{item.newer?("r"+item.newer.revision_no+" "+item.newer.status):"—"}}</small>
     </div>
     <p v-if="!comparisonDiff.checks.length" class="muted">No assessment revision or status changes were recorded.</p>
    </div>
    <div class="snapshot-diff-section">
     <strong>Evidence fingerprint changes · {{comparisonDiff.evidence.length}}</strong>
     <div v-for="item in comparisonDiff.evidence" :key="item.evidenceID" class="snapshot-diff-row">
      <code>{{item.evidenceID}}</code><span class="tag">{{item.change}}</span>
      <small>{{item.older?((item.older.content_hash||"no hash")+" · "+item.older.lifecycle_status):"—"}} → {{item.newer?((item.newer.content_hash||"no hash")+" · "+item.newer.lifecycle_status):"—"}}</small>
     </div>
     <p v-if="!comparisonDiff.evidence.length" class="muted">No evidence fingerprint changes were recorded.</p>
    </div>
    <small>Comparison reports metadata differences only. It does not infer why a status or source changed, and hash integrity is not a digital signature or source-authenticity proof.</small>
   </article>
  </div>
 </section>
</template>
