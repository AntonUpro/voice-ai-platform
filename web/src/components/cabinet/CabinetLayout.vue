<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import OrganizationSwitcher from './OrganizationSwitcher.vue'
import UiMenu from '../ui/UiMenu.vue'

type Organization = { id: string; name: string }
defineProps<{
  organizations: Organization[]
  current?: Organization
  profile: { name: string; email: string }
  navigation: { label: string; to: RouteLocationRaw; active: boolean }[]
}>()
</script>

<template>
  <div class="cabinet">
    <header>
      <RouterLink class="brand" to="/" aria-label="Voice AI Platform — главная">
        <span class="brand-mark" aria-hidden="true">V</span> Voice AI Platform
      </RouterLink>
      <OrganizationSwitcher class="switcher" :organizations="organizations" :current="current" />
      <UiMenu class="profile" label="Профиль">
        <template #trigger>
          <span class="avatar">{{ profile.name.charAt(0) }}</span>
          <span class="name">{{ profile.name }}</span>⌄
        </template>
        <template #default="{ close }">
          <p>{{ profile.name }}<br />{{ profile.email }}</p>
          <slot name="profile" :close="close" />
        </template>
      </UiMenu>
    </header>
    <nav aria-label="Разделы кабинета">
      <RouterLink
        v-for="item in navigation"
        :key="item.label"
        :to="item.to"
        :aria-current="item.active ? 'page' : 'false'"
      >
        <span aria-hidden="true"></span>{{ item.label }}
      </RouterLink>
    </nav>
    <main><slot /></main>
  </div>
</template>

<style scoped>
.cabinet {
  display: grid;
  grid-template-columns: 230px minmax(0, 1fr);
  grid-template-rows: auto 1fr;
  min-height: 100vh;
  font-size: 14px;
  overflow-wrap: anywhere;
}
header {
  grid-column: 1/-1;
  display: grid;
  grid-template-columns: 230px minmax(0, 1fr) auto;
  align-items: center;
  padding: 13px 24px 13px 0;
  border-bottom: 1px solid #ffffff17;
}
.brand {
  padding-left: 24px;
}
.switcher {
  max-width: 420px;
}
.profile {
  max-width: 230px;
}
.avatar {
  display: grid;
  flex: none;
  place-items: center;
  width: 32px;
  height: 32px;
  background: #293c50;
  color: #a4f5c2;
  border-radius: 50%;
}
p {
  padding: 0 12px;
  line-height: 1.8;
  color: #bec8d6;
}
nav {
  padding: 32px 16px;
  border-right: 1px solid #ffffff17;
}
nav a {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 13px 16px;
  border-radius: 9px;
  color: #bec8d6;
  font-weight: 600;
}
nav span {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
}
nav a:hover {
  background: #ffffff08;
}
nav [aria-current='page'] {
  color: #a4f5c2;
  background: #a4f5c211;
}
main {
  margin: 0 auto;
  width: min(100%, 1600px);
  padding: clamp(24px, 4vw, 60px) 32px;
}
@media (max-width: 800px) {
  .cabinet {
    display: block;
  }
  header {
    grid-template-columns: 1fr auto;
    padding: 8px 12px;
  }
  .brand {
    padding-left: 8px;
  }
  .name {
    display: none;
  }
  .switcher {
    grid-column: 1/-1;
    grid-row: 2;
    max-width: none;
  }
  nav {
    display: flex;
    flex-wrap: wrap;
    padding: 10px 12px;
    border: 0;
  }
  main {
    padding: 18px 14px;
  }
}
</style>
