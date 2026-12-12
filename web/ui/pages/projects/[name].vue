<script setup lang="ts">
// One project: what it is, and what lives in its namespace.
//
// There is no separate call per section and no client-side filtering: the server
// reads the namespace once, as this person, and this page lays it out.
import type { ProjectDetail } from '~/composables/api'

const route = useRoute()
const api = useApi()

const name = computed(() => String(route.params.name))
const detail = ref<ProjectDetail | null>(null)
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

onMounted(load)

const empty = (rows: unknown[] | null | undefined) => !rows || rows.length === 0
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row">
        <div class="col-sm-6">
          <h3 class="mb-0 font-monospace">{{ name }}</h3>
        </div>
        <div class="col-sm-6">
          <ol class="breadcrumb float-sm-end mb-0">
            <li class="breadcrumb-item"><NuxtLink to="/">Projects</NuxtLink></li>
            <li class="breadcrumb-item active">{{ name }}</li>
          </ol>
        </div>
      </div>
    </div>
  </div>
  <div class="app-content">
    <div class="container-fluid">
  <div class="row">
    <div class="col-12">

      <div v-if="error" class="notice error">{{ error }}</div>
      <p v-else-if="loading" class="text-muted">Reading the namespace…</p>

      <template v-else-if="detail">
        <div class="card card-outline" :class="detail.project.phase === 'Ready' ? 'card-success' : 'card-warning'">
          <div class="card-header">
            <h3 class="card-title mb-0">
              <span class="font-monospace">{{ detail.project.name }}</span>
              <span class="ml-2 badge" :class="detail.project.phase === 'Ready' ? 'text-bg-success' : 'text-bg-warning'">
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

        <div class="row">
          <div class="col-lg-6">
            <div class="card">
              <div class="card-header"><h3 class="card-title">People</h3>
                <div class="card-tools small text-muted">{{ detail.members?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.members)" class="p-3 mb-0">Nobody yet.</p>
                <table v-else class="table table-sm mb-0">
                  <thead><tr><th>Name</th><th>Address</th><th>Role</th><th>State</th></tr></thead>
                  <tbody>
                    <tr v-for="m in detail.members ?? []" :key="m.name">
                      <td>{{ m.name }}</td>
                      <td class="font-monospace small">{{ m.handle }}</td>
                      <td>{{ m.role }}</td>
                      <td class="text-nowrap" :class="`phase-${m.phase}`">{{ m.phase }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <div class="col-lg-6">
            <div class="card">
              <div class="card-header"><h3 class="card-title">Agents</h3>
                <div class="card-tools small text-muted">{{ detail.agents?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.agents)" class="p-3 mb-0">No agent yet.</p>
                <table v-else class="table table-sm mb-0">
                  <thead><tr><th>Name</th><th>Behaviour</th><th>State</th></tr></thead>
                  <tbody>
                    <tr v-for="a in detail.agents ?? []" :key="a.name">
                      <td class="font-monospace">{{ a.name }}</td>
                      <td class="small">{{ a.template }} · {{ a.harness }}</td>
                      <td class="text-nowrap">
                        <span :class="`phase-${a.phase}`">{{ a.phase }}</span>
                        <div class="small text-muted font-monospace">{{ a.revision }}</div>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <div class="col-12">
            <div class="card">
              <div class="card-header"><h3 class="card-title">Repositories</h3>
                <div class="card-tools small text-muted">{{ detail.repositories?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.repositories)" class="p-3 mb-0">No repository yet.</p>
                <table v-else class="table table-sm mb-0">
                  <thead><tr><th>Name</th><th>From</th><th>State</th></tr></thead>
                  <tbody>
                    <tr v-for="r in detail.repositories ?? []" :key="r.name">
                      <td class="font-monospace">{{ r.name }}</td>
                      <td class="small">
                        <div v-if="r.upstream" class="font-monospace">{{ r.upstream }}</div>
                        <div class="text-muted">{{ r.mode }}</div>
                      </td>
                      <td class="text-nowrap">
                        <span :class="`phase-${r.phase}`">{{ r.phase }}</span>
                        <div v-if="r.message" class="small text-muted">{{ r.message }}</div>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <div class="col-lg-6">
            <div class="card">
              <div class="card-header"><h3 class="card-title">Rooms</h3>
                <div class="card-tools small text-muted">{{ detail.rooms?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.rooms)" class="p-3 mb-0">No room yet.</p>
                <ul v-else class="list-group list-group-flush">
                  <li v-for="r in detail.rooms ?? []" :key="r.name" class="list-group-item d-flex justify-content-between">
                    <span class="font-monospace small">{{ r.alias || r.name }}</span>
                    <span class="small"><span :class="`phase-${r.phase}`">{{ r.phase }}</span> · {{ r.invited }} invited</span>
                  </li>
                </ul>
              </div>
            </div>
          </div>

          <div class="col-lg-6">
            <div class="card">
              <div class="card-header"><h3 class="card-title">Capabilities</h3>
                <div class="card-tools small text-muted">{{ detail.capabilities?.length ?? 0 }}</div></div>
              <div class="card-body p-0">
                <p v-if="empty(detail.capabilities)" class="p-3 mb-0">No capability declared.</p>
                <table v-else class="table table-sm mb-0">
                  <thead><tr><th>Name</th><th>Content</th><th>State</th></tr></thead>
                  <tbody>
                    <tr v-for="c in detail.capabilities ?? []" :key="c.name">
                      <td class="font-monospace">{{ c.name }}</td>
                      <td class="font-monospace small text-muted">{{ c.hash }}</td>
                      <td :class="`phase-${c.phase}`">{{ c.phase }}</td>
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
