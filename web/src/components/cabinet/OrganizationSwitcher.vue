<script setup lang="ts">
import UiMenu from '../ui/UiMenu.vue'
type Organization = { id: string; name: string }
defineProps<{ current?: Organization; organizations: Organization[] }>()
</script>

<template>
  <UiMenu align-left>
    <template #trigger>
      <span v-if="current"
        ><small>Организация · {{ current.id }}</small
        >{{ current.name }}</span
      >
      <span v-else>Мои организации</span>
      <span aria-hidden="true">⌄</span>
    </template>
    <template #default="{ close }">
      <RouterLink
        v-for="org in organizations"
        :key="org.id"
        :to="{ name: 'cabinet', params: { organizationId: org.id } }"
        @click="close"
      >
        <span
          ><small>{{ org.id }}</small
          >{{ org.name }}</span
        >
        <span v-if="org.id === current?.id" aria-hidden="true">✓</span>
      </RouterLink>
      <RouterLink to="/app/organizations" @click="close">Мои организации</RouterLink>
    </template>
  </UiMenu>
</template>

<style scoped>
span:first-child {
  flex: 1;
  font-weight: 600;
}
small {
  display: block;
  font:
    12px 'DM Mono',
    monospace;
  color: #a4f5c2;
  margin-bottom: 4px;
}
.router-link-active {
  background: #a4f5c213;
}
</style>
