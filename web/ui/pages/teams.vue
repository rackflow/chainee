<script setup lang="ts">
// Teams: what this person's projects add up to, grouped by the team each project
// belongs to, and the users of the team they choose. A team is a label the platform
// was told about; nothing runs under it yet, so the page shows the shape and marks
// the missing part. The list of teams is the platform's own; the users are read
// from the projects that named each team.
import type { ProjectSummary, Team, UserRow } from '~/composables/api'

const api = useApi()

const projects = ref<ProjectSummary[]>([])
const teams = ref<Team[]>([])
const loading = ref(true)
const loadError = ref('')

// the create-team modal: a team is a tenant, and the person who creates it owns it
const adding = ref(false)
const form = reactive({ name: '', owner: '' })
const formError = ref('')
const formBusy = ref(false)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const o = await api.overview()
    projects.value = o.projects ?? []
    teams.value = await api.teams()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

async function openCreate() {
  formError.value = ''
  if (!form.owner) form.owner = (await api.me()).email
  adding.value = true
}

async function submit() {
  formError.value = ''
  formBusy.value = true
  try {
    await api.addTeam({ ...form })
    Object.assign(form, { name: '' })
    adding.value = false
    await load()
  } catch (e) {
    formError.value = (e as Error).message
  } finally {
    formBusy.value = false
  }
}

onMounted(load)

// the teams, with the projects that answer to each. The platform's own tenant list
// is the source of truth; a team only named by a project appears too, marked as
// such, because the projects the person can see are theirs to see.
const teamRows = computed(() => {
  const byTeam = new Map<string, ProjectSummary[]>()
  for (const p of projects.value) {
    const team = p.team || p.name
    byTeam.set(team, [...(byTeam.get(team) ?? []), p])
  }
  const names = new Set([...teams.value.map((t) => t.name), ...byTeam.keys()])
  return [...names].map((name) => {
    const members = byTeam.get(name) ?? []
    return {
      name,
      members,
      agents: members.reduce((n, m) => n + m.agents, 0),
      people: members.reduce((n, m) => n + m.members, 0),
      ready: members.filter((m) => m.phase === 'Ready').length,
    }
  })
})

const users = ref<UserRow[]>([])

// the team chosen to look at, and its users. A team's users are the people in its
// projects: the directory handles, the role each holds in the project that named
// them, and whether they have signed in yet. Names are read per project, lazily —
// the overview carries counts, the cluster carries people.
const selected = ref<string | null>(null)

// the main page's full list: the people of every project this person can see, read
// from the cluster as they are, lazily the same way the team's users are
const fullUsers = ref<UserRow[]>([])
async function loadFullUsers() {
  const rows: UserRow[] = []
  for (const p of projects.value) {
    const detail = await api.project(p.name).catch(() => null)
    for (const m of detail?.members ?? []) {
      rows.push({ handle: m.handle, role: m.role, phase: m.phase, project: p.name })
    }
  }
  fullUsers.value = rows
}
watch(projects, loadFullUsers, { immediate: true })
const usersLoading = ref(false)
const usersError = ref('')

async function open(team: string) {
  selected.value = team
  usersLoading.value = true
  usersError.value = ''
  users.value = []
  const members = teamRows.value.find((t) => t.name === team)?.members ?? []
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
          <button class="btn btn-sm btn-outline-secondary me-2" :disabled="loading" @click="load">Refresh</button>
          <button class="btn btn-sm btn-primary" @click="openCreate">Create team</button>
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
            <tr v-for="t in teamRows" :key="t.name" class="team-row" role="button" tabindex="0"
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

        <!-- the full users list, on the main page: every person in every project
             this person can see. The handle is the directory's, the role the
             project's, and the phase says whether they have signed in yet. -->
        <div v-if="!selected" class="card mt-4">
          <div class="card-header">
            <h3 class="card-title">Users</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <p v-if="!projects.length" class="p-3 mb-0 text-muted">No user yet.</p>
            <table v-else class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">User</th>
                  <th scope="col">Role</th>
                  <th scope="col">Project</th>
                  <th scope="col">Signed in</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="u in fullUsers" :key="u.project + '/' + u.handle" class="align-middle">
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
      </template>
      <AppModal :open="adding" title="New team" submit="Create" :busy="formBusy"
                @close="adding = false" @submitted="submit">
        <div>
          <label class="form-label small" for="team-name">Name</label>
          <input id="team-name" v-model="form.name" class="form-control form-control-sm" placeholder="core" autofocus required>
          <div class="form-text">Lowercase, and it names the tenant.</div>
        </div>
        <div>
          <label class="form-label small" for="team-owner">Owner</label>
          <input id="team-owner" v-model="form.owner" class="form-control form-control-sm" type="email" required>
          <div class="form-text">Identifies a person: their directory address.</div>
        </div>
        <div v-if="formError" class="notice error small">{{ formError }}</div>
      </AppModal>
    </div>
  </div>
</template>
