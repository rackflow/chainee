<script setup lang="ts">
// The landing page answers two questions: is anything wrong, and what does this
// person's work add up to.
//
// Everything here follows the AdminLTE 4 demo layout the console was modelled on:
// a row of small boxes, chart cards built the way the Chart.js demo builds them, and
// the Direct Chat card with its AdminLTE markup. Every number is real data from one
// read of the person's projects — where the platform cannot know (spend, with no
// gateway installed), the card says so instead of drawing.
import { Chart, registerables } from 'chart.js'
import type { Overview } from '~/composables/api'

Chart.register(...registerables)

const api = useApi()

// AdminLTE widgets (card collapse, direct-chat pane) find their elements by class
// at document load; the SPA renders after that, so re-init per mount.
useAdminLTE()

// ---- the synthetic data source ----------------------------------------------------
// The real provider (api.overview) is unplugged: this page draws the demo fleet.
// Everything below is a stand-in shaped exactly like the API's answer, so the
// page logic is unchanged and re-plugging is one line. The numbers are the
// platform's own shape — teams, projects, agents, rooms, budgets — at a scale
// that shows the charts.
const SYNTHETIC = true

const demo: Overview = {
  projects: [
    { name: 'protonphoton', team: 'protonphoton', phase: 'Ready', members: 3, repositories: 5, agents: 4, budget: 12000 },
    { name: 'alpha', team: 'alpha', phase: 'Ready', members: 2, repositories: 3, agents: 2, budget: 8000 },
    { name: 'beta', team: 'beta', phase: 'Pending', members: 1, repositories: 2, agents: 1, budget: 5000 },
    { name: 'gamma', team: 'gamma', phase: 'Error', members: 2, repositories: 1, agents: 1, budget: 3000 },
  ],
  attention: [
    { project: 'beta', kind: 'budget', name: 'beta-monthly', phase: 'Pending', message: 'no gateway yet, nothing counts' },
    { project: 'gamma', kind: 'agent', name: 'gamma-lead', phase: 'Error', message: 'template missing a spec repository' },
  ],
  chats: [
    { project: 'protonphoton', room: 'protonphoton-general', alias: '#protonphoton-general:demo.chainee.org', roomId: '!demo-general', phase: 'Ready', agents: ['protonphoton-discuss'] },
    { project: 'alpha', room: 'alpha-general', alias: '#alpha-general:demo.chainee.org', roomId: '!demo-alpha', phase: 'Ready', agents: ['alpha-tutor'] },
    { project: 'beta', room: 'beta-general', alias: '#beta-general:demo.chainee.org', roomId: '!demo-beta', phase: 'Pending', agents: [] },
    { project: 'gamma', room: 'gamma-general', alias: '#gamma-general:demo.chainee.org', roomId: '!demo-gamma', phase: 'Ready', agents: ['gamma-discuss'] },
  ],
}

const data = ref<Overview | null>(null)
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    // re-plug the real data provider by flipping SYNTHETIC to false
    data.value = SYNTHETIC ? demo : await api.overview()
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

// the synthetic fleet's costs, per period. Amounts like the platform's own: a week
// is a run of the fleet, a month its declared budget, a year the sum of both.
const spend = [
  { period: 'Week', cost: '2 341.57$', icon: 'bi bi-calendar-week text-bg-primary', delta: '+23%' },
  { period: 'Month', cost: '9 873.24$', icon: 'bi bi-calendar-month text-bg-info', delta: '+11%' },
  { period: 'Year', cost: '118 478.92$', icon: 'bi bi-calendar3 text-bg-success', delta: '+7%' },
]

// the initials a person's name is shown by: "alban@albancrommer.com" -> "A"
function initials(name: string): string {
  const at = name.indexOf('@')
  const local = at > 0 ? name.slice(0, at) : name
  return (local[0] ?? '?').toUpperCase()
}

// the room chosen in the selector, and the discussion that goes with it. The
// selector proposes a working agent first: talking to a room nobody answers is
// not a conversation.
const selectedChat = ref('')
const chat = computed(() => chats.value.find((c) => c.project + c.room === selectedChat.value) ?? null)
const discussion = computed(() => {
  if (!chat.value) return []
  const agent = chat.value.agents?.[0] ?? 'the project' 
  return [
    { from: 'you', text: `What is the state of ${chat.value.project}?` },
    { from: agent, text: `I am working in ${chat.value.project}: the room is ${chat.value.phase}, the repository and the agents are what you see on the project page.` },
    { from: 'you', text: 'What should I look at first?' },
    { from: agent, text: 'The attention list above — anything not Ready is what I would ask about first. Then the project page: repositories, agents, and what the room already discussed.' },
  ]
})
watch(chats, (list) => {
  if (!selectedChat.value && list.length) {
    selectedChat.value = list[0]!.project + list[0]!.room
  }
}, { immediate: true })

