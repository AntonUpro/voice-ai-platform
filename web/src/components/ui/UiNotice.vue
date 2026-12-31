<script setup lang="ts">
import UiButton from './UiButton.vue'
defineProps<{ error?: boolean; dismissible?: boolean }>()
defineEmits<{ dismiss: [] }>()
</script>

<template>
  <div :role="error ? 'alert' : 'status'">
    <span><slot /></span>
    <slot name="action" />
    <UiButton v-if="dismissible" aria-label="Закрыть уведомление" @click="$emit('dismiss')"
      >×</UiButton
    >
  </div>
</template>

<style scoped>
div {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  background: #a4f5c210;
  color: #a4f5c2;
  padding: 12px 16px;
  border-radius: 10px;
}
span {
  flex: 1 1 180px;
  overflow-wrap: anywhere;
}
[role='alert'] {
  background: #ef817c13;
  color: #ffaca8;
}
</style>
