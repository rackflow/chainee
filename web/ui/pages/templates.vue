<script setup lang="ts">
// Templates: the behaviours the platform offers, and the executions they run on.
//
// A template is behaviour — the model and the rule layers it is built from; a
// harness is execution — the runtime, session type and bounds. The list is the
// platform's own menu: the same catalogue the agent-creation modal offers, shown
// instead of hidden behind a form. Read with the console's identity because the
// objects live outside every project and are not secrets.
import type { Catalog } from '~/composables/api'

const api = useApi()

const catalog = ref<Catalog | null>(null)
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    catalog.value = await api.catalog()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Templates</h3></div>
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

      <template v-else-if="catalog">
        <p v-if="!catalog.templates?.length" class="text-muted mb-0">No template yet.</p>

        <!-- begin::Card -->
        <div v-if="catalog.templates?.length" class="card mb-4">
          <div class="card-header">
            <h3 class="card-title">Templates</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <table class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">Name</th>
                  <th scope="col">Model</th>
                  <th scope="col">Rules</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="t in catalog.templates" :key="t.name" class="align-middle">
                  <td class="mono fw-semibold">{{ t.name }}</td>
                  <td class="small">{{ t.model || t.detail || '—' }}</td>
                  <td class="small">
                    <ul v-if="t.specs?.length" class="list-unstyled mb-0">
                      <li v-for="s in t.specs" :key="s.layer + (s.path ?? '')" class="mono">
                        {{ s.layer }}<template v-if="s.path"> · {{ s.path }}</template>
                      </li>
                    </ul>
                    <span v-else class="text-muted">—</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- /.card-body -->
        </div>
        <!-- end::Card -->

        <p v-if="!catalog.harnesses?.length" class="text-muted mb-0">No harness yet.</p>

        <!-- begin::Card -->
        <div v-if="catalog.harnesses?.length" class="card">
          <div class="card-header">
            <h3 class="card-title">Harnesses</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <table class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">Name</th>
                  <th scope="col">Session</th>
                  <th scope="col">Runtime</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="h in catalog.harnesses" :key="h.name" class="align-middle">
                  <td class="mono fw-semibold">{{ h.name }}</td>
                  <td class="small">{{ h.detail || 'shell' }}</td>
                  <td class="small mono">runtime-pi</td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- /.card-body -->
        </div>
        <!-- end::Card -->
      </template>
    </div>
  </div>
</template>
