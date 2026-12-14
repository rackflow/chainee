<script setup lang="ts">
// Audit: every action the platform recorded, across every project the person can
// read, newest first. One row per event — who did what, when, in which project —
// because "what did we do" is asked across the platform, not per namespace.
import type { AuditEntry } from '~/composables/api'

const api = useApi()

const entries = ref<AuditEntry[]>([])
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    entries.value = await api.allAudit()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)

const when = (at: string) => {
  const d = new Date(at)
  return isNaN(d.getTime()) ? at : d.toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' })
}
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Audit</h3></div>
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
        <p v-if="!entries.length" class="text-muted mb-0">
          Nothing recorded yet. The console records what it does, as the person who
          did it — an event that cannot be attributed does not happen.
        </p>

        <!-- begin::Card -->
        <div v-else class="card">
          <div class="card-header">
            <h3 class="card-title">Events</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <table class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">When</th>
                  <th scope="col">Who</th>
                  <th scope="col">Action</th>
                  <th scope="col">Object</th>
                  <th scope="col">Project</th>
                  <th scope="col">Details</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(e, i) in entries" :key="i" class="align-middle">
                  <td class="text-nowrap small">{{ when(e.event.at) }}</td>
                  <td class="mono small">{{ e.event.who }}</td>
                  <td class="small">{{ e.event.action }}</td>
                  <td class="small">
                    <span class="text-muted">{{ e.event.kind }}</span>
                    <span class="mono">{{ e.event.name }}</span>
                  </td>
                  <td class="small"><NuxtLink :to="`/projects/${e.project}`" class="mono">{{ e.project }}</NuxtLink></td>
                  <td class="small text-muted">{{ e.event.details }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- /.card-body -->
        </div>
        <!-- end::Card -->

        <p v-if="entries.length" class="small text-muted">
          The trail the console keeps as it works. Agent-driven changes join it from
          the audit side when API-server audit logging lands.
        </p>
      </template>
    </div>
  </div>
</template>
