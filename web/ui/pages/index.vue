<script setup lang="ts">
// The landing page answers one question: is anything wrong.
//
// Only things that are not Ready are listed, with the reason the object itself gives.
// A project that works says nothing here, which is the point — so when the list is
// empty the page says so in one line and gets out of the way.
import type { Overview } from '~/composables/api'

const api = useApi()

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

const attention = computed(() => data.value?.attention ?? [])
const projects = computed(() => data.value?.projects ?? [])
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

        <template v-else-if="attention.length">
          <table class="table table-sm align-middle">
            <thead>
              <tr><th>Project</th><th>What</th><th>State</th><th>Reason</th></tr>
            </thead>
            <tbody>
              <tr v-for="a in attention" :key="a.project + a.kind + a.name">
                <td><NuxtLink :to="`/projects/${a.project}`">{{ a.project }}</NuxtLink></td>
                <td><span class="text-muted small">{{ a.kind }}</span> <span class="mono">{{ a.name }}</span></td>
                <td class="text-nowrap" :class="`phase-${a.phase}`">{{ a.phase }}</td>
                <td class="small text-muted">{{ a.message }}</td>
              </tr>
            </tbody>
          </table>
        </template>

        <p v-else class="text-muted mb-0">
          Nothing needs attention across {{ projects.length }} project{{ projects.length === 1 ? '' : 's' }}.
        </p>
      </template>
    </div>
  </div>
</template>
