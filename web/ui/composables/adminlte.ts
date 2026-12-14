// AdminLTE's own scripts, wired into the SPA.
//
// The library's modules (card collapse, direct chat, treeview…) find their
// elements by class when the document loads, and the SPA renders after that, so
// the entry point re-initializes once per component mount and again on route
// change. Importing the bundle is enough: it runs its own DOMContentLoaded
// handler, and we call initialize() whenever a new view appears.
import { initialize, teardown } from 'admin-lte'

export function useAdminLTE() {
  onMounted(() => {
    nextTick(() => initialize())
  })
  onUnmounted(() => {
    // AdminLTE keeps a lifecycle-callback registry per page; leaving a route
    // registered means the next mount binds to a detached element.
    teardown()
  })
}
