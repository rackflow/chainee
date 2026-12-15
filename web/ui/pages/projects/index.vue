<script setup lang="ts">
// Projects: what this person is a member of, and the two things they can do to that
// list — add one, remove one.
import type { ProjectSummary } from '~/composables/api'

const api = useApi()

const projects = ref<ProjectSummary[]>([])
const loading = ref(true)
const loadError = ref('')

const adding = ref(false)
const form = reactive({ name: '', team: '', owner: '' })
const formError = ref('')
const formBusy = ref(false)

const confirming = ref<string | null>(null)
const deleteBusy = ref(false)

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

async function open() {
  formError.value = ''
  if (!form.owner) form.owner = (await api.me()).email
  adding.value = true
}

async function submit() {
  formError.value = ''
  formBusy.value = true
  try {
    await api.addProject({ ...form })
    Object.assign(form, { name: '', team: '' })
    adding.value = false
    await load()
  } catch (e) {
    formError.value = (e as Error).message
  } finally {
    formBusy.value = false
  }
}

// two steps, because removing a project is not undoable from here
async function remove(name: string) {
  if (confirming.value !== name) {
    confirming.value = name
    return
  }
  deleteBusy.value = true
  try {
    await api.removeProject(name)
    confirming.value = null
    await load()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    deleteBusy.value = false
  }
}

onMounted(load)

// the toolbar's filter state: search text and status, both client-side, because
// the list is small and the filter is a view, not a query
const query = ref('')
const status = ref('')

const readyCount = computed(() => projects.value.filter((p) => p.phase === 'Ready').length)
const pendingCount = computed(() => projects.value.filter((p) => p.phase === 'Pending').length)
const agentCount = computed(() => projects.value.reduce((n, p) => n + p.agents, 0))

const filtered = computed(() => projects.value.filter((p) => {
  const q = query.value.trim().toLowerCase()
  const matchQuery = !q || p.name.toLowerCase().includes(q) || p.team.toLowerCase().includes(q)
  const matchStatus = !status.value || p.phase === status.value
  return matchQuery && matchStatus
}))

// a project's progress is its readiness: Ready is the whole, Pending the middle,
// Error the broken. The bar shows the project's own state, not an invented number.
const progress = (p: ProjectSummary): string => {
  if (p.phase === 'Ready') return '100%'
  if (p.phase === 'Pending') return '50%'
  return '15%'
}
const progressValue = (p: ProjectSummary): number => (p.phase === 'Ready' ? 100 : p.phase === 'Pending' ? 50 : 15)
const progressClass = (p: ProjectSummary): string =>
  p.phase === 'Ready' ? 'bg-success' : p.phase === 'Pending' ? 'bg-warning' : 'bg-danger'
