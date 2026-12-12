<script setup lang="ts">
// Projects: the list, the form that adds one, and the delete that removes it.
//
// Everything here is the server's answer. The page decides what to show from that
// answer and never from a client-side guess about who the person is.
import type { Project } from '~/composables/api'

const api = useApi()

const projects = ref<Project[]>([])
const loading = ref(true)
const loadError = ref('')

const form = reactive({ name: '', team: '', owner: '' })
const formError = ref('')
const formBusy = ref(false)

const confirming = ref<string | null>(null)
const deleteBusy = ref(false)

const me = ref<{ email: string } | null>(null)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    // the owner defaults to the signed-in person: it is almost always them, and it
    // removes a field nobody should have to retype
    me.value = await api.me()
    form.owner ||= me.value.email
    projects.value = await api.projects()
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
    await api.addProject({ name: form.name.trim(), team: form.team.trim(), owner: form.owner.trim() })
    form.name = ''
    form.team = ''
    await load()
  } catch (e) {
    formError.value = (e as Error).message
  } finally {
    formBusy.value = false
  }
}

async function remove(name: string) {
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
      <div class="row">
        <div class="col-sm-6"><h3 class="mb-0">Projects</h3></div>
        <div class="col-sm-6">
          <ol class="breadcrumb float-sm-end mb-0">
            <li class="breadcrumb-item active">what you are a member of</li>
          </ol>
        </div>
      </div>
    </div>
  </div>
  <div class="app-content">
    <div class="container-fluid">
  <div class="row">
    <div class="col-lg-8">
      <div class="card">
        <div class="card-header d-flex justify-content-between align-items-center">
          <h3 class="card-title mb-0">Your projects</h3>
          <button class="btn btn-sm btn-outline-secondary" :disabled="loading" @click="load">Refresh</button>
        </div>
        <div class="card-body p-0">
          <div v-if="loadError" class="p-3"><div class="notice error">{{ loadError }}</div></div>
          <p v-else-if="loading" class="p-3 text-muted mb-0">Reading the cluster…</p>
          <p v-else-if="!projects.length" class="p-3 mb-0">
            You are not a member of any project yet.
          </p>
          <table v-else class="table table-hover mb-0">
            <thead>
              <tr><th>Name</th><th>Team</th><th>Owner</th><th>State</th><th></th></tr>
            </thead>
            <tbody>
              <tr v-for="p in projects" :key="p.name">
                <td class="mono">
                  <NuxtLink :to="`/projects/${p.name}`">{{ p.name }}</NuxtLink>
                </td>
                <td>{{ p.team }}</td>
                <td class="mono">{{ p.owner }}</td>
                <td>
                  <span :class="`phase-${p.phase}`">{{ p.phase }}</span>
                  <div v-if="p.message" class="small text-muted">{{ p.message }}</div>
                </td>
                <td class="text-right">
                  <template v-if="confirming === p.name">
                    <span class="small mr-2">Remove the project object?</span>
                    <button class="btn btn-sm btn-danger" :disabled="deleteBusy" @click="remove(p.name)">Remove</button>
                    <button class="btn btn-sm btn-link" @click="confirming = null">Cancel</button>
                  </template>
                  <button v-else class="btn btn-sm btn-outline-danger" @click="confirming = p.name">Remove</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="card-footer small text-muted">
          Removing a project deletes the object, not the namespace: everything running in it stays.
        </div>
      </div>
    </div>

    <div class="col-lg-4">
      <div class="card card-primary card-outline">
        <div class="card-header"><h3 class="card-title">New project</h3></div>
        <form @submit.prevent="submit">
          <div class="card-body">
            <div class="form-group">
              <label for="name">Name</label>
              <input id="name" v-model="form.name" class="form-control mono" placeholder="billing"
                     pattern="[a-z0-9]([-a-z0-9]*[a-z0-9])?" maxlength="63" required>
              <small class="form-text text-muted">Lowercase, and it becomes the namespace.</small>
            </div>
            <div class="form-group">
              <label for="team">Team</label>
              <input id="team" v-model="form.team" class="form-control" placeholder="payments" required>
            </div>
            <div class="form-group">
              <label for="owner">Owner</label>
              <input id="owner" v-model="form.owner" type="email" class="form-control mono" required>
              <small class="form-text text-muted">Identifies a person: their directory address.</small>
            </div>
            <div v-if="formError" class="notice error small">{{ formError }}</div>
          </div>
          <div class="card-footer">
            <button class="btn btn-primary" :disabled="formBusy">
              {{ formBusy ? 'Creating…' : 'Create project' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
    </div>
  </div>
</template>
