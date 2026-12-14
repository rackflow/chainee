<script setup lang="ts">
// Projects: what this person is a member of, and the two things they can do to that
// list — add one, remove one.
import type { ProjectSummary } from '~/composables/api'

const api = useApi()

const projects = ref<ProjectSummary[]>([])
const loading = ref(true)
const loadError = ref('')

const adding = ref(false)
const form = reactive({ name: '', team: '', owner: '' })
const formError = ref('')
const formBusy = ref(false)

const confirming = ref<string | null>(null)
const deleteBusy = ref(false)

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

async function open() {
  formError.value = ''
  if (!form.owner) form.owner = (await api.me()).email
  adding.value = true
}

async function submit() {
  formError.value = ''
  formBusy.value = true
  try {
    await api.addProject({ ...form })
    Object.assign(form, { name: '', team: '' })
    adding.value = false
    await load()
  } catch (e) {
    formError.value = (e as Error).message
  } finally {
    formBusy.value = false
  }
}

// two steps, because removing a project is not undoable from here
async function remove(name: string) {
  if (confirming.value !== name) {
    confirming.value = name
    return
  }
  deleteBusy.value = true
  try {
    await api.removeProject(name)
    confirming.value = null
    await load()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    deleteBusy.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Projects</h3></div>
        <div class="col-sm-6 text-end">
          <button class="btn btn-sm btn-outline-secondary me-2" :disabled="loading" @click="load">Refresh</button>
          <button class="btn btn-sm btn-primary" @click="open">New project</button>
        </div>
      </div>
    </div>
  </div>

  <div class="app-content">
    <div class="container-fluid">
      <div v-if="loadError" class="notice error mb-3">{{ loadError }}</div>
      <p v-if="loading" class="text-muted">Reading…</p>

      <template v-else>
        <p v-if="!projects.length" class="text-muted mb-0">You are not a member of any project yet.</p>

        <table v-else class="table table-sm align-middle">
          <thead>
            <tr>
              <th>Name</th><th>Team</th>
              <th class="text-end">People</th><th class="text-end">Agents</th><th class="text-end">Repositories</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in projects" :key="p.name">
              <td><NuxtLink :to="`/projects/${p.name}`" class="mono">{{ p.name }}</NuxtLink></td>
              <td class="small text-muted">{{ p.team }}</td>
              <td class="text-end">{{ p.members }}</td>
              <td class="text-end">{{ p.agents }}</td>
              <td class="text-end">{{ p.repositories }}</td>
              <td class="text-end row-action">
                <button class="btn btn-sm btn-outline-danger py-0" :disabled="deleteBusy"
                        :aria-label="confirming === p.name ? `Confirm removing ${p.name}` : `Remove ${p.name}`"
                        @click="remove(p.name)">
                  {{ confirming === p.name ? 'Sure?' : 'Remove' }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>

        <p v-if="projects.length" class="small text-muted">
          Removing a project deletes the object, not the namespace: everything running in it stays.
        </p>
      </template>

      <AppModal :open="adding" title="New project" submit="Create" :busy="formBusy"
                @close="adding = false" @submitted="submit">
        <div>
          <label class="form-label small" for="name">Name</label>
          <input id="name" v-model="form.name" class="form-control form-control-sm" placeholder="billing" autofocus required>
          <div class="form-text">Lowercase, and it becomes the namespace.</div>
        </div>
        <div>
          <label class="form-label small" for="team">Team</label>
          <input id="team" v-model="form.team" class="form-control form-control-sm" placeholder="payments" required>
        </div>
        <div>
          <label class="form-label small" for="owner">Owner</label>
          <input id="owner" v-model="form.owner" class="form-control form-control-sm" type="email" required>
          <div class="form-text">Identifies a person: their directory address.</div>
        </div>
        <div v-if="formError" class="notice error small">{{ formError }}</div>
      </AppModal>
    </div>
  </div>
</template>
