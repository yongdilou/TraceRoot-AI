<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
type EvidenceLink={evidence_id:string;relation_type:string;rationale:string;evidence_type:string;content_hash:string;lifecycle_status:string;taint_labels:string[];freshness:string};
type NegativeRecord={id:string;project_id:string;category:string;statement:string;scope:Record<string,unknown>;conditions:Record<string,unknown>;owner?:string;evidence_ids:string[];invalidation_conditions:string[];expires_at?:string;status:string;dependency_status:string;invalidation_reason?:string;evidence:EvidenceLink[];created_at:string};
type GraphNode={id:string;kind:string;label:string;status:string;content_hash?:string;evidence_type?:string;lifecycle_status?:string;freshness?:string;taint_labels?:string[];expires_at?:string;source_version?:string};
type GraphEdge={id:string;source_node_id:string;target_node_id:string;relation_type:string;status:string;description?:string};
type Graph={nodes:GraphNode[];edges:GraphEdge[];truncated:boolean;semantics:string[]};
type ReconciliationItem={subject_kind:string;subject_id:string;subject_label:string;subject_status:string;relation_type:string;evidence_id:string;evidence_type:string;evidence_lifecycle_status:string;evidence_freshness:string;evidence_expires_at?:string;evidence_source_version?:string;source_assessment:string;source_path?:string;original_commit_sha?:string;compared_commit_sha?:string;captured_content_hash?:string;compared_content_hash?:string;reason_code:string;recommended_action:string};
type ReconciliationReport={project_id:string;generated_at:string;items:ReconciliationItem[];returned_count:number;truncated:boolean;semantics:string[]};
const props=defineProps<{projectId:string}>();
const records=ref<NegativeRecord[]>([]),graph=ref<Graph|null>(null);
const reconciliation=ref<ReconciliationReport|null>(null);
const loading=ref(false),saving=ref(false),error=ref(""),message=ref("");
const invalidationReasons=reactive<Record<string,string>>({});
const draft=reactive({category:"FALSE_POSITIVE",statement:"",scope:"{}",conditions:"{}",owner:"",evidenceIDs:"",evidenceRationale:"",expiresAt:"",invalidationConditions:""});
const nodeMap=computed(()=>new Map((graph.value?.nodes??[]).map(n=>[n.kind+":"+n.id,n])));
const categories=["EXPECTED_BEHAVIOR","FALSE_POSITIVE","NOT_A_DEFECT","NOT_REPRODUCIBLE","ACCEPTED_RISK","INCONCLUSIVE","DUPLICATE"];
async function request<T>(path:string,init?:RequestInit):Promise<T>{
 const headers=new Headers(init?.headers);
 headers.set("Content-Type","application/json");
 const response=await fetch(path,{...init,headers,cache:"no-store"});
 const payload=await response.json().catch(()=>({}));
 if(!response.ok)throw new Error(payload?.error?.message??"Request failed ("+response.status+").");
 return payload as T;
}
async function load(){
 if(!props.projectId)return;
 loading.value=true;error.value="";
 try{
  const [knowledge,conflicts,review]=await Promise.all([
   request<{items:NegativeRecord[]}>(`/api/v1/projects/${props.projectId}/negative-knowledge?limit=100&offset=0`),
   request<Graph>(`/api/v1/projects/${props.projectId}/evidence-conflicts?limit=250`),
   request<ReconciliationReport>(`/api/v1/projects/${props.projectId}/reconciliation?limit=100`)
  ]);
  records.value=knowledge.items??[];
  graph.value=conflicts;
  reconciliation.value=review;
 }catch(e){error.value=e instanceof Error?e.message:"Knowledge governance data could not be loaded.";}
 finally{loading.value=false;}
}
function parseObject(raw:string):Record<string,unknown>{
 const value=JSON.parse(raw);
 if(value===null||Array.isArray(value)||typeof value!=="object")throw new Error("Scope and conditions must be JSON objects.");
 return value;
}
async function createRecord(){
 saving.value=true;error.value="";message.value="";
 try{
  const evidenceIDs=draft.evidenceIDs.split(/[\n,\s]+/).map(x=>x.trim()).filter(Boolean);
  if(!evidenceIDs.length)throw new Error("At least one ACTIVE evidence ID is required.");
  const expiry=draft.expiresAt?new Date(draft.expiresAt).toISOString():"";
  await request(`/api/v1/projects/${props.projectId}/negative-knowledge`,{
   method:"POST",body:JSON.stringify({
    category:draft.category,statement:draft.statement,scope:parseObject(draft.scope),conditions:parseObject(draft.conditions),
    owner:draft.owner,evidence_ids:evidenceIDs,evidence_rationale:draft.evidenceRationale,expires_at:expiry,
    invalidation_conditions:draft.invalidationConditions.split("\n").map(x=>x.trim()).filter(Boolean)
   })
  });
  Object.assign(draft,{statement:"",scope:"{}",conditions:"{}",owner:"",evidenceIDs:"",evidenceRationale:"",expiresAt:"",invalidationConditions:""});
  message.value="Negative knowledge recorded. It remains scoped to the supplied conditions and current evidence.";
  await load();
 }catch(e){error.value=e instanceof Error?e.message:"Negative knowledge could not be saved.";}
 finally{saving.value=false;}
}
async function invalidate(record:NegativeRecord){
 const reason=(invalidationReasons[record.id]??"").trim();
 if(!reason)return;
 try{
  await request(`/api/v1/projects/${props.projectId}/negative-knowledge/${record.id}/invalidate`,{
   method:"POST",body:JSON.stringify({reason})
  });
  invalidationReasons[record.id]="";
  message.value="An INVALIDATED event was appended; the original finding was not rewritten.";
  await load();
 }catch(e){error.value=e instanceof Error?e.message:"Invalidation event could not be recorded.";}
}
function nodeLabel(id:string){const node=nodeMap.value.get(id);return node?node.kind+": "+node.label:id;}
watch(()=>props.projectId,load);
onMounted(load);
</script>
<template>
 <section id="knowledge-governance" class="section-block knowledge-governance">
  <div class="section-heading"><div><span class="eyebrow">KNOWLEDGE GOVERNANCE / V1.9</span><h2>Negative knowledge & evidence conflicts</h2></div><button type="button" class="secondary-button" :disabled="loading" @click="load">{{loading?"Refreshing…":"Refresh"}}</button></div>
  <p v-if="error" class="message error" role="alert">{{error}}</p><p v-if="message" class="message success" role="status">{{message}}</p>
  <article class="panel">
   <h3>Record a scoped negative finding</h3>
   <form class="form-grid" @submit.prevent="createRecord">
    <div><label for="negative-category">Category</label><select id="negative-category" v-model="draft.category"><option v-for="item in categories" :key="item">{{item}}</option></select></div>
    <div><label for="negative-owner">Owner / originating team (optional)</label><input id="negative-owner" v-model="draft.owner" maxlength="160"/></div>
    <div class="full"><label for="negative-statement">What explanation or interpretation was ruled out?</label><textarea id="negative-statement" v-model="draft.statement" minlength="10" maxlength="4000" required rows="2" placeholder="This branch is not responsible for the observed invoice mismatch under the tested deployment and input conditions."/></div>
    <div><label for="negative-scope">Scope JSON object</label><textarea id="negative-scope" v-model="draft.scope" rows="3" required/></div>
    <div><label for="negative-conditions">Conditions JSON object</label><textarea id="negative-conditions" v-model="draft.conditions" rows="3" required/></div>
    <div class="full"><label for="negative-evidence">ACTIVE evidence IDs (one per line)</label><textarea id="negative-evidence" v-model="draft.evidenceIDs" required rows="2" placeholder="UUID from an existing log, trace or source evidence record"/></div>
    <div class="full"><label for="negative-evidence-rationale">Why does this evidence support ruling out the explanation?</label><textarea id="negative-evidence-rationale" v-model="draft.evidenceRationale" required minlength="10" maxlength="2000" rows="2" placeholder="Explain the exact observation and its relevance to the scope and conditions."/></div>
    <div><label for="negative-expiry">Optional expiry time</label><input id="negative-expiry" v-model="draft.expiresAt" type="datetime-local"/></div>
    <div><label for="negative-invalidation">Invalidation conditions (one per line)</label><textarea id="negative-invalidation" v-model="draft.invalidationConditions" rows="2" placeholder="The deployed commit changes the inspected code path."/></div>
    <div class="full actions"><button type="submit" :disabled="saving||!draft.statement.trim()||!draft.evidenceIDs.trim()">{{saving?"Recording…":"Record negative knowledge"}}</button><span class="muted">Requires at least one same-project ACTIVE evidence ID. A later evidence lifecycle change is shown as stale dependency.</span></div>
   </form>
  </article>
  <article class="panel">
   <div class="section-heading"><div><h3>Recorded negative findings · {{records.length}}</h3><span class="muted">Legacy rows without V1.9 event history are marked LEGACY_UNAUDITED.</span></div></div>
   <div v-for="record in records" :key="record.id" class="knowledge-record">
    <div class="knowledge-row"><strong>{{record.category}}</strong><span class="tag" :class="{enabled:record.status==='ACTIVE',warning:record.status==='EXPIRED'||record.status==='INVALIDATED'||record.status==='LEGACY_UNAUDITED'}">{{record.status}}</span><span class="tag" :class="{warning:record.dependency_status==='STALE_DEPENDENCIES'}">{{record.dependency_status}}</span></div>
    <p>{{record.statement}}</p>
    <div class="knowledge-meta"><span>Scope: <code>{{JSON.stringify(record.scope)}}</code></span><span>{{record.evidence?.length??0}} evidence link(s)</span><span v-if="record.expires_at">Expires {{new Date(record.expires_at).toLocaleString()}}</span></div>
    <div v-for="evidence in record.evidence" :key="evidence.evidence_id" class="knowledge-evidence"><code>{{evidence.evidence_id}}</code><span>{{evidence.evidence_type}} · {{evidence.lifecycle_status}} · {{evidence.freshness}}</span><small>{{evidence.rationale}}</small><small>{{(evidence.taint_labels??[]).join(", ")}}</small></div>
    <p v-if="record.invalidation_reason" class="knowledge-warning">Invalidation reason: {{record.invalidation_reason}}</p>
    <form v-if="record.status==='ACTIVE'" class="knowledge-invalidate" @submit.prevent="invalidate(record)">
     <input v-model="invalidationReasons[record.id]" minlength="10" maxlength="2000" required placeholder="Explain why this negative finding is no longer safe to reuse"/>
     <button type="submit" class="secondary-button" :disabled="!invalidationReasons[record.id]?.trim()">Append invalidation</button>
    </form>
   </div>
   <p v-if="!records.length&&!loading" class="muted empty-state">No negative knowledge records yet.</p>
  </article>
  <article class="panel">
   <div class="section-heading"><div><h3>Project evidence conflict graph · {{graph?.edges.length??0}} edge(s)</h3><span class="muted">Explicit contradictions only; freshness is evaluated at read time.</span></div><span v-if="graph?.truncated" class="tag warning">Truncated</span></div>
   <div v-if="graph?.edges.length" class="conflict-edges">
    <div v-for="edge in graph.edges" :key="edge.id" class="conflict-edge">
     <div class="knowledge-row"><span class="tag">{{edge.relation_type}}</span><span class="tag" :class="{warning:edge.status==='STALE_EVIDENCE'}">{{edge.status}}</span></div>
     <strong>{{nodeLabel(edge.source_node_id)}}</strong><span class="conflict-arrow">contradicted by</span><strong>{{nodeLabel(edge.target_node_id)}}</strong>
     <p v-if="edge.description">{{edge.description}}</p>
     <small v-if="nodeMap.get(edge.target_node_id)?.content_hash">Evidence hash: {{nodeMap.get(edge.target_node_id)?.content_hash}}</small>
     <small v-if="nodeMap.get(edge.target_node_id)?.taint_labels?.length">Taint: {{nodeMap.get(edge.target_node_id)?.taint_labels?.join(", ")}}</small>
    </div>
   </div>
   <p v-else class="muted empty-state">No explicit Claim / Hypothesis / Test contradiction edges or project Claim conflicts were recorded.</p>
   <details v-if="graph" class="graph-semantics"><summary>Graph interpretation limits</summary><ul><li v-for="(note,i) in graph.semantics" :key="i">{{note}}</li></ul></details>
  </article>
  <article class="panel reconciliation-panel">
   <div class="section-heading"><div><span class="eyebrow">KNOWLEDGE RECONCILIATION / V2.0</span><h3>Pending revalidation · {{reconciliation?.returned_count??0}}</h3><span class="muted">Derived from explicit evidence links and indexed source snapshots; no knowledge records are changed.</span></div><span v-if="reconciliation?.truncated" class="tag warning">Truncated</span></div>
   <div v-if="reconciliation?.items.length" class="conflict-edges">
    <div v-for="item in reconciliation.items" :key="item.subject_kind+':'+item.subject_id+':'+item.evidence_id" class="conflict-edge">
     <div class="knowledge-row"><span class="tag warning">{{item.reason_code}}</span><span class="tag">{{item.subject_kind}}</span><span class="tag">{{item.evidence_freshness}}</span></div>
     <strong>{{item.subject_label}}</strong>
     <p>{{item.recommended_action}}</p>
     <div class="knowledge-meta">
      <span>Assessment: {{item.subject_status}}</span><span>Relation: {{item.relation_type}}</span><span>Evidence: <code>{{item.evidence_id}}</code></span>
     </div>
     <div class="knowledge-meta" v-if="item.source_assessment!=='NOT_COMPARABLE'">
      <span>Source: {{item.source_assessment}}</span>
      <span v-if="item.original_commit_sha">Captured commit: <code>{{item.original_commit_sha}}</code></span>
      <span v-if="item.compared_commit_sha">Compared commit: <code>{{item.compared_commit_sha}}</code></span>
      <span v-if="item.source_path">Path: <code>{{item.source_path}}</code></span>
     </div>
     <div class="knowledge-meta" v-if="item.captured_content_hash||item.compared_content_hash">
      <span v-if="item.captured_content_hash">Captured hash: <code>{{item.captured_content_hash}}</code></span>
      <span v-if="item.compared_content_hash">Compared hash: <code>{{item.compared_content_hash}}</code></span>
     </div>
    </div>
   </div>
   <p v-else class="muted empty-state">No explicit dependency currently requires revalidation under the available lifecycle and indexed-source comparisons. This does not prove that every source is current.</p>
   <details v-if="reconciliation" class="graph-semantics"><summary>Reconciliation interpretation limits</summary><ul><li v-for="(note,i) in reconciliation.semantics" :key="i">{{note}}</li></ul></details>
  </article>
 </section>
