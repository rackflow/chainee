<script setup lang="ts">
// Agents: one behaviour, one execution, and the powers it is given.
//
// The template and the harness are chosen from the platform's own catalogue, not
// typed: an agent whose behaviour does not exist is a project that reconciles to
// Error and somebody has to read a status to find out why.
import type { AgentRow, CapabilityRow, Catalog } from '~/composables/api'

const props = defineProps<{
  project: string
  agents: AgentRow[] | null
  capabilities: CapabilityRow[] | null
  catalog: Catalog | null
}>()
const emit = defineEmits<{ changed: [] }>()

const api = useApi()
const busy = ref(false)
const error = ref('')
const adding = ref(false)
const name = ref('')
const template = ref('')
const harness = ref('')
const chosen = ref<string[]>([])
const chosenTemplate = computed(() =>
  (props.catalog?.templates ?? []).find((t) => t.name === template.value))
// a template's rule layers, wherever the template is named: the row says what the
// agent is made of, the modal says it before the thing exists
const templateSpecs = (templateName: string) =>
  (props.catalog?.templates ?? []).find((t) => t.name === templateName)?.specs

watch(() => props.catalog, (c) => {
  // the first choice is a sensible default and saves a click; it is still a choice
  if (c && !template.value) template.value = c.templates?.[0]?.name ?? ''
  if (c && !harness.value) harness.value = c.harnesses?.[0]?.name ?? ''
}, { immediate: true })

function open() {
  name.value = ''
  chosen.value = []
  error.value = ''
  adding.value = true
}

async function add() {
  busy.value = true
  error.value = ''
  try {
    await api.addAgent(props.project, {
      name: name.value, template: template.value, harness: harness.value, capabilities: chosen.value,
    })
    adding.value = false
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function remove(agent: string) {
  if (!window.confirm(`Delete ${agent}? Its workspace, its clone and its conversation go with it.`)) return
  busy.value = true
  error.value = ''
  try {
    await api.remove(props.project, 'agents', agent)
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

// the session says something only when it is not already in the harness's name
const sessionOf = (h: string) => {
  const session = props.catalog?.harnesses?.find((x) => x.name === h)?.detail ?? ''
  return session === h ? '' : session
}
</script>

<template>
  <div class="card h-100">
    <div class="card-header d-flex align-items-center">
      <h3 class="card-title mb-0">Agents</h3>
      <span class="badge text-bg-secondary ms-2">{{ agents?.length ?? 0 }}</span>
      <button class="btn btn-sm btn-outline-primary ms-auto" :disabled="busy" @click="open">Add</button>
    </div>

    <div class="card-body p-0">
      <div v-if="error && !adding" class="notice error m-3">{{ error }}</div>
      <p v-if="!agents || agents.length === 0" class="p-3 mb-0 text-muted">No agent yet.</p>
      <table v-else class="table table-sm mb-0 align-middle">
        <thead><tr><th>Agent</th><th>State</th><th /></tr></thead>
        <tbody>
          <tr v-for="a in agents" :key="a.name">
            <td>
              <NuxtLink :to="`/projects/${project}/agents/${a.name}`" class="mono">{{ a.name }}</NuxtLink>
              <div class="small text-muted">{{ a.template }} · {{ a.harness }}<template v-if="sessionOf(a.harness)"> · {{ sessionOf(a.harness) }}</template></div>
              <ul v-if="templateSpecs(a.template)?.length" class="list-unstyled mb-0 small text-muted">
                <li v-for="s in templateSpecs(a.template)" :key="s.layer + s.path">rules: {{ s.layer }}<template v-if="s.path"> · {{ s.path }}</template></li>
              </ul>
            </td>
            <td class="text-nowrap">
              <span :class="`phase-${a.phase}`">{{ a.phase }}</span>
              <div class="small text-muted font-monospace">{{ a.revision }}</div>
            </td>
            <td class="text-end row-action">
              <button class="btn btn-sm btn-outline-danger py-0" :disabled="busy" :aria-label="`Delete ${a.name}`"
                      @click="remove(a.name)">Delete</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <AppModal :open="adding" title="Add an agent" submit="Add" :busy="busy"
              @close="adding = false" @submitted="add">
      <div>
        <label class="form-label small" for="agent-name">Name</label>
        <input id="agent-name" v-model="name" class="form-control form-control-sm" placeholder="billing-lead" autofocus required>
      </div>
      <div>
        <label class="form-label small" for="agent-template">Behaviour</label>
        <select id="agent-template" v-model="template" class="form-select form-select-sm" required>
          <option v-for="t in catalog?.templates ?? []" :key="t.name" :value="t.name">
            {{ t.name }}<template v-if="t.detail"> · {{ t.detail }}</template>
          </option>
        </select>
      </div>
      <div>
        <label class="form-label small" for="agent-harness">Execution</label>
        <select id="agent-harness" v-model="harness" class="form-select form-select-sm" required>
          <option v-for="h in catalog?.harnesses ?? []" :key="h.name" :value="h.name">
            {{ h.name }}<template v-if="h.detail"> · {{ h.detail }}</template>
          </option>
        </select>
      </div>
      <div v-if="chosenTemplate?.specs?.length">
        <div class="form-label small">Rules</div>
        <ul class="list-unstyled mb-0 small">
          <li v-for="s in chosenTemplate.specs" :key="s.layer + s.path" class="text-muted">
            <span class="mono">{{ s.layer }}</span>
            <span v-if="s.path"> · {{ s.path }}</span>
            <span class="text-break"> — {{ s.url }}</span>
            <span v-if="s.ref"> @ {{ s.ref }}</span>
          </li>
        </ul>
      </div>
      <div v-if="(capabilities ?? []).length">
        <div class="form-label small">Powers</div>
        <div class="d-flex flex-wrap gap-3">
          <label v-for="c in capabilities ?? []" :key="c.name" class="form-check small mb-0">
            <input v-model="chosen" class="form-check-input" type="checkbox" :value="c.name">
            <span class="form-check-label mono">{{ c.name }}</span>
          </label>
        </div>
      </div>
      <div v-if="error" class="notice error small">{{ error }}</div>
    </AppModal>
  </div>
</template>
