<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";

type Project = { id:string; key:string; name:string; description:string; status:string };
type Capabilities = { implemented:string[]; planned:string[]; note:string };
type LogEvent = { evidence_id:string; index:string; document_id:string; source:Record<string,unknown> };
const apiStatus=ref("Checking");
const capabilities=ref<Capabilities|null>(null);
const projects=ref<Project[]>([]);
const selectedProjectId=ref("");
const busy=reactive({project:false,investigation:false,logs:false});
const message=ref("");
const error=ref("");
const createdInvestigation=ref<{id:string;status:string}|null>(null);
const logEvents=ref<LogEvent[]>([]);
const canLog=computed(()=>capabilities.value?.implemented.includes("bounded_log_search_with_evidence_capture")??false);
const canInvestigate=computed(()=>capabilities.value?.implemented.includes("investigation_intake")??false);
const canProject=computed(()=>capabilities.value?.implemented.includes("project_registry_crud")??false);

function localInput(d:Date){const p=(n:number)=>String(n).padStart(2,"0");return `${d.getFullYear()}-${p(d.getMonth()+1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;}
const projectForm=reactive({key:"",name:"",description:""});
const issue=reactive({title:"",problem:"",requestID:"",traceID:"",businessID:"",service:"",environment:"",occurredAt:"",expected:"",actual:""});
const log=reactive({index:"",from:localInput(new Date(Date.now()-15*60*1000)),to:localInput(new Date()),requestID:"",traceID:"",businessID:"",service:"",limit:50});

async function request<T>(url:string,init?:RequestInit):Promise<T>{
 const res=await fetch(url,{...init,headers:{"Content-Type":"application/json",...(init?.headers??{})}});
 const body=await res.json().catch(()=>({}));
 if(!res.ok) throw new Error(body?.error?.message??`HTTP ${res.status}`);
 return body as T;
}
async function loadProjects(){
 const data=await request<{items:Project[]}>("/api/v1/projects?limit=100&offset=0");
 projects.value=data.items??[];
 if(!selectedProjectId.value&&projects.value.length)selectedProjectId.value=projects.value[0].id;
}
async function bootstrap(){
 try{
  const health=await fetch("/healthz");apiStatus.value=health.ok?"Online":"Unavailable";
  capabilities.value=await request<Capabilities>("/api/v1/capabilities");
  if(canProject.value)await loadProjects();
 }catch(e){apiStatus.value="Unavailable";error.value=e instanceof Error?e.message:"API unavailable";}
}
async function createProject(){
 busy.project=true;error.value="";message.value="";
 try{
  await request("/api/v1/projects",{method:"POST",body:JSON.stringify(projectForm)});
  Object.assign(projectForm,{key:"",name:"",description:""});await loadProjects();message.value="Project registered.";
 }catch(e){error.value=e instanceof Error?e.message:"Project creation failed.";}finally{busy.project=false;}
}
async function createInvestigation(){
 if(!selectedProjectId.value){error.value="Create or select a project first.";return;}
 busy.investigation=true;error.value="";message.value="";
 try{
  const result=await request<{id:string;status:string}>(`/api/v1/projects/${selectedProjectId.value}/investigations`,{
   method:"POST",body:JSON.stringify({
    title:issue.title,problem_statement:issue.problem,
    input_anchors:{request_id:issue.requestID,trace_id:issue.traceID,business_id:issue.businessID,
     service:issue.service,environment:issue.environment,
     occurred_at:issue.occurredAt?new Date(issue.occurredAt).toISOString():"",
     expected:issue.expected,actual:issue.actual}
   })
  });
  createdInvestigation.value=result;issue.title="";issue.problem="";
  message.value="Investigation intake created. Autonomous analysis has not started.";
 }catch(e){error.value=e instanceof Error?e.message:"Investigation creation failed.";}finally{busy.investigation=false;}
}
async function searchLogs(){
 if(!selectedProjectId.value){error.value="Create or select a project first.";return;}
 busy.logs=true;error.value="";message.value="";logEvents.value=[];
 try{
  const result=await request<{total:number;events:LogEvent[]}>("/api/v1/logs/search",{method:"POST",body:JSON.stringify({
   project_id:selectedProjectId.value,index:log.index,
   from:new Date(log.from).toISOString(),to:new Date(log.to).toISOString(),
   request_id:log.requestID,trace_id:log.traceID,business_id:log.businessID,
   service:log.service,limit:Number(log.limit)
  })});
  logEvents.value=result.events??[];message.value=`Matched ${result.total} event(s); ${logEvents.value.length} evidence snapshot(s) saved.`;
 }catch(e){error.value=e instanceof Error?e.message:"Log search failed.";}finally{busy.logs=false;}
}
onMounted(bootstrap);
</script>

<template>
<div class="shell">
 <aside class="sidebar">
  <div class="brand"><span class="brand-mark">T</span><div><strong>TraceRoot</strong><small>ENGINEERING INTELLIGENCE</small></div></div>
  <div class="workspace-label">WORKSPACE</div>
  <nav><a class="active" href="#overview">Overview</a><a href="#projects">Projects</a><a href="#investigations">Investigations</a><a href="#logs">Log Explorer</a></nav>
  <div class="sidebar-foot">Trust is a system property.<br/><span>Not a model confidence score.</span></div>
 </aside>
 <main class="content">
  <header id="overview" class="topbar">
   <div><span class="eyebrow">SYSTEM OVERVIEW</span><h1>Engineering knowledge, with evidence.</h1></div>
   <div class="status-pill"><span class="dot" :class="{online:apiStatus==='Online'}"></span>API {{apiStatus}}</div>
  </header>
  <section class="principle">
   <div class="principle-label">TRUST CHARTER / 001</div>
   <h2>Understanding determines what the product can do.<br/><span>Credibility maintenance determines how long it can survive.</span></h2>
   <p>TraceRoot is built to say “I don't know”, make incorrect conclusions cheap to overturn, and prevent its mistakes from becoming organizational facts.</p>
  </section>
  <div v-if="error" class="message error" role="alert">{{error}}</div>
  <div v-if="message" class="message success" role="status">{{message}}</div>

  <section id="projects" class="section-block">
   <div class="section-heading"><div><span class="eyebrow">SOURCE SCOPE</span><h2>Project workspace</h2></div><span class="muted">{{projects.length}} project(s)</span></div>
   <div class="workspace-grid">
    <article class="panel">
     <h3>Selected project</h3>
     <label for="project-select">Investigation target</label>
     <select id="project-select" v-model="selectedProjectId" :disabled="!projects.length">
      <option value="" disabled>Select a project</option>
      <option v-for="p in projects" :key="p.id" :value="p.id">{{p.name}} · {{p.key}}</option>
     </select>
     <p v-if="!projects.length" class="muted">No project yet. Register one to submit an investigation.</p>
     <p v-else class="project-id">{{selectedProjectId}}</p>
    </article>
    <article v-if="canProject" class="panel">
     <h3>Register project</h3>
     <form class="form-grid" @submit.prevent="createProject">
      <div><label for="project-key">Project key</label><input id="project-key" v-model="projectForm.key" required minlength="2" maxlength="63" pattern="[a-zA-Z0-9_-]+" placeholder="logistics-platform"/></div>
      <div><label for="project-name">Project name</label><input id="project-name" v-model="projectForm.name" required maxlength="160" placeholder="Logistics Platform"/></div>
      <div class="full"><label for="project-description">Description</label><textarea id="project-description" v-model="projectForm.description" rows="2" maxlength="4000"></textarea></div>
      <div class="full actions"><button type="submit" :disabled="busy.project">{{busy.project?"Saving…":"Create project"}}</button></div>
     </form>
    </article>
    <article v-else class="panel muted-panel"><h3>Project registry unavailable</h3><p>Check PostgreSQL readiness.</p></article>
   </div>
  </section>

  <section id="investigations" class="section-block">
   <div class="section-heading"><div><span class="eyebrow">HUMAN-TRIGGERED WORKFLOW</span><h2>Submit an investigation</h2></div><span class="tag" :class="{enabled:canInvestigate}">{{canInvestigate?"Enabled":"Unavailable"}}</span></div>
   <article v-if="canInvestigate" class="panel">
    <form class="form-grid" @submit.prevent="createInvestigation">
     <div class="full"><label for="issue-title">Title</label><input id="issue-title" v-model="issue.title" required maxlength="200" placeholder="Unexpected logistics owner update"/></div>
     <div class="full"><label for="issue-problem">What happened?</label><textarea id="issue-problem" v-model="issue.problem" required minlength="8" maxlength="12000" rows="3" placeholder="Describe expected vs actual behavior and the affected workflow."></textarea></div>
     <div><label for="req-id">Request ID</label><input id="req-id" v-model="issue.requestID" maxlength="256"/></div>
     <div><label for="trace-id">Trace ID</label><input id="trace-id" v-model="issue.traceID" maxlength="256"/></div>
     <div><label for="business-id">Business ID</label><input id="business-id" v-model="issue.businessID" maxlength="256" placeholder="order / invoice / shipment"/></div>
     <div><label for="issue-service">Service</label><input id="issue-service" v-model="issue.service" maxlength="256"/></div>
     <div><label for="environment">Environment</label><input id="environment" v-model="issue.environment" maxlength="256" placeholder="production / staging"/></div>
     <div><label for="occurred-at">Occurrence time</label><input id="occurred-at" v-model="issue.occurredAt" type="datetime-local"/></div>
     <div><label for="expected">Expected result</label><input id="expected" v-model="issue.expected" maxlength="4000"/></div>
     <div><label for="actual">Actual result</label><input id="actual" v-model="issue.actual" maxlength="4000"/></div>
     <div class="full actions"><button type="submit" :disabled="busy.investigation||!selectedProjectId">{{busy.investigation?"Creating…":"Create investigation record"}}</button><span class="muted">Creates an intake record only. It does not start autonomous analysis.</span></div>
    </form>
    <div v-if="createdInvestigation" class="result-strip"><span>Latest record</span><code>{{createdInvestigation.id}}</code><span class="tag">{{createdInvestigation.status}}</span></div>
   </article>
   <article v-else class="panel muted-panel"><p>Investigation intake is unavailable until the database is configured.</p></article>
  </section>

  <section id="logs" class="section-block">
   <div class="section-heading"><div><span class="eyebrow">READ-ONLY RUNTIME EVIDENCE</span><h2>Log Explorer</h2></div><span class="tag" :class="{enabled:canLog}">{{canLog?"ES enabled":"Not configured"}}</span></div>
   <article v-if="canLog" class="panel">
    <form class="form-grid" @submit.prevent="searchLogs">
     <div class="full"><label for="log-index">Allowlisted concrete index</label><input id="log-index" v-model="log.index" required maxlength="255" placeholder="app-logs-2026-12"/></div>
     <div><label for="log-from">From</label><input id="log-from" v-model="log.from" type="datetime-local" required/></div>
     <div><label for="log-to">To</label><input id="log-to" v-model="log.to" type="datetime-local" required/></div>
     <div><label for="log-req">Request ID</label><input id="log-req" v-model="log.requestID" maxlength="256"/></div>
     <div><label for="log-trace">Trace ID</label><input id="log-trace" v-model="log.traceID" maxlength="256"/></div>
     <div><label for="log-business">Business ID</label><input id="log-business" v-model="log.businessID" maxlength="256"/></div>
     <div><label for="log-service">Service</label><input id="log-service" v-model="log.service" maxlength="256"/></div>
     <div><label for="log-limit">Max results</label><input id="log-limit" v-model.number="log.limit" type="number" min="1" max="100"/></div>
     <div class="full actions"><button type="submit" :disabled="busy.logs||!selectedProjectId">{{busy.logs?"Searching…":"Search and capture evidence"}}</button><span class="muted">Maximum 7 days / 100 hits. Server-generated DSL only.</span></div>
    </form>
   </article>
   <article v-else class="panel muted-panel"><h3>Elasticsearch connector is not enabled</h3><p>Configure a base URL, explicit index allowlist and read-only account. No search runs until PostgreSQL evidence storage is also ready.</p></article>
   <div v-if="logEvents.length" class="event-list">
    <article v-for="event in logEvents" :key="event.evidence_id" class="event-card">
     <div class="event-head"><div><strong>{{event.source.message||event.source.msg||"Log event"}}</strong><small>{{event.index}} · {{event.document_id}}</small></div><span class="tag enabled">Evidence saved</span></div>
     <div class="evidence-id">Evidence ID: <code>{{event.evidence_id}}</code></div>
     <pre>{{JSON.stringify(event.source,null,2)}}</pre>
    </article>
   </div>
   <p v-else-if="canLog" class="muted empty-state">Search results and captured evidence will appear here.</p>
  </section>

  <section class="section-block">
   <div class="section-heading"><div><span class="eyebrow">RUNTIME DECLARATION</span><h2>Implemented capabilities</h2></div><span class="muted">Loaded from API</span></div>
   <div class="runtime-chips"><span v-for="item in capabilities?.implemented??[]" :key="item">{{item}}</span></div>
   <p class="muted planned">Planned: {{capabilities?.planned.join(" · ")||"Unavailable"}}</p>
  </section>
  <footer>TraceRoot AI · Foundation release · Unknown is a valid result.</footer>
 </main>
</div>
</template>
