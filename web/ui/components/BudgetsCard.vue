<script setup lang="ts">
// Budgets: what a project may spend, in tokens per week.
//
// Nothing enforces this yet — there is no gateway in the cluster, so nothing counts.
// The card says so instead of showing a limit as if it were a fact.
import type { BudgetRow } from '~/composables/api'

const props = defineProps<{ project: string; budgets: BudgetRow[] | null }>()
const emit = defineEmits<{ changed: [] }>()

const api = useApi()
const busy = ref(false)
const error = ref('')
const adding = ref(false)
const name = ref('weekly')
// a number input hands back a number once it has one, and a string while it is empty
const amount = ref<string | number>('')
const policy = ref('alert')
// the money declaration: dollars per period, empty means none
const weekly = ref<string | number>('')
const monthly = ref<string | number>('')
const yearly = ref<string | number>('')

// empty means unlimited: an absent amount and a zero amount are different things, and
// the difference is the whole point of the field
// a money field: empty means none declared, a number is the declaration
function numberOrNull(v: string | number): number | null {
  const s = String(v ?? '').trim()
  return s === '' ? null : Number(s)
}

function amountOf(): number | null {
  const v = String(amount.value ?? '').trim()
  if (v === '') return null
  return Number(v)
}

function open() {
  name.value = 'weekly'
  amount.value = ''
  policy.value = 'alert'
  weekly.value = ''
  monthly.value = ''
  yearly.value = ''
  error.value = ''
  adding.value = true
}

async function add() {
  busy.value = true
  error.value = ''
  try {
    await api.addBudget(props.project, {
      name: name.value, amount: amountOf(), policy: policy.value,
      weekly: numberOrNull(weekly.value), monthly: numberOrNull(monthly.value), yearly: numberOrNull(yearly.value),
    })
    adding.value = false
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

// The element is read through a cast rather than by its type: a template handler's
// event is not a DOM event until it is narrowed, and the narrowing belongs here, once,
// not in every call site.
function inputValue(event: Event): string {
  return (event.target as HTMLInputElement).value
}

function selectValue(event: Event): string {
  return (event.target as HTMLSelectElement).value
}

async function update(b: BudgetRow, nextAmount: string, nextPolicy: string) {
  busy.value = true
  error.value = ''
  try {
    const v = nextAmount.trim()
    await api.setBudget(props.project, b.name, {
      amount: v === '' ? null : Number(v), policy: nextPolicy,
      unit: b.unit, weekly: b.weekly ?? null, monthly: b.monthly ?? null, yearly: b.yearly ?? null,
    })
    emit('changed')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

async function remove(budget: string) {
  if (!window.confirm(`Remove the budget ${budget}? Nothing is limited afterwards: no budget means no limit.`)) return
  busy.value = true
  error.value = ''
  try {
    await api.remove(props.project, 'budgets', budget)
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
      <h3 class="card-title mb-0">Budget</h3>
      <span class="badge text-bg-secondary ms-2">{{ budgets?.length ?? 0 }}</span>
      <button class="btn btn-sm btn-outline-primary ms-auto" :disabled="busy" @click="open">Add</button>
    </div>

    <div class="card-body p-0">
      <div v-if="error && !adding" class="notice error m-3">{{ error }}</div>
      <p v-if="!budgets || budgets.length === 0" class="p-3 mb-0 text-muted">
        No budget: nothing limits this project.
      </p>
      <table v-else class="table table-sm mb-0 align-middle">
        <thead><tr><th>Name</th><th>Tokens a week</th><th>Policy</th><th /></tr></thead>
        <tbody>
          <tr v-for="b in budgets" :key="b.name">
            <td class="font-monospace">{{ b.name }}</td>
            <td>
              <input class="form-control form-control-sm py-0 w-auto" type="number" min="0"
                     :value="b.amount === null ? '' : b.amount" placeholder="no limit" :disabled="busy"
                     @change="update(b, inputValue($event), b.policy)">
            </td>
            <td>
              <select class="form-select form-select-sm py-0 w-auto" :value="b.policy" :disabled="busy"
                      @change="update(b, b.amount === null ? '' : String(b.amount), selectValue($event))">
                <option value="alert">alert</option>
                <option value="block">block</option>
              </select>
            </td>
            <td class="text-end row-action">
              <button class="btn btn-sm btn-outline-danger py-0" :disabled="busy" :aria-label="`Remove ${b.name}`"
                      @click="remove(b.name)">Remove</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <AppModal :open="adding" title="Declare a budget" submit="Declare" :busy="busy"
              @close="adding = false" @submitted="add">
      <div>
        <label class="form-label small" for="budget-name">Name</label>
        <input id="budget-name" v-model="name" class="form-control form-control-sm" autofocus required>
      </div>
      <div>
        <label class="form-label small" for="budget-amount">Tokens per week</label>
        <input id="budget-amount" v-model="amount" class="form-control form-control-sm" type="number" min="0"
               placeholder="leave empty for no limit">
      </div>
      <div>
        <label class="form-label small" for="budget-policy">When it is spent</label>
        <select id="budget-policy" v-model="policy" class="form-select form-select-sm">
          <option value="alert">alert only</option>
          <option value="block">block</option>
        </select>
      </div>
      <div>
        <label class="form-label small" for="budget-weekly">Dollars per week</label>
        <input id="budget-weekly" v-model="weekly" class="form-control form-control-sm" type="number" min="0"
               placeholder="leave empty for none">
      </div>
      <div>
        <label class="form-label small" for="budget-monthly">Dollars per month</label>
        <input id="budget-monthly" v-model="monthly" class="form-control form-control-sm" type="number" min="0"
               placeholder="leave empty for none">
      </div>
      <div>
        <label class="form-label small" for="budget-yearly">Dollars per year</label>
        <input id="budget-yearly" v-model="yearly" class="form-control form-control-sm" type="number" min="0"
               placeholder="leave empty for none">
      </div>
      <div v-if="error" class="notice error small">{{ error }}</div>
    </AppModal>

    <div class="card-footer small text-muted">
      <template v-if="budgets && budgets.length">
        <span v-for="b in budgets" :key="b.name" class="d-block">{{ b.message }}</span>
      </template>
      <template v-else>Not enforced yet: nothing measures consumption until the gateway is installed.</template>
    </div>
  </div>
</template>
