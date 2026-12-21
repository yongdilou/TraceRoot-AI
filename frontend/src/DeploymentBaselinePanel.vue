<script setup lang="ts">
import { onMounted, reactive, ref, watch } from "vue";
type Repository={id:string;name:string;default_branch:string};
type Baseline={id:string;repository_id:string;repository_name:string;environment:string;deployment_id:string;commit_sha:string;source_kind:string;trust_status:string;evidence_id?:string;attestation_note:string;created_at:string;record_hash:string};
type Comparison={candidate_commit_sha:string;baseline:Baseline;baseline_to_candidate:string;candidate_to_baseline:string;version_relation:string;interpretation:string};
type ImpactFile={path:string;change_type:string;base_index_status:string;candidate_index_status:string;base_parse_status:string;candidate_parse_status:string;base_content_sha256?:string;candidate_content_sha256?:string;symbols_before:string[];symbols_after:string[]};
type ImpactItem={subject_kind:string;subject_id:string;subject_label:string;subject_status:string;relation_type:string;evidence_id:string;evidence_commit_sha?:string;evidence_content_hash:string;evidence_lifecycle_status:string;evidence_expires_at?:string;evidence_taint_labels:string[];source_path:string;match_basis:string;impact_status:string};
type ImpactGraphNode={symbol_key:string;kind:string;name:string;qualified_name:string;path:string;depth:number;role:string};
type ImpactGraphEdge={source_symbol_key:string;target_symbol_key:string;source_qualified_name:string;target_qualified_name:string;source_path:string;target_path:string;relation_type:string;line_number:number;depth:number};
type ImpactCallGraph={snapshot_side:string;commit_sha:string;snapshot_status:string;analysis_status:string;seed_count:number;node_count:number;edge_count:number;unresolved_call_edge_count:number;partial_changed_file_count:number;depth_limit:number;depth_limited:boolean;truncated:boolean;nodes:ImpactGraphNode[];edges:ImpactGraphEdge[]};
type ImpactReport={repository_name:string;environment:string;baseline_commit_sha:string;baseline_trust_status:string;candidate_commit_sha:string;ancestry_status:string;analysis_status:string;files:ImpactFile[];impacts:ImpactItem[];call_graphs:ImpactCallGraph[];changed_file_count:number;impact_count:number;graph_node_count:number;graph_edge_count:number;graph_truncated:boolean;truncated:boolean;semantics:string[]};
const props=defineProps<{projectId:string;canAnalyze?:boolean}>();
const repositories=ref<Repository[]>([]),records=ref<Baseline[]>([]);
const comparison=ref<Comparison|null>(null);
const impactReport=ref<ImpactReport|null>(null);
const loading=ref(false),saving=ref(false),comparing=ref(false),analyzing=ref(false),error=ref(""),message=ref("");
const draft=reactive({repositoryId:"",environment:"production",deploymentId:"",commitSHA:"",sourceKind:"MANUAL_DECLARATION",evidenceId:"",note:""});
const compareDraft=reactive({repositoryId:"",environment:"production",commitSHA:""});
async function request<T>(path:string,init?:RequestInit):Promise<T>{
 const headers=new Headers(init?.headers);headers.set("Content-Type","application/json");
 const response=await fetch(path,{...init,headers,cache:"no-store"});
 const body=await response.json().catch(()=>({}));
 if(!response.ok)throw new Error(body?.error?.message??"Request failed ("+response.status+").");
 return body as T;
}
async function load(){
 if(!props.projectId)return;loading.value=true;error.value="";
 try{
  const [repoPage,page]=await Promise.all([
   request<{items:Repository[]}>(`/api/v1/projects/${props.projectId}/repositories?limit=100&offset=0`),
   request<{items:Baseline[]}>(`/api/v1/projects/${props.projectId}/deployment-baselines?limit=100&offset=0`)
  ]);
  repositories.value=repoPage.items??[];records.value=page.items??[];
  if(!draft.repositoryId&&repositories.value.length)draft.repositoryId=repositories.value[0].id;
  if(!compareDraft.repositoryId&&repositories.value.length)compareDraft.repositoryId=repositories.value[0].id;
 }catch(e){error.value=e instanceof Error?e.message:"Deployment baseline registry could not be loaded.";}
 finally{loading.value=false;}
}
async function createBaseline(){
 saving.value=true;error.value="";message.value="";
 try{
  await request(`/api/v1/projects/${props.projectId}/deployment-baselines`,{method:"POST",body:JSON.stringify({
   repository_id:draft.repositoryId,environment:draft.environment,deployment_id:draft.deploymentId,
   commit_sha:draft.commitSHA,source_kind:draft.sourceKind,
   evidence_id:draft.sourceKind==="OTEL_REPORTED"?draft.evidenceId:"",attestation_note:draft.note
  })});
  message.value="Declaration appended. It remains unverified until authenticated attestation is implemented.";
  Object.assign(draft,{deploymentId:"",commitSHA:"",evidenceId:"",note:""});await load();
 }catch(e){error.value=e instanceof Error?e.message:"Deployment declaration could not be recorded.";}
 finally{saving.value=false;}
}
async function compareCommit(){
 comparing.value=true;error.value="";comparison.value=null;
 try{
  const q=new URLSearchParams({repository_id:compareDraft.repositoryId,environment:compareDraft.environment,commit_sha:compareDraft.commitSHA});
  comparison.value=await request<Comparison>(`/api/v1/projects/${props.projectId}/deployment-baselines/compare?${q.toString()}`);
 }catch(e){error.value=e instanceof Error?e.message:"Commit ancestry could not be compared.";}
 finally{comparing.value=false;}
}

