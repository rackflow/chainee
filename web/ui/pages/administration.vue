<script setup lang="ts">
// Administration: the platform from above. Every project that exists, and every
// person in it with the role they hold — read from the directory's own records,
// the Member objects the operator writes, not from a second membership store.
//
// The platform group sees everything; a member sees their own projects through
// their own page. This page answers "who is where" for the person who administers.
import type { Administration } from '~/composables/api'

const api = useApi()

const data = ref<Administration | null>(null)
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    data.value = await api.administration()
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
        <div class="col-sm-6"><h3 class="mb-0">Administration</h3></div>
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
        <p v-if="!data.projects?.length" class="text-muted mb-0">No project yet.</p>

        <!-- begin::Card -->
        <div v-if="data.projects?.length" class="card mb-4">
          <div class="card-header">
            <h3 class="card-title">Projects</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <table class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">Project</th>
                  <th scope="col">Phase</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="p in data.projects" :key="p.name" class="align-middle">
                  <td class="mono"><NuxtLink :to="`/projects/${p.name}`">{{ p.name }}</NuxtLink></td>
                  <td class="text-nowrap" :class="`phase-${p.phase}`">{{ p.phase }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- /.card-body -->
        </div>
        <!-- end::Card -->

        <p v-if="!data.members?.length" class="text-muted mb-0">No member yet.</p>

        <!-- begin::Card -->
        <div v-if="data.members?.length" class="card">
          <div class="card-header">
            <h3 class="card-title">Members</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <table class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">Person</th>
                  <th scope="col">Role</th>
                  <th scope="col">Project</th>
                  <th scope="col">Signed in</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="m in data.members" :key="m.project + '/' + m.name" class="align-middle">
                  <td class="mono">{{ m.handle }}</td>
                  <td class="small">{{ m.role }}</td>
                  <td class="small"><NuxtLink :to="`/projects/${m.project}`" class="mono">{{ m.project }}</NuxtLink></td>
                  <td class="text-nowrap" :class="`phase-${m.phase}`">{{ m.phase }}</td>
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
