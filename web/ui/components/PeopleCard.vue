<script setup lang="ts">
// People: who is in this project, and how much each of them may do.
//
// The list is read from the cluster like everything else. Adding a person does not
// create one: the directory owns people, and a handle the directory does not know is
// reported by the operator afterwards, not invented here.
import type { MemberRow } from '~/composables/api'

const props = defineProps<{ project: string; members: MemberRow[] | null }>()
const emit = defineEmits<{ changed: [] }>()

const api = useApi()
const busy = ref(false)
const error = ref('')
const adding = ref(false)
const handle = ref('')
const role = ref('developer')

function open() {
  handle.value = ''
  role.value = 'developer'
  error.value = ''
  adding.value = true
}

async function add() {
  busy.value = true
  error.value = ''
  try {
    await api.addMember(props.project, handle.value, role.value)
    adding.value = false
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

// read through a cast: a template handler receives an Event, and narrowing it belongs
// in one place rather than in every call site
const roleOf = (event: Event) => (event.target as HTMLSelectElement).value

async function changeRole(name: string, next: string) {
  busy.value = true
  error.value = ''
  try {
    await api.setMemberRole(props.project, name, next)
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function remove(name: string) {
  if (!window.confirm(`Remove ${name} from ${props.project}? They lose access to the namespace; nothing they made is deleted.`)) return
  busy.value = true
  error.value = ''
  try {
    await api.remove(props.project, 'members', name)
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
      <h3 class="card-title mb-0">People</h3>
      <span class="badge text-bg-secondary ms-2">{{ members?.length ?? 0 }}</span>
      <button class="btn btn-sm btn-outline-primary ms-auto" :disabled="busy" @click="open">Add</button>
    </div>

    <div class="card-body p-0">
      <div v-if="error && !adding" class="notice error m-3">{{ error }}</div>
      <p v-if="!members || members.length === 0" class="p-3 mb-0 text-muted">Nobody yet.</p>
      <table v-else class="table table-sm mb-0 align-middle">
        <thead><tr><th>Person</th><th>Role</th><th>State</th><th /></tr></thead>
        <tbody>
          <tr v-for="m in members" :key="m.name">
            <td>
              <div class="mono">{{ m.name }}</div>
              <div class="small text-muted mono">{{ m.handle }}</div>
            </td>
            <td>
              <select class="form-select form-select-sm py-0 w-auto" :value="m.role" :disabled="busy"
                      @change="changeRole(m.name, roleOf($event))">
                <option value="developer">developer</option>
                <option value="maintainer">maintainer</option>
              </select>
            </td>
            <td class="text-nowrap" :class="`phase-${m.phase}`">{{ m.phase }}</td>
            <td class="text-end row-action">
              <button class="btn btn-sm btn-outline-danger py-0" :disabled="busy" :aria-label="`Remove ${m.name}`"
                      @click="remove(m.name)">Remove</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <AppModal :open="adding" title="Add a person" submit="Add" :busy="busy"
              @close="adding = false" @submitted="add">
      <div>
        <label class="form-label small" for="member-handle">Directory address</label>
        <input id="member-handle" v-model="handle" class="form-control form-control-sm" type="email"
               placeholder="mary.jane@example.org" autofocus required>
        <div class="form-text">A person is their directory address. They must already exist there.</div>
      </div>
      <div>
        <label class="form-label small" for="member-role">Role</label>
        <select id="member-role" v-model="role" class="form-select form-select-sm">
          <option value="developer">developer: may look</option>
          <option value="maintainer">maintainer: may change</option>
        </select>
      </div>
      <div v-if="error" class="notice error small">{{ error }}</div>
    </AppModal>
  </div>
</template>
