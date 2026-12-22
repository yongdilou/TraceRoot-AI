<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef, watch } from "vue";
import type { User } from "oidc-client-ts";
import {
  clearOidcUser, completeOidcSignIn, getOidcUser, getPostSigninReturnTo,
  isOidcCallback, oidcConfigured, startOidcSignIn, startOidcSignOut,
} from "./auth";
import InvestigationDossier from "./InvestigationDossier.vue";
import KnowledgeGovernancePanel from "./KnowledgeGovernancePanel.vue";
import DeploymentBaselinePanel from "./DeploymentBaselinePanel.vue";
import GoldenCaseAssessmentPanel from "./GoldenCaseAssessmentPanel.vue";

type Project = { id:string; key:string; name:string; description:string; status:string };
type ProjectMember = { project_id:string; subject:string; role:string; status:string; created_by_subject:string; created_at:string; updated_at:string };
type Repository = { id:string; project_id:string; name:string; remote_url:string; default_branch:string; access_mode:string };
type CodeFile = { evidence_id:string; repository_id:string; commit_sha:string; path:string; blob_sha:string; content_sha256:string; size_bytes:number; redacted:boolean; content:string };
type CodeIndexResult = { snapshot_id:string; repository_id:string; commit_sha:string; tree_sha:string; parser_version:string; type_checked_packages:number; status:string; files_found:number; files_indexed:number; symbols:number; edges:number; truncated:boolean; warnings:string[] };
type CodeSymbol = { id:string; symbol_key:string; kind:string; name:string; qualified_name:string; path:string; language:string; line_start:number; line_end:number; signature:string };
type CodeEdge = { id:string; relation_type:string; source_name:string; source_qualified_name:string; source_path:string; target_name:string; target_qualified_name:string; target_path:string; target_ref:string; resolution_status:string; line_number:number };
type CodePage<T> = { items:T[]; total:number; limit:number; offset:number };
type CallChain = { root:{symbol_key:string;name:string;qualified_name:string;path:string}; nodes:CodeSymbol[]; edges:CodeEdge[]; max_depth:number; max_nodes:number; truncated:boolean };
type Capabilities = { implemented:string[]; planned:string[]; note:string };
type LogEvent = { evidence_id:string; index:string; document_id:string; source:Record<string,unknown> };
type RuntimeSpan = { evidence_id:string; trace_id:string; span_id:string; parent_span_id:string; service_name:string; service_namespace:string; service_version:string; deployment_id:string; environment:string; commit_sha:string; name:string; kind:number; status_code:number; start_time:string; end_time:string; duration_ns:number; attributes:Record<string,string>; snapshot_id:string; snapshot_match_status:string; symbol_key:string; symbol_kind:string; symbol_match_status:string };
type RuntimeSpanPage = { items:RuntimeSpan[]; count:number };
type InvestigationEvent = { id:string; investigation_id:string; sequence_no:number; event_type:string; actor_type:string; actor_id:string; occurred_at:string; request_id?:string; correlation_id?:string; payload:Record<string,unknown>; previous_event_hash?:string; event_hash:string };
type InvestigationEventPage = { items:InvestigationEvent[]; after:number; next_after?:number; has_more:boolean };
type Hypothesis = { id:string; investigation_id:string; project_id:string; statement:string; status:string; expected_if_true:string; expected_if_false:string; falsification_conditions:string[]; alternative_explanations:string[] };
type HypothesisTestEvidence = { test_id:string; evidence_id:string; relation_type:string; rationale:string; evidence_type:string; content_hash:string; lifecycle_status:string; taint_labels:string[]; created_at:string };
type HypothesisTest = { id:string; hypothesis_id:string; project_id:string; test_key:string; test_kind:string; proposition:string; expected_if_true:string; expected_if_false:string; result_status:string; method:Record<string,unknown>; result_note?:string; performed_by_type:string; performed_at?:string; created_at:string; evidence:HypothesisTestEvidence[]; evidence_truncated:boolean };
const authLoaded=ref(false);
const authBusy=ref(false);
const authError=ref("");
const authUser=shallowRef<User|null>(null);
const projectMembers=ref<ProjectMember[]>([]);
const memberListLoaded=ref(false);
const memberListLoading=ref(false);
const memberAccessError=ref("");
const memberRoleDrafts=reactive<Record<string,string>>({});
const memberDraft=reactive({subject:"",role:"VIEWER"});
const currentProjectRole=computed(()=>{
 if(!memberListLoaded.value)return "";
 return projectMembers.value.find(item=>item.subject===authUser.value?.profile.sub&&item.status==="ACTIVE")?.role??"SYSTEM_ADMIN";
});
const canManageProjectMembers=computed(()=>memberListLoaded.value&&["OWNER","ADMIN","SYSTEM_ADMIN"].includes(currentProjectRole.value));
const memberRoleOptions=computed(()=>currentProjectRole.value==="ADMIN"
 ? ["INVESTIGATOR","VIEWER","INGESTOR"]
 : ["OWNER","ADMIN","INVESTIGATOR","VIEWER","INGESTOR"]);
const apiStatus=ref("Checking");
const capabilities=ref<Capabilities|null>(null);
const projects=ref<Project[]>([]);
const selectedProjectId=ref("");
const busy=reactive({project:false,repository:false,code:false,index:false,graph:false,chain:false,investigation:false,events:false,hypotheses:false,tests:false,testCreate:false,testResult:false,testEvidence:false,logs:false,runtime:false});
const message=ref("");
const error=ref("");
const createdInvestigation=ref<{id:string;status:string}|null>(null);
const investigationEvents=ref<InvestigationEvent[]>([]);
const eventNextAfter=ref(0);
const eventHasMore=ref(false);
const investigationHypotheses=ref<Hypothesis[]>([]);
const selectedHypothesisId=ref("");
const hypothesisTests=ref<HypothesisTest[]>([]);
const selectedHypothesisTestId=ref("");
const hypothesisDraft=reactive({statement:"",expectedIfTrue:"",expectedIfFalse:""});
const hypothesisTestDraft=reactive({testKey:"",testKind:"STATIC_ANALYSIS",proposition:"",expectedIfTrue:"",expectedIfFalse:""});
const testResultDraft=reactive({status:"PASS",note:""});
const testEvidenceDraft=reactive({evidenceId:"",relationType:"OBSERVED_DURING",rationale:""});
const selectedHypothesisTest=computed(()=>hypothesisTests.value.find(item=>item.id===selectedHypothesisTestId.value)??null);
const logEvents=ref<LogEvent[]>([]);
const runtimeSpans=ref<RuntimeSpan[]>([]);
const runtimeFilter=reactive({traceID:"",serviceName:"",limit:100});
type RuntimeTimelineRow = { key:string; span:RuntimeSpan; depth:number; orphaned:boolean; leftPct:number; widthPct:number; groupStart:boolean };
const runtimeTimelineRows = computed<RuntimeTimelineRow[]>(()=>{
 const groups=new Map<string,RuntimeSpan[]>();
 for(const span of runtimeSpans.value){
  const items=groups.get(span.trace_id)??[];
  items.push(span);groups.set(span.trace_id,items);
 }
 const orderedGroups=[...groups.entries()].sort((a,b)=>{
  const aStart=Math.min(...a[1].map(item=>Date.parse(item.start_time)||0));
  const bStart=Math.min(...b[1].map(item=>Date.parse(item.start_time)||0));
  return aStart-bStart;
 });
 const rows:RuntimeTimelineRow[]=[];
 for(const [,spans] of orderedGroups){
  const groupStartIndex=rows.length;
  const sorted=[...spans].sort((a,b)=>Date.parse(a.start_time)-Date.parse(b.start_time));
  const spanKeys=new Map<RuntimeSpan,string>();
  const byID=new Map<string,RuntimeSpan[]>();
  for(const span of sorted){
   spanKeys.set(span,span.evidence_id+":"+span.span_id);
   const sameID=byID.get(span.span_id)??[];sameID.push(span);byID.set(span.span_id,sameID);
  }
  const children=new Map<string,RuntimeSpan[]>();
  const roots:{span:RuntimeSpan;orphaned:boolean}[]=[];
  for(const span of sorted){
   const parentID=span.parent_span_id;
   if(!parentID){roots.push({span,orphaned:false});continue;}
   const parents=byID.get(parentID)??[];
   if(parents.length===1&&parents[0]!==span){
    const parentKey=spanKeys.get(parents[0])!;
    const nested=children.get(parentKey)??[];nested.push(span);children.set(parentKey,nested);
   }else{
    roots.push({span,orphaned:true});
   }
  }
  for(const nested of children.values())nested.sort((a,b)=>Date.parse(a.start_time)-Date.parse(b.start_time));
  roots.sort((a,b)=>Date.parse(a.span.start_time)-Date.parse(b.span.start_time));
  const startMs=Math.min(...sorted.map(item=>Date.parse(item.start_time)||0));
  const endMs=Math.max(...sorted.map(item=>Date.parse(item.end_time)||startMs));
  const wallMs=Math.max(1,endMs-startMs);
  const visited=new Set<string>();
  const append=(span:RuntimeSpan,depth:number,orphaned:boolean)=>{
   const key=spanKeys.get(span)!;
   if(visited.has(key))return;
   visited.add(key);
   const spanStart=Date.parse(span.start_time)||startMs;
   const offset=Math.max(0,Math.min(100,((spanStart-startMs)/wallMs)*100));
   const durationMs=Math.max(0,span.duration_ns/1000000);
   const width=Math.max(0,Math.min(100-offset,Math.max(0.7,(durationMs/wallMs)*100)));
   rows.push({key,span,depth,orphaned,leftPct:offset,widthPct:width,groupStart:rows.length===groupStartIndex});
   for(const child of children.get(key)??[])append(child,depth+1,false);
  };
  for(const root of roots)append(root.span,0,root.orphaned);
  // A cycle or ambiguous parent is kept visible as a detached root, never recursed indefinitely.
  for(const span of sorted)if(!visited.has(spanKeys.get(span)!))append(span,0,true);
 }
 return rows;
});
const canRuntimeTrace=computed(()=>capabilities.value?.implemented.includes("otlp_http_json_trace_ingest")??false);
const canLog=computed(()=>capabilities.value?.implemented.includes("bounded_log_search_with_evidence_capture")??false);
const canInvestigate=computed(()=>capabilities.value?.implemented.includes("investigation_intake")??false);
const canInvestigationEvents=computed(()=>capabilities.value?.implemented.includes("investigation_event_timeline")??false);
const canHypothesisTests=computed(()=>capabilities.value?.implemented.includes("hypothesis_test_lifecycle")??false);
const canDossier=computed(()=>capabilities.value?.implemented.includes("investigation_evidence_dossier_read")??false);
const canGoldenCaseAssessments=computed(()=>capabilities.value?.implemented.includes("append_only_golden_case_check_assessments")??false);
const canGoldenCaseSnapshots=computed(()=>capabilities.value?.implemented.includes("immutable_golden_case_evaluation_snapshots")??false);
const canGoldenCaseReevaluations=computed(()=>capabilities.value?.implemented.includes("version_pinned_historical_golden_case_reevaluation")??false);
const canNegativeKnowledge=computed(()=>capabilities.value?.implemented.includes("negative_knowledge_registry")??false);
const canEvidenceGraph=computed(()=>capabilities.value?.implemented.includes("evidence_conflict_graph_read")??false);
const canProject=computed(()=>capabilities.value?.implemented.includes("project_registry_crud")??false);
const canRepository=computed(()=>capabilities.value?.implemented.includes("repository_registry_crud")??false);
const canCodeRead=computed(()=>capabilities.value?.implemented.includes("commit_pinned_code_read_with_evidence_capture")??false);
const canCodeIndex=computed(()=>capabilities.value?.implemented.includes("commit_scoped_structural_code_indexing")??false);
const repositories=ref<Repository[]>([]);
const selectedRepositoryId=ref("");
const codeFile=ref<CodeFile|null>(null);
const codeIndexResult=ref<CodeIndexResult|null>(null);
const codeSymbols=ref<CodeSymbol[]>([]);
const codeEdges=ref<CodeEdge[]>([]);
const callChain=ref<CallChain|null>(null);
const symbolFilter=reactive({query:"",kind:""});
const edgeRelation=ref("");

