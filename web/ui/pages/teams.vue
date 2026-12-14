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

        <table v-else class="table table-sm align-middle">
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
            <tr v-for="t in teams" :key="t.name">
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

        <p class="small text-muted">
          A team groups projects under one name. Nothing runs under a team yet:
          budgets, templates and members are per project.
        </p>
      </template>
    </div>
  </div>
</template>
