<script setup lang="ts">
// Teams: what this person's projects add up to, grouped by the team each project
// belongs to. A team is a label the platform was told about; nothing runs under it
// yet, so the page shows the shape and marks the missing part.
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

// the teams, with the projects that answer to each
const teams = computed(() => {
  const byTeam = new Map<string, ProjectSummary[]>()
  for (const p of projects.value) {
    const team = p.team || p.name
    byTeam.set(team, [...(byTeam.get(team) ?? []), p])
  }
  return [...byTeam.entries()].map(([name, members]) => ({
    name,
    members,
    agents: members.reduce((n, m) => n + m.agents, 0),
    people: members.reduce((n, m) => n + m.members, 0),
    ready: members.filter((m) => m.phase === 'Ready').length,
  }))
})

// the team chosen to look at, and its users. A team's users are the people in its
// projects: the directory handles, the role each holds in the project that named
// them, and whether they have signed in yet. Names are read per project, lazily —
// the overview carries counts, the cluster carries people.
type UserRow = {
  handle: string
  role: string
  phase: string
  project: string
}
const selected = ref<string | null>(null)
const users = ref<UserRow[]>([])
const usersLoading = ref(false)
const usersError = ref('')

async function open(team: string) {
  selected.value = team
  usersLoading.value = true
  usersError.value = ''
  users.value = []
  const members = teams.value.find((t) => t.name === team)?.members ?? []
  const rows: UserRow[] = []
  for (const m of members) {
    const detail = await api.project(m.name).catch(() => null)
    for (const person of detail?.members ?? []) {
      rows.push({
        handle: person.handle,
        role: person.role,
        phase: person.phase,
        project: m.name,
      })
    }
  }
  users.value = rows
  usersLoading.value = false
}

function close() {
  selected.value = null
  users.value = []
}

// the row click is the entry; the watcher keeps the card honest if the selection
// is ever set from elsewhere
watch(selected, (t) => { if (t) open(t) })
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Teams</h3></div>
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
        <p v-if="!teams.length" class="text-muted mb-0">
          You are not a member of any project yet.
          <NuxtLink to="/projects">Create one</NuxtLink>.
        </p>

        <!-- the team's users, when one is chosen: one user per line, the handle
             the directory knows them by, the role they hold, and the project that
             named them -->
        <div v-if="selected" class="card mb-4">
          <div class="card-header">
            <h3 class="card-title">
              {{ selected }} — users
              <button type="button" class="btn btn-tool float-end" aria-label="Back to teams"
                      @click="close"><i class="bi bi-x-lg"></i></button>
            </h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <p v-if="usersLoading" class="p-3 mb-0 text-muted">Reading…</p>
            <p v-else-if="usersError" class="p-3 mb-0 notice error">{{ usersError }}</p>
            <p v-else-if="!users.length" class="p-3 mb-0 text-muted">No user yet.</p>
            <table v-else class="table table-sm align-middle" role="table">
              <thead>
                <tr>
                  <th scope="col">User</th>
                  <th scope="col">Role</th>
                  <th scope="col">Project</th>
                  <th scope="col">Signed in</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="u in users" :key="u.project + '/' + u.handle" class="align-middle">
                  <td class="mono">{{ u.handle }}</td>
                  <td class="small">{{ u.role }}</td>
                  <td class="small"><NuxtLink :to="`/projects/${u.project}`" class="mono">{{ u.project }}</NuxtLink></td>
                  <td class="text-nowrap" :class="`phase-${u.phase}`">{{ u.phase }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- /.card-body -->
        </div>

        <table v-if="!selected" class="table table-sm align-middle">
          <thead>
            <tr>
              <th>Team</th>
              <th class="text-end">Projects</th>
              <th class="text-end">Ready</th>
              <th class="text-end">Agents</th>
              <th class="text-end">People</th>
              <th>Projects</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="t in teams" :key="t.name" class="team-row" role="button" tabindex="0"
                @click="open(t.name)" @keyup.enter="open(t.name)">
              <td class="fw-semibold">{{ t.name }}</td>
              <td class="text-end">{{ t.members.length }}</td>
              <td class="text-end" :class="`phase-${t.ready === t.members.length ? 'Ready' : 'Pending'}`">
                {{ t.ready }}/{{ t.members.length }}
              </td>
              <td class="text-end">{{ t.agents }}</td>
              <td class="text-end">{{ t.people }}</td>
              <td class="small">
                <NuxtLink v-for="m in t.members" :key="m.name" :to="`/projects/${m.name}`" class="mono me-2">
                  {{ m.name }}
                </NuxtLink>
              </td>
            </tr>
          </tbody>
        </table>

        <p v-if="!selected" class="small text-muted">
          A team groups projects under one name. Click a team to see its users.
          Nothing runs under a team yet: budgets, templates and members are per project.
        </p>
      </template>
    </div>
  </div>
</template>
