<script setup lang="ts">
defineProps<{ primary?: boolean }>()
</script>

<template>
  <button type="button" :class="{ primary }"><slot /></button>
</template>

<style scoped>
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 44px;
  padding: 9px 15px;
  border: 1px solid #ffffff26;
  border-radius: 9px;
  background: #ffffff05;
  color: inherit;
  font: inherit;
  font-weight: 700;
  cursor: pointer;
}
.primary {
  background: #a4f5c2;
  color: #101827;
}
button:enabled:hover {
  box-shadow: inset 0 0 0 40px #ffffff17;
  border-color: #a4f5c2;
}
button:disabled {
  opacity: 0.5;
  cursor: default;
}
</style>
