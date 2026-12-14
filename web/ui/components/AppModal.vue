<script setup lang="ts">
// One modal, used by every "add" in the console.
//
// Native <dialog> rather than a modal library: it brings focus trapping, Escape and
// the backdrop with the element, so there is nothing to load and nothing to keep in
// step. A create form is a focused task — it gets the screen, not a strip inside a
// card nobody can find.
const props = defineProps<{ open: boolean; title: string; submit: string; busy?: boolean }>()
const emit = defineEmits<{ close: []; submitted: [] }>()

const el = ref<HTMLDialogElement | null>(null)

watch(() => props.open, (open) => {
  if (!el.value) return
  if (open && !el.value.open) el.value.showModal()
  if (!open && el.value.open) el.value.close()
})

onMounted(() => {
  if (props.open) el.value?.showModal()
})

// Escape is the browser's; it must close the modal and not the page
function onCancel(event: Event) {
  event.preventDefault()
  emit('close')
}

// a click on the dialog itself is a click on the backdrop: the content is a child
function onClick(event: MouseEvent) {
  if (event.target === el.value) emit('close')
}
</script>

<template>
  <dialog ref="el" class="app-modal" @cancel="onCancel" @click="onClick">
    <form @submit.prevent="emit('submitted')">
      <header>
        <h5>{{ title }}</h5>
      </header>
      <div class="app-modal-body">
        <slot />
      </div>
      <footer>
        <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="busy" @click="emit('close')">
          Cancel
        </button>
        <button type="submit" class="btn btn-sm btn-primary" :disabled="busy">{{ submit }}</button>
      </footer>
    </form>
  </dialog>
</template>
