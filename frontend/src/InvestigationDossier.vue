<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
type EvidenceReference={source_type:string;source_id:string;relation_type?:string;rationale?:string};
type EvidenceItem={evidence_id:string;evidence_type?:string;content_hash?:string;lifecycle_status?:string;taint_labels:string[];metadata_available:boolean;references:EvidenceReference[]};
type LinkedEvidenceItem={evidence_id:string;evidence_type?:string;content_hash?:string;lifecycle_status?:string;taint_labels:string[];relation_type:string;rationale:string};
type TestItem={id:string;test_key:string;test_kind:string;proposition:string;result_status:string;result_note?:string;performed_by_type:string;evidence:LinkedEvidenceItem[];evidence_truncated:boolean};
type HypothesisItem={id:string;statement:string;status:string;expected_if_true:string;expected_if_false:string;evidence:LinkedEvidenceItem[];evidence_truncated:boolean;tests:TestItem[];tests_truncated:boolean};
type StepItem={id:string;step_no:number;tool_name:string;purpose:string;status:string;duration_ms:number;output_summary:Record<string,unknown>;created_at:string};
type RunItem={run_id:string;step_count:number;collected_evidence_ids:string[];steps:StepItem[]};
type EventItem={sequence_no:number;event_type:string;occurred_at:string;actor_type:string;actor_id:string;event_hash:string;previous_event_hash?:string};
type Dossier={schema_version:string;generated_at:string;investigation:{id:string;project_id:string;title:string;problem_statement:string;status:string;input_anchors:Record<string,unknown>;budget:Record<string,unknown>};hypotheses:HypothesisItem[];runs:RunItem[];evidence_manifest:EvidenceItem[];event_ledger:{verification_status:string;verification_note:string;loaded_events:number;truncated:boolean;items:EventItem[]};completeness:{hypotheses_truncated:boolean;tests_truncated:boolean;steps_may_be_truncated:boolean;events_truncated:boolean};semantics:string[]};
const props=defineProps<{investigationId:string}>();
const dossier=ref<Dossier|null>(null),loading=ref(false),error=ref("");
const generatedAt=computed(()=>dossier.value?new Date(dossier.value.generated_at).toLocaleString():"");
const testCount=computed(()=>dossier.value?.hypotheses.reduce((n,h)=>n+h.tests.length,0)??0);
const stepCount=computed(()=>dossier.value?.runs.reduce((n,r)=>n+r.steps.length,0)??0);
const incomplete=computed(()=>!!dossier.value&&(dossier.value.completeness.hypotheses_truncated||dossier.value.completeness.tests_truncated||dossier.value.completeness.steps_may_be_truncated||dossier.value.completeness.events_truncated));
const eventTone=computed(()=>dossier.value?.event_ledger.verification_status==="VERIFIED"?"enabled":dossier.value?.event_ledger.verification_status==="BROKEN"?"warning":"");
async function load(){
 loading.value=true;error.value="";
 try{
  const response=await fetch("/api/v1/investigations/"+encodeURIComponent(props.investigationId)+"/dossier",{cache:"no-store"});
  if(!response.ok)throw new Error("Dossier request failed ("+response.status+").");
  dossier.value=await response.json() as Dossier;
 }catch(e){error.value=e instanceof Error?e.message:"Evidence dossier could not be loaded.";}
 finally{loading.value=false;}
}
watch(()=>props.investigationId,load);
onMounted(load);
</script>
<template>
 <section id="investigation-dossier" class="dossier">
  <div class="dossier-heading"><div><span class="eyebrow">READ-ONLY / VERSIONED SNAPSHOT</span><h3>Investigation evidence dossier</h3><small v-if="dossier" class="muted">Generated {{generatedAt}} · {{dossier.schema_version}}</small></div><button type="button" class="secondary-button" :disabled="loading" @click="load">{{loading?"Refreshing…":"Refresh dossier"}}</button></div>
  <p v-if="error" class="dossier-error" role="alert">{{error}}</p><p v-else-if="loading&&!dossier" class="muted">Loading investigation evidence…</p>
  <template v-if="dossier">
   <div class="dossier-metrics"><div><strong>{{dossier.hypotheses.length}}</strong><small>Hypotheses</small></div><div><strong>{{testCount}}</strong><small>Recorded tests</small></div><div><strong>{{dossier.evidence_manifest.length}}</strong><small>Unique evidence IDs</small></div><div><strong>{{stepCount}}</strong><small>Collection steps</small></div></div>
   <div class="dossier-status"><span class="tag" :class="eventTone">Event chain · {{dossier.event_ledger.verification_status}}</span><span class="tag" :class="{warning:incomplete}">{{incomplete?"One or more sections may be truncated":"No dossier cap reached"}}</span></div>
   <p class="dossier-note">{{dossier.event_ledger.verification_note}}</p>
   <section class="dossier-section"><h4>Hypotheses and tests</h4>
    <article v-for="h in dossier.hypotheses" :key="h.id" class="dossier-card">
     <div class="dossier-row"><strong>{{h.statement}}</strong><span class="tag">{{h.status}}</span></div>
     <p v-if="h.expected_if_true"><b>If true:</b> {{h.expected_if_true}}</p><p v-if="h.expected_if_false"><b>If false:</b> {{h.expected_if_false}}</p>
     <div v-for="test in h.tests" :key="test.id" class="dossier-test">
      <div class="dossier-row"><strong>{{test.test_key}}</strong><span class="tag" :class="{enabled:test.result_status==='PASS',warning:test.result_status==='FAIL'||test.result_status==='BLOCKED'}">{{test.result_status}}</span></div>
      <p>{{test.proposition}}</p><p v-if="test.result_note">{{test.result_note}}</p><small>{{test.test_kind}} · actor {{test.performed_by_type}}</small>
      <div v-for="ev in test.evidence" :key="ev.evidence_id+ev.relation_type" class="dossier-evidence-row"><code>{{ev.evidence_id}}</code><span class="tag">{{ev.relation_type}}</span><small>{{ev.evidence_type}} · {{ev.lifecycle_status}} · {{(ev.taint_labels||[]).join(", ")}}</small></div>
     </div>
     <small v-if="h.tests_truncated||h.evidence_truncated" class="dossier-warning">Evidence or test records for this hypothesis are truncated.</small><small v-if="!h.tests.length" class="muted">No tests recorded.</small>
    </article><p v-if="!dossier.hypotheses.length" class="muted">No hypotheses recorded.</p>
   </section>
   <section class="dossier-section"><h4>Deduplicated evidence manifest</h4>
    <article v-for="ev in dossier.evidence_manifest" :key="ev.evidence_id" class="dossier-card">
     <div class="dossier-row"><code>{{ev.evidence_id}}</code><span class="tag">{{ev.lifecycle_status||"Metadata unavailable"}}</span></div>
     <small>{{ev.evidence_type||"Type not included in this reference"}} · {{ev.content_hash||"No content hash in this reference"}}</small><small v-if="ev.taint_labels?.length">Taint: {{ev.taint_labels.join(", ")}}</small>
     <div v-for="ref in ev.references" :key="ref.source_type+ref.source_id+ref.relation_type" class="dossier-ref"><span>{{ref.source_type}} / {{ref.relation_type||"REFERENCE"}}</span><code>{{ref.source_id}}</code><small v-if="ref.rationale">{{ref.rationale}}</small></div>
    </article><p v-if="!dossier.evidence_manifest.length" class="muted">No evidence IDs have been linked or returned in collection-step summaries.</p>
   </section>
   <section class="dossier-section"><h4>Collection runs</h4>
    <article v-for="run in dossier.runs" :key="run.run_id" class="dossier-card"><div class="dossier-row"><strong>{{run.run_id}}</strong><span class="tag">{{run.step_count}} steps</span></div>
     <div v-for="step in run.steps" :key="step.id" class="dossier-step"><div class="dossier-row"><strong>#{{step.step_no}} · {{step.tool_name}}</strong><span class="tag" :class="{enabled:step.status==='SUCCEEDED',warning:step.status==='FAILED'||step.status==='BLOCKED'||step.status==='TIMED_OUT'}">{{step.status}}</span></div><small>{{step.purpose}} · {{step.duration_ms}} ms</small><pre>{{JSON.stringify(step.output_summary,null,2)}}</pre></div>
     <small v-if="run.collected_evidence_ids.length">Evidence references: {{run.collected_evidence_ids.join(", ")}}</small>
    </article><p v-if="!dossier.runs.length" class="muted">No collection steps are available or the runner is not configured.</p><p v-if="dossier.completeness.steps_may_be_truncated" class="dossier-warning">The step cap may have been reached; the run history is incomplete in this response.</p>
   </section>
   <section class="dossier-section"><h4>Audit event ledger · {{dossier.event_ledger.loaded_events}} events</h4>
    <article v-for="event in dossier.event_ledger.items" :key="event.sequence_no" class="dossier-card"><div class="dossier-row"><strong>#{{event.sequence_no}} · {{event.event_type}}</strong><small>{{new Date(event.occurred_at).toLocaleString()}}</small></div><small>{{event.actor_type}} / {{event.actor_id||"unspecified actor"}}</small><code>{{event.event_hash}}</code></article>
    <p v-if="!dossier.event_ledger.items.length" class="muted">No event records returned.</p><p v-if="dossier.event_ledger.truncated" class="dossier-warning">History truncated; complete chain verification was intentionally withheld.</p>
   </section>
   <details class="dossier-limits"><summary>Interpretation limits</summary><ul><li v-for="(note,i) in dossier.semantics" :key="i">{{note}}</li></ul></details>
  </template>
 </section>
