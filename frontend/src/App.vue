<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

type Capabilities = { implemented: string[]; planned: string[]; note: string };
const apiStatus = ref("Checking");
const capabilities = ref<Capabilities | null>(null);
const sections = [
  { name: "Code Intelligence", detail: "Commit-pinned symbols and cross-layer call paths", state: "Planned" },
  { name: "Requirements", detail: "Atomic claims, observed behavior and approved rules", state: "Planned" },
  { name: "Investigations", detail: "Hypotheses, evidence, counter-evidence and unknowns", state: "Foundation" },
  { name: "Evidence", detail: "Provenance, hashes, lifecycle and source anchors", state: "Foundation" },
  { name: "Patrol", detail: "Scheduled, checkpointed log analysis", state: "Planned" },
  { name: "Conflicts", detail: "Contradictory evidence and correction workflow", state: "Schema" },
];
const implemented = computed(() => capabilities.value?.implemented ?? []);
onMounted(async () => {
  try {
    const health = await fetch("/healthz");
    apiStatus.value = health.ok ? "Online" : "Unavailable";
    const response = await fetch("/api/v1/capabilities");
    if (response.ok) capabilities.value = await response.json() as Capabilities;
  } catch {
    apiStatus.value = "Unavailable";
  }
});
</script>

<template>
  <div class="shell">
    <aside class="sidebar">
      <div class="brand"><span class="brand-mark">T</span><div><strong>TraceRoot</strong><small>ENGINEERING INTELLIGENCE</small></div></div>
      <div class="workspace-label">WORKSPACE</div>
      <nav>
        <a class="active">Overview</a>
        <a>Projects <em>Planned</em></a>
        <a>Code Intelligence <em>Planned</em></a>
        <a>Requirements <em>Planned</em></a>
        <a>Log Explorer <em>Planned</em></a>
        <a>Investigations <em>Planned</em></a>
        <a>Evidence <em>Planned</em></a>
        <a>Conflicts <em>Planned</em></a>
        <a>Patrol <em>Planned</em></a>
      </nav>
      <div class="sidebar-foot">Trust is a system property.<br /><span>Not a model confidence score.</span></div>
    </aside>

    <main class="content">
      <header class="topbar">
        <div><span class="eyebrow">SYSTEM OVERVIEW</span><h1>Engineering knowledge, with evidence.</h1></div>
        <div class="status-pill"><span class="dot" :class="{ online: apiStatus === 'Online' }"></span>API {{ apiStatus }}</div>
      </header>

      <section class="principle">
        <div class="principle-label">TRUST CHARTER / 001</div>
        <h2>Understanding determines what the product can do.<br /><span>Credibility maintenance determines how long it can survive.</span></h2>
        <p>TraceRoot is built to say “I don't know”, make incorrect conclusions cheap to overturn, and prevent its mistakes from becoming organizational facts.</p>
      </section>

      <section class="section-heading"><div><span class="eyebrow">FOUNDATION STATUS</span><h2>Capability map</h2></div><span class="muted">V1 foundation · honest by design</span></section>
      <section class="cards">
        <article v-for="item in sections" :key="item.name" class="capability">
          <div class="capability-top"><span class="mini-icon">{{ item.name.slice(0, 1) }}</span><span class="tag">{{ item.state }}</span></div>
          <h3>{{ item.name }}</h3><p>{{ item.detail }}</p>
        </article>
      </section>

      <section class="bottom-grid">
        <article class="panel">
          <span class="eyebrow">RUNTIME DECLARATION</span><h3>Implemented capabilities</h3>
          <div v-if="implemented.length" class="chips"><span v-for="item in implemented" :key="item">{{ item }}</span></div>
          <p v-else class="muted">Capability declaration unavailable. The UI does not infer implementation from design documents.</p>
        </article>
        <article class="panel">
          <span class="eyebrow">NEXT VALUE SLICE</span><h3>Investigation MVP</h3>
          <p>Start with two historical cases: the logistics bulk owner update and invoice amount recalculation. Build the evidence path before broadening code comprehension.</p>
          <div class="progress-note">NEXT: ES READ-ONLY CONNECTOR + COMMIT-PINNED GIT FORENSICS</div>
        </article>
      </section>
      <footer>TraceRoot AI · Foundation release · Unknown is a valid result.</footer>
    </main>
  </div>
</template>
