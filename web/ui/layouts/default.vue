<script setup lang="ts">
// The shell: AdminLTE 4's app layout. The sidebar is not a fixed menu — an item is
// shown when the person may act on it, and the server is the one who knows.
const route = useRoute()
const { me } = useApi()

const identity = ref<{ username: string; email: string; groups: string[] } | null>(null)
const error = ref('')

useHead({
  bodyAttrs: { class: 'layout-fixed sidebar-expand-lg bg-body-tertiary' },
})

onMounted(async () => {
  try {
    identity.value = await me()
  } catch (e) {
    error.value = (e as Error).message
  }
})

const initials = computed(() => (identity.value?.username ?? '').slice(0, 2).toUpperCase() || '··')

// Asked of the directory claim the server put in the session, not decided here.
const isAdmin = computed(() => (identity.value?.groups ?? []).includes('chainee-platform'))
</script>

<template>
  <div class="app-wrapper">
    <nav class="app-header navbar navbar-expand bg-body">
      <div class="container-fluid">
        <ul class="navbar-nav">
          <li class="nav-item">
            <a class="nav-link" data-lte-toggle="sidebar" href="#" role="button">☰</a>
          </li>
          <li class="nav-item d-none d-md-block">
            <span class="nav-link fw-semibold">chainee</span>
          </li>
        </ul>
        <ul class="navbar-nav ms-auto">
          <li class="nav-item d-none d-md-block">
            <span class="nav-link font-monospace small" :title="identity?.email">{{ identity?.email }}</span>
          </li>
          <li class="nav-item">
            <a class="nav-link" href="/logout">Sign out</a>
          </li>
        </ul>
      </div>
    </nav>

    <aside class="app-sidebar bg-body-secondary shadow" data-bs-theme="dark">
      <div class="sidebar-brand">
        <a href="/" class="brand-link">
          <span class="brand-text fw-light">{{ initials }} · chainee</span>
        </a>
      </div>
      <div class="sidebar-wrapper">
        <nav class="mt-2">
          <ul class="nav sidebar-menu flex-column" data-lte-toggle="treeview" role="menu">
            <li class="nav-item">
              <NuxtLink to="/" class="nav-link" :class="{ active: route.path === '/' }">
                <i class="nav-icon">▤</i>
                <p>Projects</p>
              </NuxtLink>
            </li>
            <li v-if="isAdmin" class="nav-item">
              <span class="nav-link" title="Not built yet">
                <i class="nav-icon">⚙</i>
                <p>Administration <span class="nav-badge badge text-bg-secondary">soon</span></p>
              </span>
            </li>
          </ul>
        </nav>
        <div v-if="error" class="p-3">
          <div class="notice error small">{{ error }}</div>
        </div>
      </div>
    </aside>

    <main class="app-main">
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
          <slot />
        </div>
      </div>
    </main>

    <footer class="app-footer">
      <div class="float-end d-none d-sm-inline">identity from the directory, permissions from the cluster</div>
      <strong>chainee</strong>
    </footer>
  </div>
</template>
