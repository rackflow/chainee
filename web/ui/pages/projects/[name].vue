<script setup lang="ts">
// One project: what it is, and what lives in its namespace.
//
// There is no separate call per section and no client-side filtering: the server
// reads the namespace once, as this person, and this page lays it out.
import type { Catalog, ProjectDetail } from '~/composables/api'

const route = useRoute()
const api = useApi()

const name = computed(() => String(route.params.name))
const detail = ref<ProjectDetail | null>(null)
const catalog = ref<Catalog | null>(null)
const loading = ref(true)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    detail.value = await api.project(name.value)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  // the catalogue is the platform's own menu, not this project's data, so it is read
  // once and does not need reloading when a project changes
  catalog.value = await api.catalog().catch(() => null)
  await load()
})

const empty = (rows: unknown[] | null | undefined) => !rows || rows.length === 0
</script>

<template>
  <!-- the agent page is a child route of this one: it renders in the outlet below
       and shows its own header; on the project route itself the outlet is empty
       and the project content fills the page -->
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row">
        <div class="col-sm-6">
          <h3 class="mb-0 font-monospace">{{ name }}</h3>
        </div>
        <div class="col-sm-6">
          <ol class="breadcrumb float-sm-end mb-0">
            <li class="breadcrumb-item"><NuxtLink to="/">Overview</NuxtLink></li>
            <li class="breadcrumb-item active">{{ name }}</li>
          </ol>
        </div>
      </div>
    </div>
  </div>
  <NuxtPage />
  <div v-if="route.name === 'projects-name'" class="app-content">
  <div class="container-fluid">
  <div class="row">
    <div class="col-12">

      <div v-if="error" class="notice error">{{ error }}</div>
      <p v-else-if="loading" class="text-muted">Reading the namespace…</p>

      <template v-else-if="detail">
        <div class="card card-outline" :class="detail.project.phase === 'Ready' ? '' : 'card-warning'">
          <div class="card-header">
            <h3 class="card-title mb-0">
              <span class="font-monospace">{{ detail.project.name }}</span>
              <span v-if="detail.project.phase !== 'Ready'" class="ms-2" :class="`phase-${detail.project.phase}`">
                {{ detail.project.phase }}
              </span>
            </h3>
          </div>
          <div class="card-body">
            <dl class="row mb-0">
              <dt class="col-sm-2">team</dt><dd class="col-sm-10">{{ detail.project.team }}</dd>
              <dt class="col-sm-2">owner</dt><dd class="col-sm-10 font-monospace">{{ detail.project.owner }}</dd>
              <dd v-if="detail.project.message" class="col-12"><div class="notice warn small">{{ detail.project.message }}</div></dd>
            </dl>
          </div>
        </div>

        <div class="row g-3">
          <div class="col-lg-6">
            <PeopleCard :project="name" :members="detail.members" @changed="load" />
          </div>
          <div class="col-lg-6">
            <AgentsCard :project="name" :agents="detail.agents" :capabilities="detail.capabilities"
                        :catalog="catalog" @changed="load" />
          </div>
          <div class="col-12">
            <RepositoriesCard :project="name" :repositories="detail.repositories" @changed="load" />
          </div>
          <div class="col-lg-6">
            <BudgetsCard :project="name" :budgets="detail.budgets" @changed="load" />
          </div>
          <div class="col-lg-6">
            <div class="card h-100">
              <div class="card-header"><h3 class="card-title">Rooms</h3>
                <div class="card-tools small text-muted">{{ detail.rooms?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.rooms)" class="p-3 mb-0 text-muted">No room yet.</p>
                <ul v-else class="list-group list-group-flush">
                  <li v-for="r in detail.rooms ?? []" :key="r.name" class="list-group-item d-flex justify-content-between">
                    <span class="font-monospace small">{{ r.alias || r.name }}</span>
                    <span class="small"><span :class="`phase-${r.phase}`">{{ r.phase }}</span> · {{ r.invited }} invited</span>
                  </li>
                </ul>
              </div>
            </div>
          </div>
          <div class="col-12">
            <div class="card">
              <div class="card-header"><h3 class="card-title">Capabilities</h3>
                <div class="card-tools small text-muted">{{ detail.capabilities?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.capabilities)" class="p-3 mb-0 text-muted">No capability declared.</p>
                <table v-else class="table table-sm mb-0">
                  <thead><tr><th>Name</th><th>Content</th><th>State</th></tr></thead>
                  <tbody>
                    <tr v-for="cap in detail.capabilities ?? []" :key="cap.name">
                      <td class="font-monospace">{{ cap.name }}</td>
                      <td class="font-monospace small text-muted">{{ cap.hash }}</td>
                      <td class="text-nowrap" :class="`phase-${cap.phase}`">{{ cap.phase }}</td>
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
    </div>
  </div>
</template>
