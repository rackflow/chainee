<script setup lang="ts">
// Budget: the money picture across the platform. One line per project's budget,
// one column per period — tokens per week, dollars per month and per year.
//
// The amounts are what each project declared, in the unit it declared: tokens
// where the platform counts (what passes through the gateway), dollars where a
// project put a price on its own spend. A blank cell is the project's own
// declaration: unlimited, not zero. Consumption is the gateway's question and it
// has not been asked yet, so the column is honest about it.
import type { BudgetLine } from '~/composables/api'

const api = useApi()

const lines = ref<BudgetLine[]>([])
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    lines.value = await api.allBudgets()
  } catch (e) {
    loadError.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)

// one cell of the table: the declared amount in its own unit, or the declaration
// of unlimited
const cell = (value: number | null | undefined, unit: string): string => {
  if (value === undefined || value === null) return 'unlimited'
  return `${value.toLocaleString('en')} ${unit}`
}
</script>

<template>
  <div class="app-content-header">
    <div class="container-fluid">
      <div class="row align-items-center">
        <div class="col-sm-6"><h3 class="mb-0">Budget</h3></div>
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
        <p v-if="!lines.length" class="text-muted mb-0">No budget declared yet.</p>

        <!-- begin::Card -->
        <div v-if="lines.length" class="card">
          <div class="card-header">
            <h3 class="card-title">Budgets</h3>
          </div>
          <!-- /.card-header -->
          <div class="card-body p-0">
            <table class="table table-sm" role="table">
              <thead>
                <tr>
                  <th scope="col">Project</th>
                  <th scope="col">Budget</th>
                  <th scope="col">Tokens / week</th>
                  <th scope="col">Dollars / month</th>
                  <th scope="col">Dollars / year</th>
                  <th scope="col">Consumed</th>
                  <th scope="col">Policy</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(l, i) in lines" :key="i" class="align-middle">
                  <td class="mono"><NuxtLink :to="`/projects/${l.project}`">{{ l.project }}</NuxtLink></td>
                  <td class="mono small">{{ l.budget.name }}</td>
                  <td class="small">{{ l.budget.unit === 'tokens' || !l.budget.unit ? cell(l.budget.amount, 'tokens') : '—' }}</td>
                  <td class="small">{{ cell(l.budget.monthly, 'dollars') }}</td>
                  <td class="small">{{ cell(l.budget.yearly, 'dollars') }}</td>
                  <td class="small">{{ l.budget.consumption ? l.budget.consumption.toLocaleString('en') : '—' }}</td>
                  <td class="small">{{ l.budget.policy }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- /.card-body -->
        </div>
        <!-- end::Card -->

        <p v-if="lines.length" class="small text-muted">
          A blank cell is the project's declaration: unlimited, not zero.
          Consumption waits for a gateway to count.
        </p>
      </template>
    </div>
  </div>
</template>
