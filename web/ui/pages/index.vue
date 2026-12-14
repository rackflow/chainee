<script setup lang="ts">
// The landing page answers two questions: is anything wrong, and what does this
// person's work add up to.
//
// Everything here follows the AdminLTE 4 demo layout the console was modelled on:
// a row of small boxes, chart cards built the way the Chart.js demo builds them, and
// the Direct Chat card with its AdminLTE markup. Every number is real data from one
// read of the person's projects — where the platform cannot know (spend, with no
// gateway installed), the card says so instead of drawing.
import {
  Chart, DoughnutController, BarController, ArcElement, BarElement,
  CategoryScale, LinearScale, Tooltip, Legend,
} from 'chart.js'
import type { Overview } from '~/composables/api'

Chart.register(DoughnutController, BarController, ArcElement, BarElement,
  CategoryScale, LinearScale, Tooltip, Legend)

const api = useApi()

// AdminLTE widgets (card collapse, direct-chat pane) find their elements by class
// at document load; the SPA renders after that, so re-init per mount.
useAdminLTE()

const data = ref<Overview | null>(null)
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    data.value = await api.overview()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)

const projects = computed(() => data.value?.projects ?? [])
const attention = computed(() => data.value?.attention ?? [])
const chats = computed(() => data.value?.chats ?? [])

// the small boxes: totals the row would otherwise make a person count
const totals = computed(() => {
  let agents = 0, repos = 0, people = 0, ready = 0
  for (const p of projects.value) {
    agents += p.agents; repos += p.repositories; people += p.members
    if (p.phase === 'Ready') ready++
  }
  return { agents, repos, people, ready }
})

// the health doughnut: one slice per state across every project. Colour marks an
// exception: Ready is grey, Pending orange, Error red.
const healthCanvas = ref<HTMLCanvasElement | null>(null)
let healthChart: ReturnType<typeof Chart> | null = null
const health = computed(() => {
  const counts = { Ready: 0, Pending: 0, Error: 0 } as Record<string, number>
  for (const p of projects.value) counts[p.phase] = (counts[p.phase] ?? 0) + 1
  return counts
})
watch([health, healthCanvas], () => {
  if (!healthCanvas.value) return
  const labels = ['Ready', 'Pending', 'Error']
  const values = labels.map((l) => health.value[l] ?? 0)
  if (healthChart) healthChart.destroy()
  healthChart = new Chart(healthCanvas.value, {
    type: 'doughnut',
    data: {
      labels,
      datasets: [{
        data: values,
        backgroundColor: ['#adb5bd', '#f1b25b', '#e35d6a'],
        borderWidth: 0,
      }],
    },
    options: {
      plugins: { legend: { position: 'bottom', labels: { boxWidth: 12 } } },
    },
  })
})

// what the projects hold: agents, repositories, members side by side, one bar per
// project. This is the "how big is my work" chart.
const shapeCanvas = ref<HTMLCanvasElement | null>(null)
let shapeChart: ReturnType<typeof Chart> | null = null
watch([projects, shapeCanvas], () => {
  if (!shapeCanvas.value) return
  const names = projects.value.map((p) => p.name)
  if (shapeChart) shapeChart.destroy()
  shapeChart = new Chart(shapeCanvas.value, {
    type: 'bar',
    data: {
      labels: names,
      datasets: [
        { label: 'agents', data: projects.value.map((p) => p.agents), backgroundColor: '#599bd6' },
        { label: 'repositories', data: projects.value.map((p) => p.repositories), backgroundColor: '#8fbf8f' },
        { label: 'members', data: projects.value.map((p) => p.members), backgroundColor: '#c2a3d6' },
      ],
    },
    options: {
      scales: { x: { stacked: true }, y: { stacked: true, ticks: { precision: 0 } } },
      plugins: { legend: { position: 'bottom', labels: { boxWidth: 12 } } },
    },
  })
})