</template>
<style scoped>
.knowledge-governance{display:grid;gap:13px}.reconciliation-panel{border-color:#42516a}.knowledge-governance .panel{margin:0}.knowledge-record{border-top:1px solid #263951;padding:13px 0;display:grid;gap:7px}.knowledge-row{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.knowledge-row strong{font-size:11px}.knowledge-record p,.conflict-edge p{font-size:11px;color:#aab9cc;line-height:1.6;margin:2px 0}.knowledge-meta{display:flex;gap:12px;flex-wrap:wrap;font-size:9px;color:#8294ad}.knowledge-meta code,.knowledge-evidence code{font:9px ui-monospace,monospace;color:#aab8ff;overflow-wrap:anywhere}.knowledge-evidence{display:flex;align-items:center;gap:9px;flex-wrap:wrap;padding:7px;background:#0b1726;border-radius:5px;font-size:9px;color:#8294ad}.knowledge-evidence small{font-size:9px}.knowledge-invalidate{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;margin-top:5px}.knowledge-warning{color:#f1c777!important}.conflict-edges{display:grid;gap:9px}.conflict-edge{display:grid;gap:6px;padding:11px;border:1px solid #293d57;border-radius:7px;background:#0b1726}.conflict-edge strong{font-size:10px;overflow-wrap:anywhere}.conflict-arrow{font-size:9px;color:#d1a65e;letter-spacing:.4px}.conflict-edge small{font-size:9px;color:#8294ad;overflow-wrap:anywhere}.graph-semantics{font-size:10px;color:#aab9cc;border-top:1px dashed #2b405b;padding-top:10px}.graph-semantics ul{line-height:1.6;padding-left:18px}@media(max-width:700px){.knowledge-invalidate{grid-template-columns:1fr}}
</style>