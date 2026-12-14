<script setup lang="ts">
// Agents: the whole fleet, cross-project. Each row is one agent as the cluster
// reports it — template, harness, phase — and links to the agent's own page. The
// data comes from the overview the dashboard already reads, so the page is the
// same truth in a different direction: one agent, across projects.
import type { ProjectSummary } from '~/composables/api'

const api = useApi()

const projects = ref<ProjectSummary[]>([])
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    projects.value = (await api.overview()).projects ?? []
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)

// the fleet: one row per project, expanded by the agents it holds. The overview
// carries counts, not names — the names come from each project's own list, read
// lazily as the page renders them, so a person sees the fleet without a click.
type FleetRow = {
  project: string
  name: string
  template: string
  harness: string
  phase: string
}
const fleet = ref<FleetRow[]>([])

async function loadFleet() {
  const rows: FleetRow[] = []
  for (const p of projects.value) {
    const detail = await api.project(p.name).catch(() => null)
    for (const a of detail?.agents ?? []) {
      rows.push({
        project: p.name,
        name: a.name,
        template: a.template,
        harness: a.harness,
        phase: a.phase,
      })
    }
  }
  fleet.value = rows
}

watch(projects, loadFleet, { immediate: true })

const harnessLabel = (h: string) => (h === 'chat' ? 'chat' : h === 'standard' ? 'standard' : h)
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Agents</h3></div>
        <div class="col-sm-6 text-end">
          <button class="btn btn-sm btn-outline-secondary" :disabled="loading" @click="load">Refresh</button>
        </div>
      </div>
    </div>
  </div>

  <div class="app-content">
    <div class="container-fluid">
      <div v-if="loadError" class="notice error mb-3">{{ loadError }}</div>
      <p v-if="loading" class="text-muted">Reading…</p>

      <template v-else>
        <p v-if="!fleet.length && !projects.length" class="text-muted mb-0">
          No project yet. <NuxtLink to="/projects">Create one</NuxtLink> and an agent
          with it.
        </p>

        <table v-else class="table table-sm align-middle">
          <thead>
            <tr>
              <th>Agent</th>
              <th>Project</th>
              <th>Template</th>
              <th>Harness</th>
              <th>Phase</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="a in fleet" :key="a.project + '/' + a.name">
              <td>
                <NuxtLink :to="`/projects/${a.project}/agents/${a.name}`" class="mono">{{ a.name }}</NuxtLink>
              </td>
              <td class="small"><NuxtLink :to="`/projects/${a.project}`" class="mono">{{ a.project }}</NuxtLink></td>
              <td class="small mono">{{ a.template }}</td>
              <td class="small">{{ harnessLabel(a.harness) }}</td>
              <td class="text-nowrap" :class="`phase-${a.phase}`">{{ a.phase }}</td>
            </tr>
          </tbody>
        </table>

        <p v-if="projects.length" class="small text-muted">
          Every agent this person can see, across every project. The phase is the
          cluster's own: a working agent is Ready and earns no colour.
        </p>
      </template>
    </div>
  </div>
</template>
