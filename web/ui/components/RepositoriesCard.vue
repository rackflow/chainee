<script setup lang="ts">
// Repositories: what code this project holds.
//
// A work repository is cloned into every session and is what agents write to. An
// empty URL means "create it here", in the project's own forge organisation.
import type { RepositoryRow } from '~/composables/api'

const props = defineProps<{ project: string; repositories: RepositoryRow[] | null }>()
const emit = defineEmits<{ changed: [] }>()

const api = useApi()
const busy = ref(false)
const error = ref('')
const adding = ref(false)
const name = ref('')
const mode = ref('work')
const url = ref('')

async function add() {
  busy.value = true
  error.value = ''
  try {
    await api.addRepository(props.project, { name: name.value, mode: mode.value, url: url.value || undefined })
    name.value = ''
    url.value = ''
    adding.value = false
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function remove(repo: string) {
  if (!window.confirm(`Remove ${repo} from ${props.project}? The forge repository stays where it is; only this project stops using it.`)) return
  busy.value = true
  error.value = ''
  try {
    await api.remove(props.project, 'repositories', repo)
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="card h-100">
    <div class="card-header d-flex align-items-center">
      <h3 class="card-title mb-0">Repositories</h3>
      <span class="badge text-bg-secondary ms-2">{{ repositories?.length ?? 0 }}</span>
      <button class="btn btn-sm btn-outline-primary ms-auto" :disabled="busy" @click="adding = !adding">
        {{ adding ? 'Cancel' : 'Add' }}
      </button>
    </div>

    <div v-if="adding" class="card-body border-bottom">
      <form class="row g-2" @submit.prevent="add">
        <div class="col-6">
          <label class="form-label small mb-1" for="repo-name">Name</label>
          <input id="repo-name" v-model="name" class="form-control form-control-sm" placeholder="api" required>
        </div>
        <div class="col-6">
          <label class="form-label small mb-1" for="repo-mode">Mode</label>
          <select id="repo-mode" v-model="mode" class="form-select form-select-sm">
            <option value="work">work: agents write here</option>
            <option value="reference">reference: read only</option>
          </select>
        </div>
        <div class="col-12">
          <label class="form-label small mb-1" for="repo-url">Clone from <span class="text-muted">(leave empty to create it)</span></label>
          <input id="repo-url" v-model="url" class="form-control form-control-sm" type="url"
                 placeholder="https://forge.example.org/org/repo.git">
        </div>
        <div class="col-12">
          <button class="btn btn-sm btn-primary" :disabled="busy">Add repository</button>
        </div>
      </form>
    </div>

    <div class="card-body p-0">
      <div v-if="error" class="notice error m-3">{{ error }}</div>
      <p v-if="!repositories || repositories.length === 0" class="p-3 mb-0 text-muted">No repository yet.</p>
      <table v-else class="table table-sm mb-0 align-middle">
        <thead><tr><th>Name</th><th>From</th><th>State</th><th /></tr></thead>
        <tbody>
          <tr v-for="r in repositories" :key="r.name">
            <td class="font-monospace">{{ r.name }}</td>
            <td class="small">
              <div v-if="r.upstream" class="font-monospace">{{ r.upstream }}</div>
              <div class="text-muted">{{ r.mode }}</div>
            </td>
            <td class="text-nowrap">
              <span :class="`phase-${r.phase}`">{{ r.phase }}</span>
              <div v-if="r.message" class="small text-muted">{{ r.message }}</div>
            </td>
            <td class="text-end row-action">
              <button class="btn btn-sm btn-outline-danger py-0" :disabled="busy" :aria-label="`Remove ${r.name}`"
                      @click="remove(r.name)">Remove</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
