<script setup lang="ts">
// The landing page: the person's projects, and what among them is not working.
//
// One request, from the server, which reads each project as this person. The page
// decides nothing about who may see what.
import type { Overview } from '~/composables/api'

const api = useApi()

const data = ref<Overview | null>(null)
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
    data.value = await api.overview()
    if (!form.owner) form.owner = (await api.me()).email
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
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

const attention = computed(() => data.value?.attention ?? [])
const projects = computed(() => data.value?.projects ?? [])
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Overview</h3></div>
        <div class="col-sm-6 text-end">
          <button class="btn btn-sm btn-outline-secondary me-2" :disabled="loading" @click="load">Refresh</button>
          <button class="btn btn-sm btn-primary" @click="adding = !adding">
            {{ adding ? 'Cancel' : 'New project' }}
          </button>
        </div>
      </div>
    </div>
  </div>

  <div class="app-content">
    <div class="container-fluid">
      <div v-if="loadError" class="notice error mb-3">{{ loadError }}</div>

      <form v-if="adding" class="row g-2 align-items-end mb-4" @submit.prevent="submit">
        <div class="col-sm-4">
          <label class="form-label small mb-1" for="name">Name</label>
          <input id="name" v-model="form.name" class="form-control" placeholder="billing" required>
          <div class="form-text">Lowercase, and it becomes the namespace.</div>
        </div>
        <div class="col-sm-3">
          <label class="form-label small mb-1" for="team">Team</label>
          <input id="team" v-model="form.team" class="form-control" placeholder="payments" required>
        </div>
        <div class="col-sm-3">
          <label class="form-label small mb-1" for="owner">Owner</label>
          <input id="owner" v-model="form.owner" class="form-control" type="email" required>
        </div>
        <div class="col-sm-2">
          <button class="btn btn-primary w-100" :disabled="formBusy">Create</button>
        </div>
        <div v-if="formError" class="col-12"><div class="notice error">{{ formError }}</div></div>
      </form>

      <p v-if="loading" class="text-muted">Reading…</p>

      <template v-else-if="data">
        <!-- only what is not working: a project that works says nothing here -->
        <section v-if="attention.length" class="mb-4">
          <h5 class="mb-2">Needs attention</h5>
          <table class="table table-sm align-middle">
            <thead>
              <tr><th>Project</th><th>What</th><th>State</th><th>Message</th></tr>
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
        </section>

        <section>
          <h5 class="mb-2">
            Projects
            <span v-if="projects.length" class="text-muted fw-normal">({{ projects.length }})</span>
          </h5>

          <p v-if="!projects.length" class="text-muted mb-0">
            You are not a member of any project yet.
          </p>

          <table v-else class="table table-sm align-middle">
            <thead>
              <tr><th>Name</th><th>Team</th><th class="text-end">People</th><th class="text-end">Agents</th><th class="text-end">Repositories</th><th /></tr>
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
          <p v-if="projects.length && !attention.length" class="small text-muted">Nothing needs attention.</p>
        </section>
      </template>
    </div>
  </div>
</template>
