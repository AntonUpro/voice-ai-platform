<script setup lang="ts">
import { useId, useTemplateRef } from 'vue'
defineOptions({ inheritAttrs: false })
defineProps<{ label: string; error?: string }>()
const value = defineModel<string>({ required: true })
const id = useId()
const input = useTemplateRef('input')
defineExpose({ focus: () => input.value?.focus() })
</script>

<template>
  <div>
    <label :for="id">{{ label }}</label>
    <input
      ref="input"
      v-bind="$attrs"
      :id="id"
      v-model="value"
      :aria-invalid="!!error"
      :aria-describedby="error ? id + '-error' : undefined"
    />
    <span v-if="error" :id="id + '-error'" role="alert">{{ error }}</span>
  </div>
</template>

<style scoped>
label,
span {
  display: block;
  font-size: 13px;
  font-weight: 600;
}
input {
  display: block;
  margin: 7px 0;
  width: 100%;
  min-width: 0;
  padding: 11px 13px;
  font: inherit;
  font-size: 16px;
  color: inherit;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
  color-scheme: dark;
}
input[aria-invalid='true'] {
  border-color: #ef817c;
}
span {
  color: #ffaca8;
  overflow-wrap: anywhere;
}
</style>