function localInput(d:Date){const p=(n:number)=>String(n).padStart(2,"0");return `${d.getFullYear()}-${p(d.getMonth()+1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;}
const projectForm=reactive({key:"",name:"",description:""});
const repositoryForm=reactive({name:"",remoteURL:"",defaultBranch:"main"});
const issue=reactive({title:"",problem:"",requestID:"",traceID:"",businessID:"",service:"",environment:"",occurredAt:"",expected:"",actual:""});
const log=reactive({index:"",from:localInput(new Date(Date.now()-15*60*1000)),to:localInput(new Date()),requestID:"",traceID:"",businessID:"",service:"",commitSHA:"",deploymentID:"",environment:"",limit:50});
const codeRequest=reactive({commitSHA:"",path:""});

watch(selectedProjectId, async (value, previous) => {
 if(value===previous) return;
 repositories.value=[];
 selectedRepositoryId.value="";
 codeFile.value=null;
 codeIndexResult.value=null;
 codeSymbols.value=[];
 codeEdges.value=[];
 callChain.value=null;
 logEvents.value=[];
 runtimeSpans.value=[];
 createdInvestigation.value=null;
 investigationEvents.value=[];eventNextAfter.value=0;eventHasMore.value=false;
 investigationHypotheses.value=[];selectedHypothesisId.value="";hypothesisTests.value=[];selectedHypothesisTestId.value="";
 if(value && canRepository.value) await loadRepositories();
 if(value) await loadProjectMembers();
});

watch(selectedRepositoryId, (value, previous) => {
 if(value!==previous){
  codeFile.value=null;
  codeIndexResult.value=null;
  codeSymbols.value=[];
  codeEdges.value=[];
  callChain.value=null;
 }
});

const rawApiBaseURL=(import.meta.env.VITE_API_BASE_URL??"").trim();
const parsedApiBaseURL=rawApiBaseURL?new URL(rawApiBaseURL,window.location.origin):null;
if(parsedApiBaseURL&&(parsedApiBaseURL.username||parsedApiBaseURL.password||parsedApiBaseURL.search||parsedApiBaseURL.hash)){
 throw new Error("VITE_API_BASE_URL must not contain credentials, query parameters, or a fragment.");
}
const apiBaseURL=rawApiBaseURL.replace(/\/+$/,"");
function isLoopbackHost(hostname:string){return ["localhost","127.0.0.1","::1","[::1]"].includes(hostname);}
function apiURL(path:string){
 const target=new URL(apiBaseURL+path,window.location.origin);
 const localDevelopment=target.protocol==="http:"&&window.location.protocol==="http:"
  &&isLoopbackHost(target.hostname)&&isLoopbackHost(window.location.hostname);
 if(target.protocol!=="https:"&&!localDevelopment){
  throw new Error("Bearer-token API requests require HTTPS. HTTP is allowed only between loopback hosts in local development.");
 }
 if(target.username||target.password)throw new Error("API URL credentials are not permitted.");
 return target.toString();
}

async function request<T>(url:string,init?:RequestInit):Promise<T>{
 const user=authUser.value??await getOidcUser();
 if(!user||user.expired||!user.access_token){
  authUser.value=null;
  await clearOidcUser();
  throw new Error("Your sign-in session is missing or expired. Sign in again.");
 }
 const headers=new Headers(init?.headers??{});
 headers.set("Content-Type","application/json");
 headers.set("Authorization","Bearer "+user.access_token);
 const res=await fetch(apiURL(url),{
  ...init,headers,credentials:"omit",redirect:"error",cache:"no-store"
 });
 const body=res.status===204?{}:await res.json().catch(()=>({}));
 if(res.status===401){
  authUser.value=null;
  await clearOidcUser();
  authError.value="The API rejected this access token. Sign in again or verify the identity-provider audience.";
 }
 if(!res.ok) throw new Error(body?.error?.message??"HTTP "+res.status);
 return body as T;
}
async function loadProjects(){
 const data=await request<{items:Project[]}>("/api/v1/projects?limit=100&offset=0");
 projects.value=data.items??[];
 if(!selectedProjectId.value&&projects.value.length)selectedProjectId.value=projects.value[0].id;
}

async function loadProjectMembers(){
 projectMembers.value=[];
 memberListLoaded.value=false;
 memberAccessError.value="";
 if(!selectedProjectId.value)return;
 memberListLoading.value=true;
 try{
  const data=await request<{items:ProjectMember[]}>("/api/v1/projects/"+selectedProjectId.value+"/members");
  projectMembers.value=data.items??[];
  for(const key of Object.keys(memberRoleDrafts))delete memberRoleDrafts[key];
  for(const item of projectMembers.value)memberRoleDrafts[item.subject]=item.role;
  memberListLoaded.value=true;
  // This endpoint itself requires OWNER/ADMIN or SYSTEM_ADMIN. A successful response
  // with no self-membership therefore represents the configured global administrator.
  const self=projectMembers.value.find(item=>item.subject===authUser.value?.profile.sub&&item.status==="ACTIVE");
  if(self&&self.role==="ADMIN"&&!memberRoleOptions.value.includes(memberDraft.role))memberDraft.role=memberRoleOptions.value[0];
 }catch(e){
  memberAccessError.value=e instanceof Error?e.message:"The project member list is not available to this identity.";
 }finally{memberListLoading.value=false;}
}

function canEditMember(item:ProjectMember):boolean{
 if(!canManageProjectMembers.value||item.subject===authUser.value?.profile.sub)return false;
 if(currentProjectRole.value==="ADMIN"&&(item.role==="OWNER"||item.role==="ADMIN"))return false;
 return true;
}

async function addProjectMember(){
 const subject=memberDraft.subject.trim();
 if(!selectedProjectId.value||!subject)return;
 if(subject===authUser.value?.profile.sub){memberAccessError.value="You cannot add or change your own membership through this form.";return;}
 memberListLoading.value=true;memberAccessError.value="";
 try{
  await request("/api/v1/projects/"+selectedProjectId.value+"/members/"+encodeURIComponent(subject),{
   method:"PUT",body:JSON.stringify({role:memberDraft.role})
  });
  memberDraft.subject="";
  await loadProjectMembers();
  message.value="Project membership saved and audited.";
 }catch(e){memberAccessError.value=e instanceof Error?e.message:"The membership update was rejected.";}
 finally{memberListLoading.value=false;}
}

async function saveProjectMember(item:ProjectMember){
 if(!canEditMember(item))return;
 const role=memberRoleDrafts[item.subject]??item.role;
 memberListLoading.value=true;memberAccessError.value="";
 try{
  await request("/api/v1/projects/"+selectedProjectId.value+"/members/"+encodeURIComponent(item.subject),{
   method:"PUT",body:JSON.stringify({role})
  });
  await loadProjectMembers();
  message.value="Membership role updated and audited.";
 }catch(e){memberAccessError.value=e instanceof Error?e.message:"The membership role change was rejected.";}
 finally{memberListLoading.value=false;}
}

async function revokeProjectMember(item:ProjectMember){
 if(!canEditMember(item)||!window.confirm("Revoke project access for "+item.subject+"?"))return;
 memberListLoading.value=true;memberAccessError.value="";
 try{
  await request<void>("/api/v1/projects/"+selectedProjectId.value+"/members/"+encodeURIComponent(item.subject),{method:"DELETE"});
  await loadProjectMembers();
  message.value="Project membership revoked and audited.";
 }catch(e){memberAccessError.value=e instanceof Error?e.message:"The membership revocation was rejected.";}
 finally{memberListLoading.value=false;}
}
async function loadRepositories(){
 if(!selectedProjectId.value){repositories.value=[];selectedRepositoryId.value="";return;}
 try{
  const data=await request<{items:Repository[]}>(`/api/v1/projects/${selectedProjectId.value}/repositories?limit=100&offset=0`);
  repositories.value=data.items??[];
  if(!repositories.value.some(item=>item.id===selectedRepositoryId.value))selectedRepositoryId.value=repositories.value[0]?.id??"";
 }catch(e){error.value=e instanceof Error?e.message:"Repository list could not be loaded.";}
}
async function bootstrap(){
 try{
  const health=await fetch(apiURL("/healthz"));apiStatus.value=health.ok?"Online":"Unavailable";
 }catch{apiStatus.value="Unavailable";}
 if(!oidcConfigured){authLoaded.value=true;return;}
 try{
  let user:User|null=null;
  if(isOidcCallback()){
   user=await completeOidcSignIn();
   const destination=getPostSigninReturnTo(user);
   window.history.replaceState({},document.title,destination);
  }else{
   user=await getOidcUser();
  }
  if(user?.expired){await clearOidcUser();user=null;}
  authUser.value=user;
 }catch(e){
  authError.value=e instanceof Error?e.message:"OIDC sign-in could not be completed.";
  authUser.value=null;
  await clearOidcUser();
 }
 authLoaded.value=true;
 if(!authUser.value)return;
 try{
  capabilities.value=await request<Capabilities>("/api/v1/capabilities");
  if(canProject.value)await loadProjects();
 }catch(e){
  apiStatus.value="Unavailable";
  error.value=e instanceof Error?e.message:"The authenticated API could not be loaded.";
 }
}

async function signIn(){
 authBusy.value=true;authError.value="";
 try{await startOidcSignIn();}
 catch(e){authError.value=e instanceof Error?e.message:"Unable to start the OIDC login flow.";}
 finally{authBusy.value=false;}
}

async function signOut(){
 authBusy.value=true;authError.value="";
 try{await startOidcSignOut();}
 catch(e){
  authError.value=e instanceof Error?e.message:"The identity-provider logout could not be completed.";
  await clearOidcUser();authUser.value=null;
 }
 finally{authBusy.value=false;}
}
async function createProject(){
 busy.project=true;error.value="";message.value="";
 try{
  await request("/api/v1/projects",{method:"POST",body:JSON.stringify(projectForm)});
  Object.assign(projectForm,{key:"",name:"",description:""});await loadProjects();message.value="Project registered.";
 }catch(e){error.value=e instanceof Error?e.message:"Project creation failed.";}finally{busy.project=false;}
}
async function createRepository(){
 if(!selectedProjectId.value){error.value="Create or select a project first.";return;}
 busy.repository=true;error.value="";message.value="";
 try{
  const created=await request<Repository>(`/api/v1/projects/${selectedProjectId.value}/repositories`,{method:"POST",body:JSON.stringify({name:repositoryForm.name,remote_url:repositoryForm.remoteURL,default_branch:repositoryForm.defaultBranch})});
  Object.assign(repositoryForm,{name:"",remoteURL:"",defaultBranch:"main"});
  await loadRepositories();selectedRepositoryId.value=created.id;message.value="Repository registered. No clone or fetch was performed.";
 }catch(e){error.value=e instanceof Error?e.message:"Repository registration failed.";}finally{busy.repository=false;}
}
async function readCodeFile(){
 if(!selectedRepositoryId.value){error.value="Register or select a repository first.";return;}
 busy.code=true;error.value="";message.value="";codeFile.value=null;
 try{
  const query=new URLSearchParams({commit_sha:codeRequest.commitSHA,path:codeRequest.path});
  codeFile.value=await request<CodeFile>(`/api/v1/repositories/${selectedRepositoryId.value}/files?${query.toString()}`);
  message.value=`Code evidence captured: ${codeFile.value.evidence_id}`;
 }catch(e){error.value=e instanceof Error?e.message:"Pinned code read failed.";}finally{busy.code=false;}
}
async function loadCodeGraph(){
 if(!selectedRepositoryId.value||!codeRequest.commitSHA){error.value="Select a repository and enter a full commit SHA.";return;}
 busy.graph=true;error.value="";
 try{
  const symbolsQuery=new URLSearchParams({commit_sha:codeRequest.commitSHA,limit:"50",q:symbolFilter.query,kind:symbolFilter.kind});
  const edgesQuery=new URLSearchParams({commit_sha:codeRequest.commitSHA,limit:"50",relation_type:edgeRelation.value});
  const [symbols,edges]=await Promise.all([
   request<CodePage<CodeSymbol>>(`/api/v1/repositories/${selectedRepositoryId.value}/symbols?${symbolsQuery.toString()}`),
   request<CodePage<CodeEdge>>(`/api/v1/repositories/${selectedRepositoryId.value}/edges?${edgesQuery.toString()}`),
  ]);
  codeSymbols.value=symbols.items??[];codeEdges.value=edges.items??[];
 }catch(e){error.value=e instanceof Error?e.message:"Code graph query failed.";}finally{busy.graph=false;}
}
async function traceCallChain(symbolKey:string){
 if(!selectedRepositoryId.value||!codeRequest.commitSHA){error.value="Select a repository and enter a full commit SHA.";return;}
 busy.chain=true;error.value="";callChain.value=null;
 try{
  const query=new URLSearchParams({commit_sha:codeRequest.commitSHA,symbol_key:symbolKey,max_depth:"6",max_nodes:"100"});
  callChain.value=await request<CallChain>("/api/v1/repositories/"+selectedRepositoryId.value+"/call-chain?"+query.toString());
  message.value="Call chain traced: "+callChain.value.nodes.length+" nodes, "+callChain.value.edges.length+" resolved relations."+(callChain.value.truncated?" Result was truncated by a safety bound.":"");
 }catch(e){error.value=e instanceof Error?e.message:"Call-chain analysis failed.";}finally{busy.chain=false;}
}
async function indexSourceTree(){
 if(!selectedRepositoryId.value){error.value="Register or select a repository first.";return;}
 if(!codeRequest.commitSHA){error.value="Enter a full commit SHA first.";return;}
 busy.index=true;error.value="";message.value="";codeIndexResult.value=null;
 try{
  codeIndexResult.value=await request<CodeIndexResult>(`/api/v1/repositories/${selectedRepositoryId.value}/index`,{method:"POST",body:JSON.stringify({commit_sha:codeRequest.commitSHA,max_files:100})});
  message.value=`Structural index ${codeIndexResult.value.status.toLowerCase()}: ${codeIndexResult.value.files_indexed} files, ${codeIndexResult.value.symbols} symbols, ${codeIndexResult.value.edges} relations.`;
  await loadCodeGraph();
 }catch(e){error.value=e instanceof Error?e.message:"Source indexing failed.";}finally{busy.index=false;}
}
async function loadInvestigationEvents(reset=true){
 if(!createdInvestigation.value||!canInvestigationEvents.value)return;
 busy.events=true;error.value="";
 try{
  const after=reset?0:eventNextAfter.value;
  const query=new URLSearchParams({after:String(after),limit:"50"});
  const page=await request<InvestigationEventPage>(`/api/v1/investigations/${createdInvestigation.value.id}/events?${query.toString()}`);
  investigationEvents.value=reset?(page.items??[]):[...investigationEvents.value,...(page.items??[])];
  eventNextAfter.value=page.next_after??after;
  eventHasMore.value=page.has_more;
 }catch(e){error.value=e instanceof Error?e.message:"Investigation event timeline could not be loaded.";}finally{busy.events=false;}
}
async function loadHypotheses(){
 if(!createdInvestigation.value||!canHypothesisTests.value)return;
 busy.hypotheses=true;error.value="";
 try{
  const url="/api/v1/investigations/"+createdInvestigation.value.id+"/hypotheses";
  const data=await request<{items:Hypothesis[]}>(url);
  investigationHypotheses.value=data.items??[];
  if(!investigationHypotheses.value.some(item=>item.id===selectedHypothesisId.value)){
   selectedHypothesisId.value=investigationHypotheses.value[0]?.id??"";
  }
  if(selectedHypothesisId.value)await loadHypothesisTests();
  else{hypothesisTests.value=[];selectedHypothesisTestId.value="";}
 }catch(e){error.value=e instanceof Error?e.message:"Hypotheses could not be loaded.";}
 finally{busy.hypotheses=false;}
}
async function createHypothesis(){
 if(!createdInvestigation.value)return;
 busy.hypotheses=true;error.value="";message.value="";
 try{
  const url="/api/v1/investigations/"+createdInvestigation.value.id+"/hypotheses";
  const created=await request<Hypothesis>(url,{
   method:"POST",body:JSON.stringify({
    statement:hypothesisDraft.statement,
    expected_if_true:hypothesisDraft.expectedIfTrue,
    expected_if_false:hypothesisDraft.expectedIfFalse
   })
  });
  Object.assign(hypothesisDraft,{statement:"",expectedIfTrue:"",expectedIfFalse:""});
  await loadHypotheses();
  selectedHypothesisId.value=created.id;
  await loadHypothesisTests();
  await loadInvestigationEvents(true);
  message.value="Hypothesis recorded as PROPOSED. It has not been judged true or false.";
 }catch(e){error.value=e instanceof Error?e.message:"Hypothesis creation failed.";}
 finally{busy.hypotheses=false;}
}
async function loadHypothesisTests(){
 if(!createdInvestigation.value||!selectedHypothesisId.value||!canHypothesisTests.value)return;
 busy.tests=true;error.value="";
 try{
  const url="/api/v1/investigations/"+createdInvestigation.value.id+"/hypotheses/"+selectedHypothesisId.value+"/tests";
  const data=await request<{items:HypothesisTest[]}>(url);
  hypothesisTests.value=data.items??[];
  if(!hypothesisTests.value.some(item=>item.id===selectedHypothesisTestId.value)){
   selectedHypothesisTestId.value=hypothesisTests.value[0]?.id??"";
  }
 }catch(e){error.value=e instanceof Error?e.message:"Hypothesis tests could not be loaded.";}
 finally{busy.tests=false;}
}
async function createHypothesisTest(){
 if(!createdInvestigation.value||!selectedHypothesisId.value)return;
 busy.testCreate=true;error.value="";message.value="";
 try{
  const url="/api/v1/investigations/"+createdInvestigation.value.id+"/hypotheses/"+selectedHypothesisId.value+"/tests";
  const created=await request<HypothesisTest>(url,{
   method:"POST",body:JSON.stringify({
    test_key:hypothesisTestDraft.testKey,
    test_kind:hypothesisTestDraft.testKind,
    proposition:hypothesisTestDraft.proposition,
    expected_if_true:hypothesisTestDraft.expectedIfTrue,
    expected_if_false:hypothesisTestDraft.expectedIfFalse
   })
  });
  Object.assign(hypothesisTestDraft,{testKey:"",testKind:"STATIC_ANALYSIS",proposition:"",expectedIfTrue:"",expectedIfFalse:""});
  await loadHypothesisTests();
  selectedHypothesisTestId.value=created.id;
  await loadInvestigationEvents(true);
  message.value="Test definition created as NOT_RUN. TraceRoot does not execute the declared method automatically.";
 }catch(e){error.value=e instanceof Error?e.message:"Hypothesis test creation failed.";}
 finally{busy.testCreate=false;}
}
async function recordHypothesisTestResult(){
 if(!createdInvestigation.value||!selectedHypothesisId.value||!selectedHypothesisTest.value)return;
 if(selectedHypothesisTest.value.result_status!=="NOT_RUN"){
  error.value="This test already has a recorded result. Create a new test key for a rerun or correction.";
  return;
 }
 busy.testResult=true;error.value="";message.value="";
 try{
  const url="/api/v1/investigations/"+createdInvestigation.value.id+"/hypotheses/"+selectedHypothesisId.value+"/tests/"+selectedHypothesisTest.value.id+"/result";
  await request<HypothesisTest>(url,{method:"PATCH",body:JSON.stringify({
   result_status:testResultDraft.status,result_note:testResultDraft.note
  })});
  testResultDraft.note="";
  await loadHypothesisTests();
  await loadInvestigationEvents(true);
  message.value="Test outcome recorded. The hypothesis and Claim states were not changed.";
 }catch(e){error.value=e instanceof Error?e.message:"Test result could not be recorded.";}
 finally{busy.testResult=false;}
}
async function attachHypothesisTestEvidence(){
 if(!createdInvestigation.value||!selectedHypothesisId.value||!selectedHypothesisTest.value)return;
 busy.testEvidence=true;error.value="";message.value="";
 try{
  const url="/api/v1/investigations/"+createdInvestigation.value.id+"/hypotheses/"+selectedHypothesisId.value+"/tests/"+selectedHypothesisTest.value.id+"/evidence";
  await request<HypothesisTestEvidence>(url,{method:"POST",body:JSON.stringify({
   evidence_id:testEvidenceDraft.evidenceId,
   relation_type:testEvidenceDraft.relationType,
   rationale:testEvidenceDraft.rationale
  })});
  Object.assign(testEvidenceDraft,{evidenceId:"",relationType:"OBSERVED_DURING",rationale:""});
  await loadHypothesisTests();
  await loadInvestigationEvents(true);
  message.value="ACTIVE evidence linked to the test. The relation remains a recorded assessment, not a business-truth decision.";
 }catch(e){error.value=e instanceof Error?e.message:"Test evidence could not be attached.";}
 finally{busy.testEvidence=false;}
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
  investigationEvents.value=[];eventNextAfter.value=0;eventHasMore.value=false;
  message.value="Investigation intake created. Its initial event was recorded; autonomous analysis has not started.";
  await loadInvestigationEvents(true);
  investigationHypotheses.value=[];selectedHypothesisId.value="";hypothesisTests.value=[];selectedHypothesisTestId.value="";
  if(canHypothesisTests.value)await loadHypotheses();
 }catch(e){error.value=e instanceof Error?e.message:"Investigation creation failed.";}finally{busy.investigation=false;}
}
async function searchRuntimeSpans(){
 if(!selectedProjectId.value){error.value="Create or select a project first.";return;}
 busy.runtime=true;error.value="";message.value="";runtimeSpans.value=[];
 try{
  const query=new URLSearchParams({limit:String(Number(runtimeFilter.limit))});
  if(runtimeFilter.traceID.trim())query.set("trace_id",runtimeFilter.traceID.trim());
  if(runtimeFilter.serviceName.trim())query.set("service_name",runtimeFilter.serviceName.trim());
  const result=await request<RuntimeSpanPage>(`/api/v1/projects/${selectedProjectId.value}/runtime-spans?${query.toString()}`);
  runtimeSpans.value=result.items??[];
  message.value=`Loaded ${result.count} runtime span(s). Parent/child rows and timing bars are built from the returned trace IDs; static RPC or Gin route links require exact matches.`;
 }catch(e){error.value=e instanceof Error?e.message:"Runtime span query failed.";}finally{busy.runtime=false;}
}
async function searchLogs(){
 if(!selectedProjectId.value){error.value="Create or select a project first.";return;}
 busy.logs=true;error.value="";message.value="";logEvents.value=[];
 try{
  const result=await request<{total:number;events:LogEvent[]}>("/api/v1/logs/search",{method:"POST",body:JSON.stringify({
   project_id:selectedProjectId.value,index:log.index,
   from:new Date(log.from).toISOString(),to:new Date(log.to).toISOString(),
   request_id:log.requestID,trace_id:log.traceID,business_id:log.businessID,
   service:log.service,commit_sha:log.commitSHA,deployment_id:log.deploymentID,
   environment:log.environment,limit:Number(log.limit)
  })});
  logEvents.value=result.events??[];message.value=`Matched ${result.total} event(s); ${logEvents.value.length} evidence snapshot(s) saved.`;
 }catch(e){error.value=e instanceof Error?e.message:"Log search failed.";}finally{busy.logs=false;}
}
onMounted(bootstrap);
</script>

<template>
<div v-if="!oidcConfigured" class="auth-gate">
 <div class="auth-card">
  <div class="brand-mark">T</div><span class="eyebrow">TRUST-FIRST ENGINEERING INTELLIGENCE</span>
  <h1>Identity provider required</h1>
  <p>Protected TraceRoot APIs require an OIDC access token. Configure the public browser-client settings, then restart the web service.</p>
  <pre>VITE_OIDC_AUTHORITY=https://identity.example.com
VITE_OIDC_CLIENT_ID=traceroot-web
VITE_OIDC_REDIRECT_URI=http://localhost:5173/auth/callback
VITE_OIDC_SCOPE=openid profile</pre>
  <p class="muted">Use a public client with Authorization Code + PKCE. Never place an OIDC client secret in frontend variables.</p>
 </div>
</div>
<div v-else-if="!authLoaded" class="auth-gate">
 <div class="auth-card"><div class="brand-mark">T</div><h1>Checking your session</h1><p class="muted">Validating the OIDC callback or existing browser session.</p></div>
</div>
<div v-else-if="!authUser || authUser.expired" class="auth-gate">
 <div class="auth-card">
  <div class="brand-mark">T</div><span class="eyebrow">TRACEROOT AI / SECURE WORKSPACE</span>
  <h1>Sign in to TraceRoot</h1>
  <p>Continue through your organization’s identity provider. The API validates each access token and enforces project membership on every protected request.</p>
  <div v-if="authError" class="message error" role="alert">{{authError}}</div>
  <button type="button" @click="signIn" :disabled="authBusy">{{authBusy?"Redirecting…":"Continue with identity provider"}}</button>
  <p class="muted">No password is collected by TraceRoot. The OIDC client stores the browser session in this tab’s session storage.</p>
 </div>
</div>
<div v-else class="shell">
 <aside class="sidebar">
  <div class="brand"><span class="brand-mark">T</span><div><strong>TraceRoot</strong><small>ENGINEERING INTELLIGENCE</small></div></div>
  <div class="workspace-label">WORKSPACE</div>
  <nav><a class="active" href="#overview">Overview</a><a href="#projects">Projects</a><a href="#members">Members</a><a href="#repositories">Repositories</a><a href="#investigations">Investigations</a><a href="#hypothesis-workbench">Hypothesis tests</a><a href="#investigation-dossier">Evidence dossier</a><a href="#knowledge-governance">Knowledge governance</a><a href="#logs">Log Explorer</a><a href="#runtime-traces">Trace Explorer</a></nav>
  <div class="sidebar-foot">Trust is a system property.<br/><span>Not a model confidence score.</span></div>
 </aside>
 <main class="content">
  <header id="overview" class="topbar">
   <div><span class="eyebrow">SYSTEM OVERVIEW</span><h1>Engineering knowledge, with evidence.</h1></div>
   <div class="topbar-actions">
    <div class="status-pill"><span class="dot" :class="{online:apiStatus==='Online'}"></span>API {{apiStatus}}</div>
    <span class="signed-in" :title="authUser.profile.sub">Signed in · {{authUser.profile.sub}}</span>
    <button type="button" class="secondary-button" @click="signOut" :disabled="authBusy">{{authBusy?"Signing out…":"Sign out"}}</button>
   </div>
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

  <section id="members" class="section-block">
   <div class="section-heading"><div><span class="eyebrow">PROJECT AUTHORIZATION</span><h2>Project members</h2></div><span class="tag" :class="{enabled:canManageProjectMembers}">{{canManageProjectMembers?"Management access verified":"Restricted"}}</span></div>
   <article v-if="selectedProjectId" class="panel">
    <div class="event-head">
     <div><strong>Access control for the selected project</strong><small>Subjects are exact identity-provider subject IDs, not email addresses.</small></div>
     <button type="button" class="secondary-button" :disabled="memberListLoading" @click="loadProjectMembers">{{memberListLoading?"Loading…":"Refresh members"}}</button>
    </div>
    <p v-if="memberAccessError" class="message error" role="alert">{{memberAccessError}}</p>
    <template v-if="canManageProjectMembers">
     <p class="muted">Your API-verified project role: <strong>{{currentProjectRole}}</strong>. Every change is re-authorized by the backend and appended to the membership audit log.</p>
     <form class="form-grid member-add-form" @submit.prevent="addProjectMember">
      <div><label for="member-subject">Identity subject (sub)</label><input id="member-subject" v-model="memberDraft.subject" required maxlength="512" autocomplete="off" placeholder="Exact OIDC subject identifier"/></div>
      <div><label for="member-role">Project role</label><select id="member-role" v-model="memberDraft.role"><option v-for="role in memberRoleOptions" :key="role" :value="role">{{role}}</option></select></div>
      <div class="full actions"><button type="submit" :disabled="memberListLoading||!memberDraft.subject.trim()">Grant / update access</button><span class="muted">The API prevents self-assignment, privilege escalation, and removal of the last active OWNER.</span></div>
     </form>
     <div class="member-list">
      <div v-for="member in projectMembers" :key="member.subject" class="member-row">
       <div class="member-identity">
        <strong>{{member.subject}}</strong>
        <small>{{member.status}} · Granted by {{member.created_by_subject||"legacy / system"}}</small>
        <span class="tag" :class="{enabled:member.role==='OWNER'||member.role==='ADMIN'}">{{member.role}}</span>
       </div>
       <div class="member-actions">
        <select v-model="memberRoleDrafts[member.subject]" :disabled="!canEditMember(member)||memberListLoading" :aria-label="'Role for '+member.subject">
         <option v-for="role in memberRoleOptions" :key="role" :value="role">{{role}}</option>
        </select>
        <button type="button" class="secondary-button" :disabled="!canEditMember(member)||memberListLoading||memberRoleDrafts[member.subject]===member.role" @click="saveProjectMember(member)">Save role</button>
        <button type="button" class="danger-button" :disabled="!canEditMember(member)||memberListLoading" @click="revokeProjectMember(member)">Revoke</button>
       </div>
      </div>
      <p v-if="!projectMembers.length" class="muted empty-state">No membership rows are registered for this project.</p>
     </div>
    </template>
    <p v-else-if="!memberAccessError" class="muted">Member administration is available to project OWNER / ADMIN or a configured SYSTEM_ADMIN. The API verifies this permission before returning member data.</p>
   </article>
   <article v-else class="panel muted-panel"><p>Select a project to inspect its access-control boundary.</p></article>
  </section>

  <section id="repositories" class="section-block">
   <div class="section-heading"><div><span class="eyebrow">SOURCE PLANE / READ-ONLY</span><h2>Repository registry & code evidence</h2></div><span class="tag" :class="{enabled:canRepository}">{{canRepository?"Registry enabled":"Unavailable"}}</span></div>
   <div class="repo-grid">
    <article v-if="canRepository" class="panel">
     <h3>Register repository</h3>
     <form class="form-grid" @submit.prevent="createRepository">
      <div class="full"><label for="repository-name">Display name</label><input id="repository-name" v-model="repositoryForm.name" required maxlength="100" placeholder="orders-service"/></div>
      <div class="full"><label for="repository-url">HTTPS remote URL</label><input id="repository-url" v-model="repositoryForm.remoteURL" required type="url" placeholder="https://github.com/acme/orders-service"/></div>
      <div class="full"><label for="repository-branch">Default branch</label><input id="repository-branch" v-model="repositoryForm.defaultBranch" maxlength="128" placeholder="main"/></div>
      <div class="full actions"><button type="submit" :disabled="busy.repository||!selectedProjectId">{{busy.repository?"Registering…":"Register repository"}}</button><span class="muted">GitHub/GitLab HTTPS only. Registration does not clone or fetch.</span></div>
     </form>
     <div class="repo-list">
      <h3>Registered repositories · {{repositories.length}}</h3>
      <label for="repository-select">Source repository</label>
      <select id="repository-select" v-model="selectedRepositoryId" :disabled="!repositories.length">
       <option value="" disabled>Select a repository</option>
       <option v-for="item in repositories" :key="item.id" :value="item.id">{{item.name}} · {{item.default_branch}}</option>
      </select>
      <div v-for="item in repositories" :key="item.id" class="repo-item">
       <strong>{{item.name}}</strong><small>{{item.remote_url}}</small><code>{{item.id}}</code>
      </div>
      <p v-if="!repositories.length" class="muted">No repositories registered for this project.</p>
     </div>
    </article>
    <article v-else class="panel muted-panel"><h3>Repository registry unavailable</h3><p>Check PostgreSQL readiness and the repository registry capability.</p></article>

    <article v-if="canCodeRead" class="panel">
     <h3>Read a pinned source file</h3>
     <form class="form-grid" @submit.prevent="readCodeFile">
      <div class="full"><label for="code-repository">Registered repository</label><select id="code-repository" v-model="selectedRepositoryId" required><option value="" disabled>Select a repository</option><option v-for="item in repositories" :key="item.id" :value="item.id">{{item.name}}</option></select></div>
      <div class="full"><label for="code-commit">Full commit SHA</label><input id="code-commit" v-model="codeRequest.commitSHA" required minlength="40" maxlength="64" placeholder="40 or 64 hexadecimal characters"/></div>
      <div class="full"><label for="code-path">Repository-relative path</label><input id="code-path" v-model="codeRequest.path" required maxlength="1024" placeholder="internal/order/service.go"/></div>
      <div class="full actions"><button type="submit" :disabled="busy.code||!selectedRepositoryId">{{busy.code?"Reading…":"Read file & capture evidence"}}</button><span class="muted">Exact commit only · UTF-8 text · bounded blob size.</span></div>
     </form>
     <form v-if="canCodeIndex" class="index-action" @submit.prevent="indexSourceTree">
      <button type="submit" :disabled="busy.index||!selectedRepositoryId">{{busy.index?"Indexing commit…":"Index source tree & extract structure"}}</button>
      <span class="muted">Scans up to 1,000 tree entries / 100 source files / 32 MiB per run.</span>
     </form>
     <div v-if="codeIndexResult" class="index-result">
      <div class="code-meta"><span class="tag" :class="{enabled:codeIndexResult.status==='INDEXED',warning:codeIndexResult.status==='PARTIAL'}">{{codeIndexResult.status}}</span><span class="muted">Parser {{codeIndexResult.parser_version}}</span></div>
      <div class="index-stats"><span><strong>{{codeIndexResult.files_indexed}}</strong><small>files</small></span><span><strong>{{codeIndexResult.symbols}}</strong><small>symbols</small></span><span><strong>{{codeIndexResult.edges}}</strong><small>relations</small></span></div>
      <div class="evidence-id">Snapshot ID: <code>{{codeIndexResult.snapshot_id}}</code></div>
      <p class="muted">Commit {{codeIndexResult.commit_sha}} · Tree {{codeIndexResult.tree_sha}} · {{codeIndexResult.type_checked_packages}} Go package(s) type-checked · {{codeIndexResult.files_found}} source file(s) discovered{{codeIndexResult.truncated?" · truncated by safety limit":""}}</p>
      <ul v-if="codeIndexResult.warnings.length" class="index-warnings"><li v-for="warning in codeIndexResult.warnings" :key="warning">{{warning}}</li></ul>
     </div>
     <div v-if="codeIndexResult" class="graph-browser">
      <div class="graph-heading"><h3>Indexed symbols & relations</h3><button type="button" class="secondary-button" :disabled="busy.graph" @click="loadCodeGraph">{{busy.graph?"Loading…":"Refresh graph view"}}</button></div>
      <div class="graph-filters">
       <input v-model="symbolFilter.query" placeholder="Search symbol name"/>
       <select v-model="symbolFilter.kind"><option value="">All symbol types</option><option value="FUNCTION">Function</option><option value="METHOD">Method</option><option value="STRUCT">Struct</option><option value="INTERFACE">Interface</option><option value="TYPE">Type</option><option value="COMPONENT">Vue component</option><option value="SQL_OPERATION">SQL operation</option><option value="PROTO_SERVICE">Proto service</option><option value="PROTO_RPC">Proto RPC</option><option value="PROTO_MESSAGE">Proto message</option><option value="PROTO_ENUM">Proto enum</option><option value="GRPC_CLIENT_METHOD">gRPC client method</option><option value="GRPC_SERVER_METHOD">gRPC server method</option></select>
       <select v-model="edgeRelation"><option value="">All relations</option><option value="CALLS">Calls</option><option value="IMPORTS">Imports</option><option value="DECLARES_ROUTE">Routes</option><option value="ROUTE_HANDLES">Route handlers</option><option value="CALLS_API">Frontend API calls</option><option value="MATCHES_ROUTE">API → backend route</option><option value="EXECUTES_SQL">Executes SQL</option><option value="IMPORTS_PROTO">Proto imports</option><option value="DECLARES_PROTO_RPC">Proto service RPC</option><option value="RPC_REQUEST">RPC request message</option><option value="RPC_RESPONSE">RPC response message</option><option value="DECLARES_GRPC_CLIENT_RPC">gRPC client contract</option><option value="DECLARES_GRPC_SERVER_RPC">gRPC server contract</option></select>
       <button type="button" class="secondary-button" :disabled="busy.graph" @click="loadCodeGraph">Apply filters</button>
      </div>
      <div class="graph-columns">
       <div><h4>Symbols · {{codeSymbols.length}}</h4><div v-for="symbol in codeSymbols" :key="symbol.id" class="graph-item"><strong>{{symbol.name}}</strong><span class="tag">{{symbol.kind}}</span><small>{{symbol.path}}:{{symbol.line_start}}</small><code>{{symbol.qualified_name}}</code><button v-if="symbol.kind==='FUNCTION'||symbol.kind==='METHOD'" type="button" class="secondary-button" :disabled="busy.chain" @click="traceCallChain(symbol.symbol_key)">{{busy.chain?"Tracing…":"Trace call chain"}}</button></div><p v-if="!codeSymbols.length" class="muted">No symbols matched this filter.</p></div>
       <div><h4>Relations · {{codeEdges.length}}</h4><div v-for="edge in codeEdges" :key="edge.id" class="graph-item"><strong>{{edge.source_name}} <span class="relation-arrow">→</span> {{edge.target_name||edge.target_ref}}</strong><span class="tag" :class="{enabled:edge.resolution_status==='RESOLVED',warning:edge.resolution_status!=='RESOLVED'}">{{edge.relation_type}} · {{edge.resolution_status}}</span><small>{{edge.source_path}}:{{edge.line_number}}</small></div><p v-if="!codeEdges.length" class="muted">No relations matched this filter.</p></div>
      </div>
      <div v-if="callChain" class="call-chain">
       <div class="graph-heading"><h3>Call chain · {{callChain.nodes.length}} nodes / {{callChain.edges.length}} edges</h3><span class="tag" :class="{warning:callChain.truncated,enabled:!callChain.truncated}">{{callChain.truncated?"Bounded / truncated":"Complete within indexed evidence"}}</span></div>
       <p class="muted">Root: {{callChain.root.qualified_name}} · Depth limit {{callChain.max_depth}} · Node limit {{callChain.max_nodes}}</p>
       <div class="graph-columns">
        <div><h4>Reached symbols</h4><div v-for="node in callChain.nodes" :key="node.id" class="graph-item"><strong>{{node.name}}</strong><span class="tag">{{node.kind}}</span><small>{{node.path}}:{{node.line_start}}</small><code>{{node.signature}}</code></div></div>
        <div><h4>Resolved path edges</h4><div v-for="edge in callChain.edges" :key="edge.id" class="graph-item"><strong>{{edge.source_name}} → {{edge.target_name}}</strong><span class="tag enabled">{{edge.relation_type}}</span><small>{{edge.source_path}}:{{edge.line_number}}</small><code>{{edge.target_ref}}</code></div></div>
       </div>
      </div>
     </div>
     <div v-if="codeFile" class="code-result">
      <div class="code-meta"><span class="tag enabled">Evidence captured</span><span v-if="codeFile.redacted" class="tag warning">Secrets redacted</span></div>
      <div class="evidence-id">Evidence ID: <code>{{codeFile.evidence_id}}</code></div>
      <p class="muted">Commit {{codeFile.commit_sha}} · Blob {{codeFile.blob_sha}} · {{codeFile.size_bytes}} bytes · Original SHA-256 {{codeFile.content_sha256}}</p>
      <pre class="code-preview">{{codeFile.content}}</pre>
     </div>
    </article>
    <article v-else class="panel muted-panel"><h3>Code reader is not enabled</h3><p>Set <code>GIT_MIRROR_ROOT</code> to a pre-populated, read-only mirror directory. Each mirror folder must be named with its registered repository UUID. No clone/fetch endpoint is exposed.</p></article>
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
    <div v-if="createdInvestigation&&canInvestigationEvents" class="investigation-timeline">
     <div class="event-head">
      <div><strong>Investigation audit timeline</strong><small>Append-only sequence · SHA-256 linked events</small></div>
      <button type="button" class="secondary-button" :disabled="busy.events" @click="loadInvestigationEvents(true)">{{busy.events?"Loading…":"Refresh"}}</button>
     </div>
     <article v-for="event in investigationEvents" :key="event.id" class="event-card">
      <div class="event-head">
       <div><strong>#{{event.sequence_no}} · {{event.event_type}}</strong><small>{{new Date(event.occurred_at).toLocaleString()}} · {{event.actor_type}} / {{event.actor_id||"unspecified actor"}}</small></div>
       <span class="tag enabled">Recorded</span>
      </div>
      <div class="runtime-chips"><span v-if="event.request_id">Request {{event.request_id}}</span><span v-if="event.correlation_id">Correlation {{event.correlation_id}}</span></div>
      <pre>{{JSON.stringify(event.payload,null,2)}}</pre>
      <div class="evidence-id">Event hash: <code>{{event.event_hash}}</code><span v-if="event.previous_event_hash"> · Previous: <code>{{event.previous_event_hash}}</code></span></div>
     </article>
     <div v-if="!investigationEvents.length&&!busy.events" class="muted empty-state">No event rows were returned for this investigation.</div>
     <div v-if="eventHasMore" class="actions"><button type="button" class="secondary-button" :disabled="busy.events" @click="loadInvestigationEvents(false)">{{busy.events?"Loading…":"Load more events"}}</button></div>
    </div>
    <div v-if="createdInvestigation&&canHypothesisTests" id="hypothesis-workbench" class="hypothesis-workbench">
     <div class="section-heading"><div><span class="eyebrow">EVIDENCE-LINKED REASONING</span><h3>Hypotheses & test records</h3></div><span class="tag enabled">Test lifecycle enabled</span></div>
     <article class="panel">
      <h3>Propose a hypothesis</h3>
      <form class="form-grid" @submit.prevent="createHypothesis">
       <div class="full"><label for="hypothesis-statement">Hypothesis statement</label><textarea id="hypothesis-statement" v-model="hypothesisDraft.statement" required minlength="10" maxlength="4000" rows="2" placeholder="State one falsifiable explanation, not a confirmed root cause."></textarea></div>
       <div><label for="hypothesis-true">Expected observation if true</label><textarea id="hypothesis-true" v-model="hypothesisDraft.expectedIfTrue" maxlength="4000" rows="2" placeholder="What should be observable?"></textarea></div>
       <div><label for="hypothesis-false">Expected observation if false</label><textarea id="hypothesis-false" v-model="hypothesisDraft.expectedIfFalse" maxlength="4000" rows="2" placeholder="What would weaken this explanation?"></textarea></div>
       <div class="full actions"><button type="submit" :disabled="busy.hypotheses||!hypothesisDraft.statement.trim()">{{busy.hypotheses?"Saving…":"Create hypothesis"}}</button><span class="muted">New hypotheses start as PROPOSED and are not treated as facts.</span></div>
      </form>
     </article>
     <article class="panel" v-if="investigationHypotheses.length">
      <div class="hypothesis-toolbar">
       <div class="hypothesis-picker"><label for="hypothesis-picker">Selected hypothesis</label><select id="hypothesis-picker" v-model="selectedHypothesisId" @change="loadHypothesisTests"><option v-for="item in investigationHypotheses" :key="item.id" :value="item.id">{{item.statement}}</option></select></div>
       <span v-if="investigationHypotheses.find(item=>item.id===selectedHypothesisId)" class="tag">{{investigationHypotheses.find(item=>item.id===selectedHypothesisId)?.status}}</span>
       <button type="button" class="secondary-button" :disabled="busy.tests" @click="loadHypothesisTests">{{busy.tests?"Loading…":"Refresh tests"}}</button>
      </div>
      <p class="muted" v-if="investigationHypotheses.find(item=>item.id===selectedHypothesisId)?.expected_if_true">If true: {{investigationHypotheses.find(item=>item.id===selectedHypothesisId)?.expected_if_true}}</p>
      <p class="muted" v-if="investigationHypotheses.find(item=>item.id===selectedHypothesisId)?.expected_if_false">If false: {{investigationHypotheses.find(item=>item.id===selectedHypothesisId)?.expected_if_false}}</p>
      <div class="hypothesis-test-layout">
       <div class="hypothesis-test-create">
        <h3>Define a discriminating test</h3>
        <form class="form-grid" @submit.prevent="createHypothesisTest">
         <div><label for="test-key">Stable test key</label><input id="test-key" v-model="hypothesisTestDraft.testKey" required maxlength="128" pattern="[A-Za-z0-9][A-Za-z0-9._:-]{0,127}" placeholder="invoice.amount.source-check"/></div>
         <div><label for="test-kind">Test kind</label><select id="test-kind" v-model="hypothesisTestDraft.testKind"><option>STATIC_ANALYSIS</option><option>LOG_QUERY</option><option>TRACE_CORRELATION</option><option>SOURCE_INSPECTION</option><option>DEPLOYMENT_CHECK</option><option>REPRODUCTION</option><option>HUMAN_REVIEW</option><option>OTHER</option></select></div>
         <div class="full"><label for="test-proposition">What exactly will this test establish?</label><textarea id="test-proposition" v-model="hypothesisTestDraft.proposition" required minlength="10" maxlength="4000" rows="2" placeholder="Inspect the exact pinned code branch that computes the invoice total."></textarea></div>
         <div><label for="test-expected-true">Expected if hypothesis is true</label><textarea id="test-expected-true" v-model="hypothesisTestDraft.expectedIfTrue" maxlength="4000" rows="2"></textarea></div>
         <div><label for="test-expected-false">Expected if hypothesis is false</label><textarea id="test-expected-false" v-model="hypothesisTestDraft.expectedIfFalse" maxlength="4000" rows="2"></textarea></div>
         <div class="full actions"><button type="submit" :disabled="busy.testCreate||!selectedHypothesisId">{{busy.testCreate?"Saving…":"Create test definition"}}</button><span class="muted">Creates NOT_RUN metadata; does not execute scripts or connector commands.</span></div>
        </form>
       </div>
       <div class="hypothesis-test-list">
        <h3>Recorded tests</h3>
        <div class="test-picker" v-if="hypothesisTests.length">
         <label for="test-picker">Test record</label><select id="test-picker" v-model="selectedHypothesisTestId">
          <option v-for="item in hypothesisTests" :key="item.id" :value="item.id">{{item.test_key}} · {{item.result_status}}</option>
         </select>
        </div>
        <article v-for="item in hypothesisTests" :key="item.id" class="test-record" :class="{selected:item.id===selectedHypothesisTestId}" @click="selectedHypothesisTestId=item.id">
         <div class="event-head"><div><strong>{{item.test_key}}</strong><small>{{item.test_kind}} · {{item.performed_by_type}}</small></div><span class="tag" :class="{enabled:item.result_status==='PASS',warning:item.result_status==='FAIL'||item.result_status==='BLOCKED'}">{{item.result_status}}</span></div>
         <p>{{item.proposition}}</p>
         <p v-if="item.result_note" class="test-result-note">{{item.result_note}}</p>
         <div class="test-evidence-list" v-if="item.evidence?.length">
          <div v-for="evidence in item.evidence" :key="evidence.evidence_id+evidence.relation_type" class="test-evidence-row">
           <span class="tag">{{evidence.relation_type}}</span><code>{{evidence.evidence_id}}</code><small>{{evidence.evidence_type}} · {{evidence.lifecycle_status}}</small>
          </div>
         </div>
         <small v-if="item.evidence_truncated" class="muted">Evidence list truncated to the first 200 items.</small>
        </article>
        <p v-if="!hypothesisTests.length&&!busy.tests" class="muted empty-state">No tests recorded for this hypothesis yet.</p>
       </div>
      </div>
      <div v-if="selectedHypothesisTest" class="test-actions">
       <div class="event-head"><div><strong>Selected test · {{selectedHypothesisTest.test_key}}</strong><small>Test result and evidence are retained independently of hypothesis/Claim state.</small></div><span class="tag">{{selectedHypothesisTest.result_status}}</span></div>
       <form v-if="selectedHypothesisTest.result_status==='NOT_RUN'" class="form-grid" @submit.prevent="recordHypothesisTestResult">
        <div><label for="test-result-status">Observed outcome</label><select id="test-result-status" v-model="testResultDraft.status"><option>PASS</option><option>FAIL</option><option>INCONCLUSIVE</option><option>BLOCKED</option><option>STALE</option></select></div>
        <div class="full"><label for="test-result-note">Explain what was observed</label><textarea id="test-result-note" v-model="testResultDraft.note" required minlength="10" maxlength="2000" rows="2" placeholder="Describe the specific observation and its scope."></textarea></div>
        <div class="full actions"><button type="submit" :disabled="busy.testResult||!testResultDraft.note.trim()">{{busy.testResult?"Recording…":"Record outcome once"}}</button><span class="muted">A rerun or correction requires a new test key.</span></div>
       </form>
       <p v-else class="muted">This result is immutable. A new execution or corrected observation must use a new test key.</p>
       <form class="form-grid evidence-attach-form" @submit.prevent="attachHypothesisTestEvidence">
        <div><label for="test-evidence-id">ACTIVE evidence ID</label><input id="test-evidence-id" v-model="testEvidenceDraft.evidenceId" required placeholder="UUID from Log / Trace / Code evidence"/></div>
        <div><label for="test-evidence-relation">Relation to this test</label><select id="test-evidence-relation" v-model="testEvidenceDraft.relationType"><option>OBSERVED_DURING</option><option>SUPPORTS</option><option>CONTRADICTS</option><option>CONTEXTUALIZES</option></select></div>
        <div class="full"><label for="test-evidence-rationale">Why is this evidence attached?</label><textarea id="test-evidence-rationale" v-model="testEvidenceDraft.rationale" required minlength="10" maxlength="2000" rows="2" placeholder="Explain how this evidence was used during or relates to the test."></textarea></div>
        <div class="full actions"><button type="submit" class="secondary-button" :disabled="busy.testEvidence||!testEvidenceDraft.evidenceId.trim()">{{busy.testEvidence?"Attaching…":"Attach ACTIVE evidence"}}</button><span class="muted">Only ACTIVE evidence in this project is accepted.</span></div>
       </form>
      </div>
     </article>
     <p class="muted hypothesis-disclaimer">PASS/FAIL is a test observation, not a root-cause verdict. These interactions do not automatically change hypothesis status, create Claims, or approve business rules. Actor identity remains ANONYMOUS until authentication is implemented.</p>
    </div>
    <div v-else-if="createdInvestigation&&!canHypothesisTests" class="panel muted-panel">
     <p>Hypothesis test lifecycle is not enabled by the current API configuration.</p>
    </div>
    <InvestigationDossier v-if="createdInvestigation&&canDossier" :key="createdInvestigation.id" :investigation-id="createdInvestigation.id" />
    <GoldenCaseAssessmentPanel v-if="createdInvestigation&&canGoldenCaseAssessments" :key="createdInvestigation.id+'-golden-assessments'" :investigation-id="createdInvestigation.id" :request="request" :snapshots-enabled="canGoldenCaseSnapshots" :reevaluations-enabled="canGoldenCaseReevaluations" />
   </article>
   <article v-else class="panel muted-panel"><p>Investigation intake is unavailable until the database is configured.</p></article>
  </section>

  <KnowledgeGovernancePanel v-if="selectedProjectId&&canNegativeKnowledge&&canEvidenceGraph" :key="selectedProjectId" :project-id="selectedProjectId" />
  <DeploymentBaselinePanel v-if="selectedProjectId&&capabilities?.implemented.includes('deployment_baseline_registry')" :key="selectedProjectId+'-deployment'" :project-id="selectedProjectId" :can-analyze="capabilities?.implemented.includes('commit_diff_path_impact_preview')??false" />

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
     <div><label for="log-commit">Git commit SHA</label><input id="log-commit" v-model="log.commitSHA" maxlength="64" placeholder="Full deployed commit SHA"/></div>
     <div><label for="log-deployment">Deployment ID</label><input id="log-deployment" v-model="log.deploymentID" maxlength="256"/></div>
     <div><label for="log-environment">Environment</label><input id="log-environment" v-model="log.environment" maxlength="256" placeholder="production / staging"/></div>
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


  <section id="runtime-traces" class="section-block">
   <div class="section-heading"><div><span class="eyebrow">OTEL / COMMIT-PINNED RUNTIME EVIDENCE</span><h2>Trace Explorer</h2></div><span class="tag" :class="{enabled:canRuntimeTrace}">{{canRuntimeTrace?"OTLP receiver enabled":"Not configured"}}</span></div>
   <article v-if="canRuntimeTrace" class="panel">
    <form class="form-grid" @submit.prevent="searchRuntimeSpans">
     <div><label for="runtime-trace-id">Trace ID</label><input id="runtime-trace-id" v-model="runtimeFilter.traceID" maxlength="32" placeholder="32-character trace ID"/></div>
     <div><label for="runtime-service">Service name</label><input id="runtime-service" v-model="runtimeFilter.serviceName" maxlength="256" placeholder="Exact service.name"/></div>
     <div><label for="runtime-limit">Max spans</label><input id="runtime-limit" v-model.number="runtimeFilter.limit" type="number" min="1" max="200"/></div>
     <div class="full actions"><button type="submit" :disabled="busy.runtime||!selectedProjectId">{{busy.runtime?"Loading…":"Load runtime spans"}}</button><span class="muted">Provide a Trace ID or exact service name. Results are capped at 200 spans.</span></div>
    </form>
   </article>
   <article v-else class="panel muted-panel"><h3>Runtime trace receiver is not enabled</h3><p>Configure PostgreSQL and apply migration 006. The OTLP HTTP JSON receiver is enabled with the database service.</p></article>
   <div v-if="runtimeSpans.length" class="trace-waterfall">
    <div class="trace-waterfall-note">Waterfall timing is relative within each returned trace. A missing parent may simply be outside the current query limit.</div>
    <div v-for="row in runtimeTimelineRows" :key="row.key">
     <div v-if="row.groupStart" class="trace-group-heading">Trace <code>{{row.span.trace_id}}</code></div>
     <article class="event-card trace-span-card">
      <div class="trace-span-row">
       <div class="trace-span-label" :style="{paddingLeft:Math.min(row.depth,8)*15+'px'}">
        <span class="trace-tree-glyph">{{row.depth?'↳':'●'}}</span>
        <div class="trace-span-title"><strong>{{row.span.name}}</strong><small>{{row.span.service_name}}<span v-if="row.span.service_version"> · {{row.span.service_version}}</span></small></div>
        <span class="tag" :class="{warning:row.span.status_code===2,enabled:row.span.status_code!==2}">{{row.span.status_code===2?"Error":row.span.status_code===1?"OK":"Unset"}}</span>
       </div>
       <div class="trace-bar-track"><div class="trace-bar" :class="{failed:row.span.status_code===2}" :style="{left:row.leftPct+'%',width:row.widthPct+'%'}"></div></div>
      </div>
      <small v-if="row.orphaned" class="trace-orphan-note">Parent span is not present in this result set; the trace may be truncated or the parent ID may be ambiguous.</small>
      <div class="runtime-chips"><span>{{row.span.environment||"environment unknown"}}</span><span>{{row.span.deployment_id||"deployment unknown"}}</span><span>{{(row.span.duration_ns/1000000).toFixed(3)}} ms</span><span>Kind {{row.span.kind}}</span></div>
      <div class="graph-item">
       <small>Code snapshot: {{row.span.snapshot_match_status}}<span v-if="row.span.snapshot_id"> · {{row.span.snapshot_id}}</span></small>
       <small>{{row.span.symbol_kind==="PROTO_RPC"?"Proto RPC":"Gin route registration / static symbol"}}: {{row.span.symbol_match_status}}<span v-if="row.span.symbol_key"> · {{row.span.symbol_key}}</span></small>
       <small v-if="row.span.commit_sha">Reported commit: <code>{{row.span.commit_sha}}</code></small>
       <small v-if="row.span.attributes['rpc.service']||row.span.attributes['rpc.method']">RPC: {{row.span.attributes['rpc.service']||"unknown service"}} / {{row.span.attributes['rpc.method']||"unknown method"}}</small>
       <small v-if="row.span.attributes['http.request.method']||row.span.attributes['http.route']">HTTP: {{row.span.attributes['http.request.method']||"unknown method"}} {{row.span.attributes['http.route']||"route template unavailable"}}</small>
      </div>
      <div class="evidence-id">Evidence: <code>{{row.span.evidence_id}}</code> · {{new Date(row.span.start_time).toLocaleString()}} · Span <code>{{row.span.span_id}}</code><span v-if="row.span.parent_span_id"> · Parent <code>{{row.span.parent_span_id}}</code></span></div>
     </article>
    </div>
   </div>
   <p v-else-if="canRuntimeTrace" class="muted empty-state">No span results yet. Configure an OTLP/HTTP JSON exporter and query by Trace ID or service name.</p>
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
