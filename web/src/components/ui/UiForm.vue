<script setup lang="ts">
import UiButton from './UiButton.vue'
defineProps<{ submitLabel: string; busy?: boolean }>()
defineEmits<{ submit: [] }>()
</script>

<template>
  <form :aria-busy="busy" @submit.prevent="!busy && $emit('submit')">
    <slot />
    <div>
      <UiButton primary type="submit" :disabled="busy">{{
        busy ? 'Сохраняем…' : submitLabel
      }}</UiButton>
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
