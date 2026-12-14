<script setup lang="ts">
// One agent: what it is made of, where it runs, and what has been done to it.
//
// The rule layers are the point of the page. The template's are shown marked as
// inherited — the company's word, edited elsewhere — and the agent's own are
// editable here, in order, because a later layer wins. Every change is recorded
// in the project's trail, whoever makes it.
import type { AgentDetail, SpecRef } from '~/composables/api'

const route = useRoute()
const api = useApi()
const project = route.params.name as string
const agent = route.params.agent as string

const detail = ref<AgentDetail | null>(null)
const loading = ref(true)
const error = ref('')
const events = ref<Awaited<ReturnType<typeof api.audit>>>([])

async function load() {
  loading.value = true
  error.value = ''
  try {
    detail.value = await api.agent(project, agent)
    events.value = await api.audit(project).catch(() => [])
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}
onMounted(load)

// the editable copy: a whole-list replace, not a per-layer edit, so the order
// the page shows is the order the agent runs under
const draft = ref<SpecRef[]>([])
const editing = ref(false)

function startEdit() {
  draft.value = JSON.parse(JSON.stringify(detail.value?.specs ?? []))
  editing.value = true
}

async function save() {
  if (!detail.value) return
  error.value = ''
  try {
    detail.value = await api.setAgentSpecs(project, agent, draft.value)
    editing.value = false
    events.value = await api.audit(project).catch(() => [])
  } catch (e) {
    error.value = (e as Error).message
  }
}

function addLayer() {
  draft.value.push({ layer: '', url: '' })
}

function removeLayer(i: number) {
  draft.value.splice(i, 1)
}

const fieldOf = (event: Event, key: 'layer' | 'url' | 'ref' | 'path') =>
  (event.target as HTMLInputElement).value

const when = (at: string) => (at ? new Date(at).toLocaleString() : '')
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6">
          <h3 class="mb-0"><span class="font-monospace">{{ agent }}</span></h3>
          <div class="small text-muted">
            <NuxtLink to="/projects">Overview</NuxtLink> /
            <NuxtLink :to="`/projects/${project}`">{{ project }}</NuxtLink> / {{ agent }}
          </div>
        </div>
        <div class="col-sm-6 text-end">
          <button class="btn btn-sm btn-outline-secondary" :disabled="loading" @click="load">Refresh</button>
        </div>
      </div>
    </div>
  </div>

  <div class="app-content">
    <div class="container-fluid">
      <div v-if="error" class="notice error mb-3">{{ error }}</div>
      <p v-if="loading" class="text-muted">Reading the agent…</p>

      <template v-else-if="detail">
        <div class="row g-3">
          <div class="col-lg-6">
            <div class="card h-100">
              <div class="card-header"><h3 class="card-title mb-0">Build</h3></div>
              <div class="card-body">
                <dl class="row mb-0">
                  <dt class="col-sm-3">behaviour</dt><dd class="col-sm-9 mono">{{ detail.template }}</dd>
                  <dt class="col-sm-3">execution</dt><dd class="col-sm-9 mono">{{ detail.harness }}</dd>
                  <dt class="col-sm-3">state</dt>
                  <dd class="col-sm-9">
                    <span :class="`phase-${detail.phase}`">{{ detail.phase }}</span>
                    <div v-if="detail.message" class="notice warn small mt-1">{{ detail.message }}</div>
                  </dd>
                  <dt class="col-sm-3">revision</dt><dd class="col-sm-9 mono">{{ detail.revision || '—' }}</dd>
                  <dt class="col-sm-3">specs hash</dt><dd class="col-sm-9 mono">{{ detail.specHash || '—' }}</dd>
                  <dt class="col-sm-3">session</dt>
                  <dd class="col-sm-9">{{ detail.sshPort ? `SSH on port ${detail.sshPort}` : '—' }}</dd>
                </dl>
              </div>
            </div>
          </div>

          <div class="col-lg-6">
            <div class="card h-100">
              <div class="card-header d-flex align-items-center">
                <h3 class="card-title mb-0">Rules</h3>
                <button v-if="!editing" class="btn btn-sm btn-outline-primary ms-auto" @click="startEdit">Edit</button>
                <template v-else>
                  <button class="btn btn-sm btn-primary ms-auto" @click="save">Save</button>
                  <button class="btn btn-sm btn-outline-secondary ms-2" @click="editing = false">Cancel</button>
                </template>
              </div>
              <div class="card-body">
                <p class="small text-muted mb-2">In precedence order: a later layer wins.</p>
                <div class="small text-muted mb-1">from the template <span class="text-nowrap">(edited with the template, not here)</span></div>
                <ul class="list-unstyled mb-3">
                  <li v-for="s in detail.templateSpecs" :key="'t' + s.layer + s.path" class="text-muted">
                    <span class="mono">{{ s.layer }}</span><template v-if="s.path"> · {{ s.path }}</template>
                    <span class="text-break"> — {{ s.url }}</span><template v-if="s.ref"> @ {{ s.ref }}</template>
                  </li>
                  <li v-if="!detail.templateSpecs.length" class="text-muted">none</li>
                </ul>

                <div class="small text-muted mb-1">its own</div>
                <ul v-if="!editing" class="list-unstyled mb-0">
                  <li v-for="s in detail.specs" :key="s.layer + s.path">
                    <span class="mono">{{ s.layer }}</span><template v-if="s.path"> · {{ s.path }}</template>
                    <span class="text-break"> — {{ s.url }}</span><template v-if="s.ref"> @ {{ s.ref }}</template>
                  </li>
                  <li v-if="!detail.specs.length" class="text-muted">none: the template's behaviour alone</li>
                </ul>
                <template v-else>
                  <div v-for="(s, i) in draft" :key="i" class="row g-2 align-items-end mb-2">
                    <div class="col-4">
                      <input class="form-control form-control-sm" :value="s.layer" placeholder="layer name"
                             @change="s.layer = fieldOf($event, 'layer')">
                    </div>
                    <div class="col-8">
                      <input class="form-control form-control-sm" :value="s.url" placeholder="ssh://git@…"
                             @change="s.url = fieldOf($event, 'url')">
                    </div>
                    <div class="col-4">
                      <input class="form-control form-control-sm" :value="s.ref ?? ''" placeholder="ref (main)"
                             @change="s.ref = fieldOf($event, 'ref')">
                    </div>
                    <div class="col-6">
                      <input class="form-control form-control-sm" :value="s.path ?? ''" placeholder="subdirectory"
                             @change="s.path = fieldOf($event, 'path')">
                    </div>
                    <div class="col-2 text-end">
                      <button class="btn btn-sm btn-outline-danger py-0" :aria-label="`Remove layer ${s.layer || i + 1}`"
                              @click="removeLayer(i)">×</button>
                    </div>
                  </div>
                  <button class="btn btn-sm btn-outline-secondary" @click="addLayer">Add a layer</button>
                  <p class="small text-muted mb-0 mt-2">
                    Saving replaces the whole list and rolls the agent: the specs are re-resolved and the workload restarts on the new rules.
                  </p>
                </template>
              </div>
            </div>
          </div>

          <div class="col-12">
            <div class="card">
              <div class="card-header"><h3 class="card-title mb-0">Trail</h3></div>
              <div class="card-body p-0">
                <p v-if="!events.length" class="p-3 mb-0 text-muted">Nothing recorded yet.</p>
                <table v-else class="table table-sm mb-0">
                  <thead><tr><th>When</th><th>Who</th><th>Did</th><th>To</th><th>What</th></tr></thead>
                  <tbody>
                    <tr v-for="(e, i) in events" :key="i">
                      <td class="text-nowrap small">{{ when(e.at) }}</td>
                      <td class="small">{{ e.who }}</td>
                      <td><span class="badge text-bg-light">{{ e.action }}</span></td>
                      <td><span class="text-muted small">{{ e.kind }}</span> <span class="mono">{{ e.name }}</span></td>
                      <td class="small text-muted">{{ e.details }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>