async function analyzeImpact(){
 analyzing.value=true;error.value="";impactReport.value=null;
 try{
  const q=new URLSearchParams({repository_id:compareDraft.repositoryId,environment:compareDraft.environment,candidate_commit_sha:compareDraft.commitSHA});
  impactReport.value=await request<ImpactReport>(`/api/v1/projects/${props.projectId}/deployment-baselines/impact?${q.toString()}`);
 }catch(e){error.value=e instanceof Error?e.message:"Code change impact could not be analyzed.";}
 finally{analyzing.value=false;}
}
function formatTime(raw:string){return new Date(raw).toLocaleString();}
watch(()=>props.projectId,load);onMounted(load);
</script>
<template>
 <section class="section-block deployment-baselines">
  <div class="section-heading"><div><span class="eyebrow">DEPLOYMENT VERSION CONTROL / V2.3</span><h2>Environment deployment baselines</h2><p class="muted">Append-only deployment declarations, Git ancestry, direct evidence links and bounded reverse call-graph impact preview.</p></div><button type="button" class="secondary-button" :disabled="loading" @click="load">{{loading?"Refreshing…":"Refresh"}}</button></div>
  <p v-if="error" class="message error" role="alert">{{error}}</p><p v-if="message" class="message success" role="status">{{message}}</p>
  <article class="panel">
   <h3>Record a deployment version</h3>
   <form class="form-grid" @submit.prevent="createBaseline">
    <div><label for="baseline-repository">Repository</label><select id="baseline-repository" v-model="draft.repositoryId" required><option value="" disabled>Select repository</option><option v-for="repo in repositories" :key="repo.id" :value="repo.id">{{repo.name}} · {{repo.default_branch}}</option></select></div>
    <div><label for="baseline-environment">Environment</label><input id="baseline-environment" v-model="draft.environment" required maxlength="64" placeholder="production"/></div>
    <div><label for="baseline-deployment">Deployment ID</label><input id="baseline-deployment" v-model="draft.deploymentId" required maxlength="200" placeholder="deploy-2026-12-21-01"/></div>
    <div><label for="baseline-commit">Full commit SHA</label><input id="baseline-commit" v-model="draft.commitSHA" required minlength="40" maxlength="64" placeholder="40 or 64 hexadecimal characters"/></div>
    <div><label for="baseline-source">Source</label><select id="baseline-source" v-model="draft.sourceKind"><option value="MANUAL_DECLARATION">Manual declaration</option><option value="OTEL_REPORTED">OpenTelemetry reported metadata</option></select></div>
    <div v-if="draft.sourceKind==='OTEL_REPORTED'"><label for="baseline-evidence">OTEL_TRACE evidence UUID</label><input id="baseline-evidence" v-model="draft.evidenceId" required placeholder="Evidence ID containing this exact tuple"/></div>
    <div class="full"><label for="baseline-note">Origin and verification note</label><textarea id="baseline-note" v-model="draft.note" required minlength="10" maxlength="2000" rows="2" placeholder="Where did this SHA come from and what did you verify?"/></div>
    <div class="full actions"><button type="submit" :disabled="saving||!draft.repositoryId||!draft.commitSHA.trim()||!draft.note.trim()">{{saving?"Recording…":"Append declaration"}}</button><span class="muted">Manual = ANONYMOUS_DECLARATION. OTel = UNVERIFIED_TELEMETRY. Neither is authenticated proof.</span></div>
   </form>
  </article>
  <article class="panel">
   <h3>Compare a candidate commit with the latest declaration</h3>
   <form class="form-grid" @submit.prevent="compareCommit">
    <div><label for="compare-repository">Repository</label><select id="compare-repository" v-model="compareDraft.repositoryId" required><option v-for="repo in repositories" :key="repo.id" :value="repo.id">{{repo.name}}</option></select></div>
    <div><label for="compare-environment">Environment</label><input id="compare-environment" v-model="compareDraft.environment" required maxlength="64"/></div>
    <div class="full"><label for="compare-commit">Candidate full commit SHA</label><input id="compare-commit" v-model="compareDraft.commitSHA" required minlength="40" maxlength="64" placeholder="Commit SHA captured by evidence"/></div>
    <div class="full actions"><button type="submit" :disabled="comparing||!compareDraft.repositoryId||!compareDraft.commitSHA.trim()">{{comparing?"Checking…":"Check Git ancestry"}}</button><button type="button" class="secondary-button" :disabled="!props.canAnalyze||analyzing||!compareDraft.repositoryId||!compareDraft.commitSHA.trim()" @click="analyzeImpact">{{analyzing?"Analyzing…":"Analyze changed files, direct evidence and call graph"}}</button><span class="muted">Uses the local read-only mirror and exact indexed snapshots. No fetch, checkout or repository script runs.</span></div>
   </form>
   <div v-if="comparison" class="comparison-result">
    <div class="knowledge-row"><strong>{{comparison.version_relation}}</strong><span class="tag warning">{{comparison.baseline.trust_status}}</span></div>
    <p>{{comparison.interpretation}}</p>
    <div class="knowledge-meta"><span>Baseline: <code>{{comparison.baseline.commit_sha}}</code></span><span>Candidate: <code>{{comparison.candidate_commit_sha}}</code></span></div>
    <div class="knowledge-meta"><span>Baseline → candidate: {{comparison.baseline_to_candidate}}</span><span>Candidate → baseline: {{comparison.candidate_to_baseline}}</span></div>
   </div>
   <div v-if="impactReport" class="comparison-result impact-results">
    <div class="knowledge-row"><strong>Change impact · {{impactReport.analysis_status}}</strong><span class="tag warning">{{impactReport.baseline_trust_status}}</span><span class="tag">{{impactReport.changed_file_count}} changed file(s)</span><span class="tag">{{impactReport.impact_count}} direct link(s)</span><span class="tag">{{impactReport.graph_node_count}} graph node(s)</span><span class="tag">{{impactReport.graph_edge_count}} graph edge(s)</span><span v-if="impactReport.truncated" class="tag warning">Truncated</span></div>
    <p>Baseline <code>{{impactReport.baseline_commit_sha}}</code> → candidate <code>{{impactReport.candidate_commit_sha}}</code> · ancestry: {{impactReport.ancestry_status}}</p>
    <div v-for="file in impactReport.files" :key="file.path" class="baseline-record">
     <div class="knowledge-row"><strong>{{file.path}}</strong><span class="tag">{{file.change_type}}</span><span class="tag">Base index: {{file.base_index_status}}</span><span class="tag">Candidate index: {{file.candidate_index_status}}</span></div>
     <p v-if="file.symbols_before?.length">Before: <code>{{file.symbols_before.join(" · ")}}</code></p>
     <p v-if="file.symbols_after?.length">After: <code>{{file.symbols_after.join(" · ")}}</code></p>
     <small v-if="!file.symbols_before?.length&&!file.symbols_after?.length">No indexed symbols were available for this path.</small>
    </div>
    <div v-for="impact in impactReport.impacts" :key="impact.subject_kind+impact.subject_id+impact.evidence_id" class="baseline-record">
     <div class="knowledge-row"><strong>{{impact.subject_kind}} · {{impact.subject_label}}</strong><span class="tag warning">{{impact.impact_status}}</span><span class="tag">{{impact.subject_status}}</span></div>
     <p>{{impact.source_path}} · {{impact.relation_type}} · {{impact.match_basis}}</p>
     <div class="knowledge-meta"><span>Evidence: <code>{{impact.evidence_id}}</code></span><span>Evidence lifecycle: {{impact.evidence_lifecycle_status}}</span><span>Commit: <code>{{impact.evidence_commit_sha||"not recorded"}}</code></span></div>
     <small>Taint: {{impact.evidence_taint_labels?.join(", ")||"none recorded"}}</small>
    </div>
    <div v-for="graph in impactReport.call_graphs" :key="graph.snapshot_side" class="baseline-record call-graph">
     <div class="knowledge-row"><strong>{{graph.snapshot_side}} call graph · {{graph.analysis_status}}</strong><span class="tag">Seeds: {{graph.seed_count}}</span><span class="tag">{{graph.node_count}} node(s)</span><span class="tag">{{graph.edge_count}} edge(s)</span><span v-if="graph.truncated||graph.depth_limited" class="tag warning">Bound reached</span></div>
     <p>Commit <code>{{graph.commit_sha}}</code> · snapshot {{graph.snapshot_status}} · depth cap {{graph.depth_limit}} · snapshot-wide unresolved CALLS/SQL edges {{graph.unresolved_call_edge_count}} · changed-file index gaps {{graph.partial_changed_file_count}}</p>
     <div v-for="node in graph.nodes.filter(item=>item.role==='CHANGED_SYMBOL').slice(0,50)" :key="node.symbol_key" class="knowledge-meta"><span>Changed symbol: <code>{{node.qualified_name}}</code></span><span>{{node.path}}</span></div>
     <div v-for="edge in graph.edges.slice(0,100)" :key="edge.source_symbol_key+edge.target_symbol_key+edge.relation_type+edge.line_number" class="graph-edge">
      <strong>{{edge.source_qualified_name}}</strong> <span>→</span> <strong>{{edge.target_qualified_name}}</strong>
      <small>{{edge.relation_type}} · {{edge.source_path}}:{{edge.line_number}} · depth {{edge.depth}}</small>
     </div>
     <p v-if="!graph.edges.length" class="muted">No resolved caller edge was found in this snapshot. This is not proof that no runtime or unresolved dependency exists.</p>
     <small v-if="graph.edge_count>100" class="muted">Showing the first 100 returned graph edges in this panel.</small>
    </div>
    <p v-if="!impactReport.impacts.length" class="muted">No directly linked knowledge evidence matched the changed paths and baseline content. Call-graph reachability is shown separately and does not create indirect Claim/Hypothesis evidence links.</p>
    <details class="graph-semantics"><summary>Impact interpretation limits</summary><ul><li v-for="(note,i) in impactReport.semantics" :key="i">{{note}}</li></ul></details>
   </div>
  </article>
  <article class="panel">
   <div class="section-heading"><div><h3>Immutable declarations · {{records.length}}</h3><span class="muted">Newest first; corrections are new records.</span></div></div>
   <div v-for="record in records" :key="record.id" class="baseline-record">
    <div class="knowledge-row"><strong>{{record.repository_name}} / {{record.environment}}</strong><span class="tag">{{record.source_kind}}</span><span class="tag warning">{{record.trust_status}}</span></div>
    <div class="knowledge-meta"><span>Deployment: {{record.deployment_id}}</span><span>Created: {{formatTime(record.created_at)}}</span></div>
    <code class="commit-value">{{record.commit_sha}}</code><p>{{record.attestation_note}}</p>
    <small v-if="record.evidence_id">Telemetry evidence: <code>{{record.evidence_id}}</code></small><small>Record digest: <code>{{record.record_hash}}</code></small>
   </div>
   <p v-if="!records.length&&!loading" class="muted empty-state">No deployment declarations recorded yet.</p>
  </article>
 </section>
</template>
<style scoped>
.deployment-baselines{display:grid;gap:13px}.deployment-baselines .panel{margin:0}.baseline-record{border-top:1px solid #263951;padding:13px 0;display:grid;gap:7px}.baseline-record p,.comparison-result p{font-size:11px;color:#aab9cc;line-height:1.6;margin:2px 0}.baseline-record small{font-size:9px;color:#8294ad;overflow-wrap:anywhere}.baseline-record small code,.commit-value{font:10px ui-monospace,monospace;color:#aab8ff;overflow-wrap:anywhere}.knowledge-row{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.knowledge-meta{display:flex;gap:12px;flex-wrap:wrap;font-size:9px;color:#8294ad}.knowledge-meta code{font:9px ui-monospace,monospace;color:#aab8ff;overflow-wrap:anywhere}.comparison-result{margin-top:14px;padding:12px;border:1px solid #354a65;border-radius:6px;background:#0b1726}.commit-value{display:block}.graph-edge{display:grid;gap:3px;border-left:2px solid #415574;padding:6px 9px;margin:5px 0;font-size:10px;color:#c4d0df}.graph-edge small{font-size:9px;color:#8294ad}
</style>