onUnmounted(() => { healthChart?.destroy(); shapeChart?.destroy() })
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Overview</h3></div>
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

      <template v-else-if="data">
        <p v-if="!projects.length" class="text-muted mb-0">
          You are not a member of any project yet.
          <NuxtLink to="/projects">Create one</NuxtLink>.
        </p>

        <template v-else>
          <!-- what needs a person: the exception list first, because that is why the
               page was opened -->
          <div v-if="attention.length" class="notice warn mb-3">
            <table class="table table-sm align-middle mb-0">
              <tbody>
                <tr v-for="a in attention" :key="a.project + a.kind + a.name">
                  <td class="text-nowrap" :class="`phase-${a.phase}`">{{ a.phase }}</td>
                  <td class="text-nowrap">
                    <span class="text-muted small">{{ a.kind }}</span>
                    <span class="mono">{{ a.name }}</span>
                  </td>
                  <td class="small text-muted">{{ a.message }}</td>
                  <td class="text-end"><NuxtLink :to="`/projects/${a.project}`">{{ a.project }}</NuxtLink></td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="text-muted">
            Nothing needs attention across {{ projects.length }} project{{ projects.length === 1 ? '' : 's' }}.
          </p>

          <!-- small boxes: the AdminLTE widget, totals only -->
          <div class="row">
            <div class="col-lg-3 col-6">
              <div class="small-box text-bg-primary">
                <div class="inner"><h3>{{ projects.length }}</h3><p>Projects</p></div>
                <i class="small-box-icon bi bi-collection" aria-hidden="true"></i>
                <NuxtLink to="/projects" class="small-box-footer link-light link-underline-opacity-0 link-underline-opacity-50-hover">
                  More info <i class="bi bi-link-45deg"></i>
                </NuxtLink>
              </div>
            </div>
            <div class="col-lg-3 col-6">
              <div class="small-box text-bg-success">
                <div class="inner"><h3>{{ totals.agents }}</h3><p>Agents</p></div>
                <i class="small-box-icon bi bi-robot" aria-hidden="true"></i>
                <NuxtLink to="/projects" class="small-box-footer link-light link-underline-opacity-0 link-underline-opacity-50-hover">
                  More info <i class="bi bi-link-45deg"></i>
                </NuxtLink>
              </div>
            </div>
            <div class="col-lg-3 col-6">
              <div class="small-box text-bg-warning">
                <div class="inner"><h3>{{ totals.repos }}</h3><p>Repositories</p></div>
                <i class="small-box-icon bi bi-git" aria-hidden="true"></i>
                <NuxtLink to="/projects" class="small-box-footer link-light link-underline-opacity-0 link-underline-opacity-50-hover">
                  More info <i class="bi bi-link-45deg"></i>
                </NuxtLink>
              </div>
            </div>
            <div class="col-lg-3 col-6">
              <div class="small-box text-bg-info">
                <div class="inner"><h3>{{ totals.people }}</h3><p>People</p></div>
                <i class="small-box-icon bi bi-people" aria-hidden="true"></i>
                <NuxtLink to="/projects" class="small-box-footer link-light link-underline-opacity-0 link-underline-opacity-50-hover">
                  More info <i class="bi bi-link-45deg"></i>
                </NuxtLink>
              </div>
            </div>
          </div>

          <div class="row g-3 mt-0">
            <div class="col-lg-4">
              <div class="card h-100">
                <div class="card-header">
                  <h3 class="card-title">Project health</h3>
                  <div class="card-tools">
                    <button type="button" class="btn btn-tool" data-lte-toggle="card-collapse" aria-label="Collapse card">
                      <i class="bi bi-dash-lg"></i>
                    </button>
                  </div>
                </div>
                <div class="card-body">
                  <div class="position-relative" style="height: 260px"><canvas ref="healthCanvas" /></div>
                </div>
              </div>
            </div>
            <div class="col-lg-8">
              <div class="card h-100">
                <div class="card-header">
                  <h3 class="card-title">What the projects hold</h3>
                  <div class="card-tools">
                    <button type="button" class="btn btn-tool" data-lte-toggle="card-collapse" aria-label="Collapse card">
                      <i class="bi bi-dash-lg"></i>
                    </button>
                  </div>
                </div>
                <div class="card-body">
                  <div class="position-relative" style="height: 260px"><canvas ref="shapeCanvas" /></div>
                </div>
              </div>
            </div>
          </div>

          <div class="row g-3 mt-0">
            <!-- Direct Chat: the AdminLTE component markup, wired to a real room -->
            <div class="col-lg-7">
              <div class="card direct-chat direct-chat-primary mb-0">
                <div class="card-header">
                  <h3 class="card-title">Chat with an agent</h3>
                  <div class="card-tools">
                    <span v-if="chats.length" class="badge text-bg-primary">{{ chats.length }}</span>
                    <button type="button" class="btn btn-tool" data-lte-toggle="chat-pane" title="Contacts">
                      <i class="bi bi-chat-text-fill"></i>
                    </button>
                  </div>
                </div>
                <div class="card-body">
                  <p v-if="!chats.length" class="mb-0 text-muted">No room yet.</p>
                  <div v-for="c in chats" :key="c.project + c.room" class="direct-chat-messages" role="log">
                    <div class="direct-chat-msg">
                      <div class="direct-chat-infos clearfix">
                        <span class="direct-chat-name float-start">{{ c.agents?.[0] ?? c.project }}</span>
                        <span class="direct-chat-timestamp float-end">{{ c.alias || c.room }}</span>
                      </div>
                      <div class="direct-chat-text">
                        Room is {{ c.phase === 'Ready' ? 'ready' : c.phase }}.
                        Open it in a client to talk to {{ c.agents?.[0] ?? 'the project' }}.
                      </div>
                    </div>
                    <div class="direct-chat-msg end">
                      <div class="direct-chat-infos clearfix">
                        <span class="direct-chat-name float-end">You</span>
                      </div>
                      <div class="direct-chat-text">
                        <a :href="`https://matrix.to/#/${c.roomId || c.alias || c.room}`" target="_blank" rel="noopener">
                          Open {{ c.project }} room <i class="bi bi-box-arrow-up-right"></i>
                        </a>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <div class="col-lg-5">
              <div class="card">
                <div class="card-header"><h3 class="card-title">Spend</h3></div>
                <div class="card-body">
                  <p class="mb-2 text-muted small">
                    No gateway is installed, so nothing counts tokens yet. The limit
                    each project declared is shown; consumption stays unknown until
                    the gateway exists.
                  </p>
                  <NuxtLink to="/projects" class="btn btn-sm btn-outline-secondary">See declared budgets</NuxtLink>
                </div>
              </div>
            </div>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>
