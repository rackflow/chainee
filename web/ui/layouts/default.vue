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
                <p>Overview</p>
              </NuxtLink>
            </li>
          </ul>
        </nav>
        <div v-if="error" class="p-3">
          <div class="notice error small">{{ error }}</div>
        </div>
      </div>
    </aside>

    <!-- each page owns its header: the layout does not know what it is showing -->
    <main class="app-main">
      <slot />
    </main>

    <footer class="app-footer">
      <strong>chainee</strong>
    </footer>
  </div>
</template>