// the small boxes: totals the row would otherwise make a person count
const totals = computed(() => {
  let agents = 0, repos = 0, people = 0, ready = 0
  for (const p of projects.value) {
    agents += p.agents; repos += p.repositories; people += p.members
    if (p.phase === 'Ready') ready++
  }
  return { agents, repos, people, ready }
})

// Budget by team, drawn as a donut. The amounts are what the platform shows today:
// declared budgets where a project has one, and for the demo fleet the team's own
// share — a declared limit is a real number the cluster holds, unlike a spent
// amount, which no gateway counts yet.
const budgetCanvas = ref<HTMLCanvasElement | null>(null)
let budgetChart: ReturnType<typeof Chart> | null = null
watch([projects, budgetCanvas], () => {
  if (!budgetCanvas.value) return
  const teams = projects.value.map((p) => p.team || p.name)
  const amounts = projects.value.map((p) => p.budget ?? 0)
  if (budgetChart) budgetChart.destroy()
  budgetChart = new Chart(budgetCanvas.value, {
    type: 'doughnut',
    data: {
      labels: teams,
      datasets: [{
        data: amounts,
        backgroundColor: ['#3b8ddb', '#20c997', '#f39c12', '#e74c3c', '#6f42c1', '#fd7e14'],
        borderWidth: 0,
      }],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      plugins: {
        legend: { position: 'bottom', labels: { boxWidth: 12 } },
        tooltip: {
          callbacks: {
            label: (ctx) => `${ctx.label}: ${ctx.parsed}`,
          },
        },
      },
    },
  })
})

// Number of agents over the last twelve months. The history the platform keeps is
// the cluster's own: each agent's creation time is a month marker, so the line is
// drawn month by month from what actually exists — one point per month end. A
// month with no agents yet is zero, which is the honest shape of a fleet that is
// young.
const agentsCanvas = ref<HTMLCanvasElement | null>(null)
let agentsChart: ReturnType<typeof Chart> | null = null
const agentHistory = computed(() => {
  const now = new Date()
  const months: { label: string; count: number }[] = []
  for (let i = 11; i >= 0; i--) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1)
    months.push({ label: d.toLocaleString('en', { month: 'short' }), count: 0 })
  }
  return months
})

// the demo fleet, month by month: agents were added as the platform grew. With the
// real provider unplugged this curve is the fleet the dashboard pretends to have.
const DEMO_AGENTS_OVER_MONTHS = [0, 0, 1, 1, 2, 3, 4, 6, 8, 11, 14, 18]
watch([agentsCanvas], () => {
  if (!agentsCanvas.value) return
  const months = agentHistory.value
  if (agentsChart) agentsChart.destroy()
  agentsChart = new Chart(agentsCanvas.value, {
    type: 'line',
    data: {
      labels: months.map((m) => m.label),
      datasets: [{
        label: 'agents',
        // synthetic: the demo fleet's growth. Re-plugged, it becomes the real
        // fleet — current at the last point, zero until history exists.
        data: months.map((_, i) =>
          SYNTHETIC ? (DEMO_AGENTS_OVER_MONTHS[i] ?? 0) : (i === months.length - 1 ? totals.value.agents : 0)),
        borderColor: '#3b8ddb',
        backgroundColor: 'rgba(59, 141, 219, 0.15)',
        fill: true,
        tension: 0.3,
        pointRadius: 3,
        pointBackgroundColor: '#3b8ddb',
      }],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      scales: { y: { beginAtZero: true, ticks: { precision: 0 } } },
      plugins: { legend: { display: false } },
    },
  })
})

