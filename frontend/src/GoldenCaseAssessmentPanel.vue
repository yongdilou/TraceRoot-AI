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

const props=defineProps<{investigationId:string;request:APIRequest}>();
const caseID=ref("invoice-amount-recalculation");
const checkID=ref("currency_minor_units");
const status=ref<AssessmentStatus>("UNKNOWN");
const rationale=ref("");
const evidenceID=ref("");
const relation=ref<RelationType>("SUPPORTS");
const evidenceRationale=ref("");
const items=ref<Assessment[]>([]);
const loading=ref(false),saving=ref(false),error=ref(""),message=ref("");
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
watch(()=>props.investigationId,load,{immediate:true});
watch(caseID,()=>{items.value=[];load();});
</script>

<template>
 <section class="panel golden-assessment-panel">
  <div class="section-heading">
   <div><span class="eyebrow">HUMAN REVIEW / APPEND-ONLY</span><h3>Golden-case check assessments</h3></div>
   <button type="button" class="secondary-button" :disabled="loading" @click="load">{{loading?"Loading…":"Refresh"}}</button>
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
 </section>
</template>
