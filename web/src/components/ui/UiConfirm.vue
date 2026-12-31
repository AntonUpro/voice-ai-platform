<script setup lang="ts">
import { onMounted, useId, useTemplateRef } from 'vue'
import UiButton from './UiButton.vue'
defineProps<{ title: string; confirmLabel: string }>()
defineEmits<{ confirm: []; cancel: [] }>()
const dialog = useTemplateRef('dialog')
const id = useId()
onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog
    ref="dialog"
    :aria-labelledby="id"
    @cancel.prevent="
      () => {
        dialog?.close()
        $emit('cancel')
      }
    "
  >
    <h2 :id="id">{{ title }}</h2>
    <slot />
    <footer>
      <UiButton
        autofocus
        @click="
          () => {
            dialog?.close()
            $emit('cancel')
          }
        "
        >Отмена</UiButton
      >
      <UiButton
        primary
        @click="
          () => {
            dialog?.close()
            $emit('confirm')
          }
        "
        >{{ confirmLabel }}</UiButton
      >
    </footer>
  </dialog>
</template>

<style scoped>
dialog {
  width: min(420px, 90vw);
  padding: 24px;
  background: #182335;
  color: inherit;
  border: 1px solid #ffffff26;
  border-radius: 16px;
  overflow-wrap: anywhere;
}
dialog::backdrop {
  background: #060d1dcc;
}
h2 {
  margin: 0 0 12px;
  font-size: 21px;
}
footer {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  justify-content: flex-end;
  margin-top: 24px;
}
</style>