</template>
<style scoped>
.dossier{display:grid;gap:13px;margin-top:18px;border-top:1px solid #263951;padding-top:18px;min-width:0}.dossier-heading,.dossier-row,.dossier-status{display:flex;align-items:center;justify-content:space-between;gap:9px;flex-wrap:wrap}.dossier-heading h3{font-size:14px;margin:5px 0}.dossier-heading small,.dossier small{font-size:9px;color:#8294ad;overflow-wrap:anywhere}.dossier-metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:8px}.dossier-metrics>div{padding:10px;border:1px solid #263951;border-radius:7px;background:#0c1727;display:grid;gap:4px}.dossier-metrics strong{font-size:18px}.dossier-metrics small{font-size:9px;color:#8294ad}.dossier-section{display:grid;gap:8px}.dossier-section h4{font-size:12px;margin:7px 0 2px}.dossier-card{border:1px solid #263951;background:#0c1727;border-radius:8px;padding:11px;display:grid;gap:7px;min-width:0}.dossier-card p{margin:2px 0;font-size:10px;line-height:1.6;color:#aab9cc}.dossier-card strong{font-size:10px;overflow-wrap:anywhere}.dossier-test{border-left:2px solid #455779;padding:8px;background:#101e31;display:grid;gap:5px}.dossier-evidence-row,.dossier-ref,.dossier-step{display:grid;gap:5px;padding:7px;border-top:1px solid #22344d}.dossier-evidence-row{display:flex;align-items:center;flex-wrap:wrap}.dossier code{font:9px ui-monospace,monospace;color:#aab8ff;overflow-wrap:anywhere}.dossier pre{white-space:pre-wrap;overflow-wrap:anywhere;max-height:180px;overflow:auto;background:#091321;padding:8px;border-radius:5px;font-size:9px;color:#aab9cc;margin:0}.dossier-ref span{font-size:9px;color:#b9c7db}.dossier-note{font-size:10px;line-height:1.6;color:#aab9cc;margin:6px 0}.dossier-warning{color:#f1c777!important;font-size:9px}.dossier-error{padding:10px;border:1px solid #703d4b;background:#311c2a;color:#ffb5c0;border-radius:7px;font-size:11px}.dossier-limits{border:1px dashed #30445e;padding:10px;border-radius:7px;color:#aab9cc;font-size:10px}.dossier-limits ul{padding-left:17px;line-height:1.65}@media(max-width:700px){.dossier-metrics{grid-template-columns:repeat(2,minmax(0,1fr))}.dossier-heading{align-items:flex-start}}
</style>