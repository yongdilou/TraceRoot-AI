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
};
type SnapshotDetail = SnapshotSummary & {
 investigation_id:string; project_id:string; schema_version:string; manifest_sha256:string;
 integrity_status:"VERIFIED"|"BROKEN"; input_snapshot:Record<string,unknown>;
 evaluation_snapshot:{evaluation?:{status:string;passed_checks:number;required_checks:number;findings?:unknown[]}};
 assessment_revisions:{assessment_id:string;check_id:string;revision_no:number;status:string}[];
 evidence_fingerprints:{evidence_id:string;content_hash:string;source_version?:string;lifecycle_status:string;taint_labels:string[]}[];
};

const props=defineProps<{investigationId:string;request:APIRequest;snapshotsEnabled?:boolean}>();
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
const current=computed(()=>items.value.find(item=>item.check_id===checkID.value)??null);
const statuses:AssessmentStatus[]=["PASS","FAIL","UNKNOWN","BLOCKED"];
const relations:RelationType[]=["SUPPORTS","CONTRADICTS","QUALIFIES","CONTEXTUALIZES","DERIVED_FROM"];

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
 }catch(e){snapshotError.value=e instanceof Error?e.message:"Snapshot details could not be loaded.";}
 finally{openingSnapshotID.value="";}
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
watch(()=>props.investigationId,async()=>{items.value=[];snapshotItems.value=[];selectedSnapshot.value=null;await load();await loadSnapshots();},{immediate:true});
watch(caseID,async()=>{items.value=[];snapshotItems.value=[];selectedSnapshot.value=null;await load();await loadSnapshots();});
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
    <button type="button" class="secondary-button" :disabled="openingSnapshotID===snapshot.id" @click="openSnapshot(snapshot.id)">{{openingSnapshotID===snapshot.id?"Opening…":"Inspect snapshot"}}</button>
   </article>
   <p v-if="!snapshotItems.length&&!snapshotLoading" class="muted">No immutable evaluation snapshots have been created for this case.</p>
   <article v-if="selectedSnapshot" class="assessment-row snapshot-detail">
    <div class="dossier-row">
     <strong>Snapshot integrity</strong>
     <span class="tag" :class="{enabled:selectedSnapshot.integrity_status==='VERIFIED',warning:selectedSnapshot.integrity_status==='BROKEN'}">{{selectedSnapshot.integrity_status}}</span>
    </div>
    <small>Evaluator {{selectedSnapshot.evaluator_version}} · Manifest SHA-256 {{selectedSnapshot.manifest_sha256}}</small>
    <small>Input SHA-256 {{selectedSnapshot.input_sha256}}</small>
    <small>Assessment revisions {{selectedSnapshot.assessment_revisions.length}} · Evidence fingerprints {{selectedSnapshot.evidence_fingerprints.length}}</small>
    <small>Integrity verification proves stored hash consistency only; it is not a signature or source-authenticity attestation.</small>
    <p>Evaluation result: {{selectedSnapshot.evaluation_snapshot.evaluation?.status??selectedSnapshot.evaluation_status}}</p>
   </article>
  </div>
 </section>
</template>