const statusClass = (phase: string): string =>
  phase === 'Ready' ? 'text-bg-success' : phase === 'Pending' ? 'text-bg-warning' : 'text-bg-danger'
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Projects</h3></div>
        <div class="col-sm-6 text-end">
          <button class="btn btn-sm btn-outline-secondary me-2" :disabled="loading" @click="load">Refresh</button>
          <button class="btn btn-sm btn-primary" @click="open">New project</button>
        </div>
      </div>
    </div>
  </div>

  <div class="app-content">
    <div class="container-fluid">
      <div v-if="loadError" class="notice error mb-3">{{ loadError }}</div>
      <p v-if="loading" class="text-muted">Reading…</p>

      <template v-else>
        <p v-if="!projects.length" class="text-muted mb-0">You are not a member of any project yet.</p>

        <template v-else>
          <!-- Summary cards: what the projects add up to, as the AdminLTE demo draws
               them — a number per card, the state where it is a state -->
          <div class="row g-3 mb-3">
            <div class="col-md-3 col-6">
              <div class="card h-100">
                <div class="card-body">
                  <p class="text-secondary small mb-1">Projects</p>
                  <h3 class="mb-0 fw-bold">{{ projects.length }}</h3>
                </div>
              </div>
            </div>
            <div class="col-md-3 col-6">
              <div class="card h-100">
                <div class="card-body">
                  <p class="text-secondary small mb-1">Ready</p>
                  <h3 class="mb-0 fw-bold text-success">{{ readyCount }}</h3>
                </div>
              </div>
            </div>
            <div class="col-md-3 col-6">
              <div class="card h-100">
                <div class="card-body">
                  <p class="text-secondary small mb-1">Pending</p>
                  <h3 class="mb-0 fw-bold text-warning">{{ pendingCount }}</h3>
                </div>
              </div>
            </div>
            <div class="col-md-3 col-6">
              <div class="card h-100">
                <div class="card-body">
                  <p class="text-secondary small mb-1">Agents</p>
                  <h3 class="mb-0 fw-bold">{{ agentCount }}</h3>
                </div>
              </div>
            </div>
          </div>

          <!-- Toolbar: search, filter, and the add that was here before -->
          <div class="card">
            <div class="card-header d-flex flex-wrap gap-2 align-items-center">
              <h3 class="card-title mb-0 me-auto">All projects</h3>
              <div class="input-group input-group-sm" style="width: 16rem">
                <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
                <input v-model="query" type="search" class="form-control" placeholder="Search projects…" aria-label="Search projects">
              </div>
              <select v-model="status" class="form-select form-select-sm" style="width: 10rem" aria-label="Filter by status">
                <option value="">All statuses</option>
                <option value="Ready">Ready</option>
                <option value="Pending">Pending</option>
                <option value="Error">Error</option>
              </select>
              <button class="btn btn-primary btn-sm" type="button" @click="open">
                <i class="bi bi-plus-lg me-1" aria-hidden="true"></i> New project
              </button>
            </div>
            <div class="card-body p-0">
              <div class="table-responsive">
                <table class="table align-middle mb-0">
                  <thead>
                    <tr>
                      <th>Project</th>
                      <th>Status</th>
                      <th>Progress</th>
                      <th>Team</th>
                      <th class="text-end">People</th>
                      <th class="text-end">Agents</th>
                      <th class="text-end">Repositories</th>
                      <th class="text-end">Actions</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="p in filtered" :key="p.name">
                      <td>
                        <NuxtLink :to="`/projects/${p.name}`" class="fw-semibold text-decoration-none mono">{{ p.name }}</NuxtLink>
                        <div class="small text-secondary">{{ p.team }}</div>
                      </td>
                      <td>
                        <span class="badge" :class="statusClass(p.phase)">{{ p.phase }}</span>
                      </td>
                      <td style="min-width: 8rem">
                        <div class="d-flex align-items-center gap-2">
                          <div class="progress flex-grow-1" style="height: 6px">
                            <div class="progress-bar" :class="progressClass(p.phase)" role="progressbar"
                                 :style="{ width: progress(p) }" :aria-valuenow="progressValue(p)" aria-valuemin="0" aria-valuemax="100"></div>
                          </div>
                          <small class="text-secondary" style="min-width: 2.25rem">{{ progress(p) }}</small>
                        </div>
                      </td>
                      <td class="small">{{ p.team }}</td>
                      <td class="text-end">{{ p.members }}</td>
                      <td class="text-end">{{ p.agents }}</td>
                      <td class="text-end">{{ p.repositories }}</td>
                      <td class="text-end">
                        <div class="btn-group btn-group-sm">
                          <button class="btn btn-outline-secondary" type="button" title="View"
                                  @click="$router.push(`/projects/${p.name}`)">
                            <i class="bi bi-eye" aria-hidden="true"></i>
                          </button>
                          <button class="btn btn-outline-danger" type="button"
                                  :title="confirming === p.name ? `Confirm removing ${p.name}` : `Remove ${p.name}`"
                                  :disabled="deleteBusy" @click="remove(p.name)">
                            <i class="bi bi-trash" aria-hidden="true"></i>
                          </button>
                        </div>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </template>

      </template>

      <AppModal :open="adding" title="New project" submit="Create" :busy="formBusy"
                @close="adding = false" @submitted="submit">
        <div>
          <label class="form-label small" for="name">Name</label>
          <input id="name" v-model="form.name" class="form-control form-control-sm" placeholder="billing" autofocus required>
          <div class="form-text">Lowercase, and it becomes the namespace.</div>
        </div>
        <div>
          <label class="form-label small" for="team">Team</label>
          <input id="team" v-model="form.team" class="form-control form-control-sm" placeholder="payments" required>
        </div>
        <div>
          <label class="form-label small" for="owner">Owner</label>
          <input id="owner" v-model="form.owner" class="form-control form-control-sm" type="email" required>
          <div class="form-text">Identifies a person: their directory address.</div>
        </div>
        <div v-if="formError" class="notice error small">{{ formError }}</div>
      </AppModal>
    </div>
  </div>
</template>