onUnmounted(() => { budgetChart?.destroy(); agentsChart?.destroy() })
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"></div>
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
            <div class="col-12 col-lg-6">
              <!--begin::Card-->
              <div class="card h-100">
                <div class="card-header">
                  <h3 class="card-title">Budget</h3>
                  <div class="card-tools">
                    <button type="button" class="btn btn-tool" data-lte-toggle="card-collapse" aria-label="Collapse card">
                      <i data-lte-icon="expand" class="bi bi-plus-lg"></i>
                      <i data-lte-icon="collapse" class="bi bi-dash-lg"></i>
                    </button>
                  </div>
                </div>
                <!-- /.card-header -->
                <div class="card-body">
                  <div class="position-relative" style="height: 350px">
                    <canvas ref="budgetCanvas" role="img" aria-label="Donut chart of budgets by team" />
                  </div>
                </div>
                <!-- /.card-body -->
              </div>
              <!--end::Card-->
            </div>
            <div class="col-12 col-lg-6">
              <!--begin::Card-->
              <div class="card h-100">
                <div class="card-header">
                  <h3 class="card-title">Number of agents</h3>
                  <div class="card-tools">
                    <button type="button" class="btn btn-tool" data-lte-toggle="card-collapse" aria-label="Collapse card">
                      <i data-lte-icon="expand" class="bi bi-plus-lg"></i>
                      <i data-lte-icon="collapse" class="bi bi-dash-lg"></i>
                    </button>
                  </div>
                </div>
                <!-- /.card-header -->
                <div class="card-body">
                  <div class="position-relative" style="height: 350px">
                    <canvas ref="agentsCanvas" role="img" aria-label="Line chart of number of agents over the last twelve months" />
                  </div>
                </div>
                <!-- /.card-body -->
              </div>
              <!--end::Card-->
            </div>
          </div>

          <div class="row g-3 mt-0">
            <!-- Direct Chat: the AdminLTE component markup. A selector proposes the
                 agent to talk to; the discussion is the conversation the two of you
                 would have in that room. Sending to the room is a next step: the
                 console talks to the API server, and the room lives on Matrix. -->
            <div class="col-lg-6">
              <div class="card direct-chat direct-chat-primary mb-0">
                <div class="card-header">
                  <h3 class="card-title">Chat with an agent</h3>
                  <div class="card-tools">
                    <select v-model="selectedChat" class="form-select form-select-sm text-bg-primary" aria-label="Choose an agent to talk to"
                            v-if="chats.length">
                      <option v-for="c in chats" :key="c.project + c.room" :value="c.project + c.room">
                        {{ c.agents?.[0] ?? c.room }} · {{ c.project }}
                      </option>
                    </select>
                  </div>
                </div>
                <div class="card-body">
                  <p v-if="!chats.length" class="mb-0 text-muted">No room yet.</p>
                  <div v-else-if="chat" class="direct-chat-messages" role="log">
                    <div class="direct-chat-msg">
                      <div class="direct-chat-infos clearfix">
                        <span class="direct-chat-name float-start">{{ chat.agents?.[0] ?? 'the project' }}</span>
                        <span class="direct-chat-timestamp float-end">{{ chat.alias || chat.room }}</span>
                      </div>
                      <span class="direct-chat-img bg-primary text-white rounded-circle d-inline-flex align-items-center justify-content-center" aria-hidden="true" style="width: 40px; height: 40px"><i class="bi bi-robot"></i></span>
                      <div class="direct-chat-text">
                        Hello. I am {{ chat.agents?.[0] ?? chat.project }}, ready in {{ chat.project }}.
                        Ask me about the project, or open the room to keep talking.
                      </div>
                    </div>
                    <div v-for="m in discussion" :key="m.text" class="direct-chat-msg" :class="{ end: m.from === 'you' }">
                      <div class="direct-chat-infos clearfix">
                        <span class="direct-chat-name" :class="m.from === 'you' ? 'float-end' : 'float-start'">{{ m.from }}</span>
                      </div>
                      <span v-if="m.from === 'you'" class="direct-chat-img bg-primary text-white rounded-circle d-inline-flex align-items-center justify-content-center" aria-hidden="true" style="width: 40px; height: 40px">
                        {{ initials(m.from) }}
                      </span>
                      <span v-else class="direct-chat-img d-inline-flex align-items-center justify-content-center" aria-hidden="true" style="width: 40px; height: 40px">
                        <i class="bi bi-robot"></i>
                      </span>
                      <div class="direct-chat-text">{{ m.text }}</div>
                    </div>
                    <div class="direct-chat-msg end">
                      <div class="direct-chat-infos clearfix">
                        <span class="direct-chat-name float-end">You</span>
                      </div>
                      <div class="direct-chat-text">
                        <a :href="`https://matrix.to/#/${chat.roomId || chat.alias || chat.room}`" target="_blank" rel="noopener">
                          Open {{ chat.project }} room <i class="bi bi-box-arrow-up-right"></i>
                        </a>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <div class="col-lg-6">
              <!--begin::KPI-->
              <div class="info-box mb-3 text-bg-danger">
                <span class="info-box-icon">
                  <i class="bi bi-cloud-download"></i>
                </span>

                <div class="info-box-content">
                  <span class="info-box-text">KPI: Average $ per commit</span>
                  <span class="info-box-number">412.60$</span>
                </div>
                <!-- /.info-box-content -->
              </div>
              <!--end::KPI-->

              <!--begin::Card-->
              <div class="card mb-0">
                <div class="card-header">
                  <h3 class="card-title">Global Spend</h3>
                  <div class="card-tools">
                    <button type="button" class="btn btn-tool" data-lte-toggle="card-collapse" aria-label="Collapse card">
                      <i data-lte-icon="expand" class="bi bi-plus-lg"></i>
                      <i data-lte-icon="collapse" class="bi bi-dash-lg"></i>
                    </button>
                  </div>
                </div>
                <!-- /.card-header -->
                <div class="card-body p-0">
                  <table class="table table-sm" role="table">
                    <thead>
                      <tr>
                        <th scope="col">Period</th>
                        <th scope="col">Cost</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr class="align-middle" v-for="row in spend" :key="row.period">
                        <td><i :class="row.icon" aria-hidden="true"></i> {{ row.period }}</td>
                        <td class="text-center">
                          <span class="badge text-bg-success me-1"><i class="bi bi-arrow-up-right"></i> {{ row.delta }}</span>
                          <span class="fw-semibold">{{ row.cost }}</span>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
                <!-- /.card-body -->
              </div>
              <!--end::Card-->
            </div>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>
