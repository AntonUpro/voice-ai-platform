<script setup lang="ts">
import UiButton from './UiButton.vue'
defineProps<{ submitLabel: string; busy?: boolean; disabled?: boolean }>()
defineEmits<{ submit: [] }>()

// A fast response can re-enable the button before the second click.
function preventRepeat(event: MouseEvent) {
  if (event.detail > 1) event.preventDefault()
}
</script>

<template>
  <form :aria-busy="busy" @submit.prevent="!busy && !disabled && $emit('submit')">
    <slot />
    <div>
      <UiButton primary type="submit" :disabled="busy || disabled" @click="preventRepeat">
        {{ busy ? 'Отправляем…' : submitLabel }}
      </UiButton>
      <slot name="actions" />
    </div>
  </form>
</template>

<style scoped>
form {
  display: grid;
  gap: 16px;
}
form > div {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
</style>
