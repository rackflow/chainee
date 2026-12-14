<script setup lang="ts">
// The shell: AdminLTE 4's app layout.
//
// The menu is the whole platform, in the order it was asked for. Items that are not
// built are shown and disabled: a menu that grows an entry at a time tells you nothing
// about where the tool is going, and a link that goes nowhere is worse than a grey
// word. What a person may act on is the server's answer, not this file's.
const route = useRoute()
const { me } = useApi()

const identity = ref<{ username: string; email: string; groups: string[]; projects: string[] } | null>(null)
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

// the directory claim the server put in the session, not a decision taken here
const isPlatform = computed(() => (identity.value?.groups ?? []).includes('chainee-platform'))
// a person with no project has nothing to see behind Projects or Teams
const hasProjects = computed(() => (identity.value?.projects ?? []).length > 0)

type Item = { label: string; to: string; built: boolean; when?: boolean }

const menu = computed<Item[]>(() => [
  { label: 'Dashboard', to: '/', built: true },
  { label: 'Budget', to: '/budget', built: false },
  { label: 'Projects', to: '/projects', built: true, when: hasProjects.value },
  { label: 'Teams', to: '/teams', built: false, when: hasProjects.value },
  { label: 'Agents', to: '/agents', built: false },
  { label: 'Messages', to: '/messages', built: false },
  { label: 'Templates', to: '/templates', built: false, when: isPlatform.value },
  { label: 'Administration', to: '/administration', built: false, when: isPlatform.value },
])

const visible = computed(() => menu.value.filter((i) => i.when === undefined || i.when))
const isActive = (to: string) => (to === '/' ? route.path === '/' : route.path.startsWith(to))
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
            <li v-for="item in visible" :key="item.label" class="nav-item">
              <NuxtLink v-if="item.built" :to="item.to" class="nav-link" :class="{ active: isActive(item.to) }">
                <p>{{ item.label }}</p>
              </NuxtLink>
              <span v-else class="nav-link nav-link-unbuilt" aria-disabled="true" :title="`${item.label}: not built yet`">
                <p>
                  {{ item.label }}
                  <span class="visually-hidden">(not built yet)</span>
                </p>
              </span>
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
