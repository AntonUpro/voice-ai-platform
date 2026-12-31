<script setup lang="ts">
import { ref, useId, useTemplateRef } from 'vue'
const props = defineProps<{ label?: string; alignLeft?: boolean }>()
const open = ref(false)
const id = useId()
const trigger = useTemplateRef('trigger')

function close() {
  if (!open.value) return
  open.value = false
  trigger.value?.focus()
}
function leave(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null))
    open.value = false
}
</script>

<template>
  <div class="menu" @focusout="leave" @keydown.esc="close">
    <button
      ref="trigger"
      type="button"
      :aria-label="props.label"
      :aria-expanded="open"
      :aria-controls="id"
      @click="open = !open"
    >
      <slot name="trigger" />
    </button>
    <div v-show="open" :id="id" class="options" :class="{ left: alignLeft }">
      <slot :close="close" />
    </div>
  </div>
</template>

<style scoped>
.menu {
  position: relative;
  min-width: 0;
}
button,
.options :deep(a),
.options :deep(button) {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 44px;
  border: 0;
  border-radius: 8px;
  padding: 9px 12px;
  background: transparent;
  color: inherit;
  text-align: left;
  font: inherit;
  cursor: pointer;
  overflow-wrap: anywhere;
}
button:hover,
button[aria-expanded='true'],
.options :deep(a:hover),
.options :deep(button:hover) {
  background: #ffffff0d;
}
.options {
  position: absolute;
  z-index: 3;
  right: 0;
  top: calc(100% + 5px);
  width: min(320px, 78vw);
  max-height: 55dvh;
  overflow: auto;
  padding: 8px;
  border: 1px solid #ffffff29;
  border-radius: 12px;
  background: #1e2b40;
  box-shadow: 0 16px 36px #060e1c88;
}
.left {
  left: 0;
  right: auto;
}
</style>
