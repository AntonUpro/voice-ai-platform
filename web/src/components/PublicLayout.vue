<script setup lang="ts">
import { RouterLink, RouterView } from 'vue-router'
</script>

<template>
  <div class="app-shell">
    <header class="topbar">
      <RouterLink class="brand" to="/" aria-label="Voice AI Platform — главная">
        <span class="brand-mark" aria-hidden="true">V</span>
        <span>Voice AI Platform</span>
      </RouterLink>
      <nav v-if="$route.path === '/'">
        <RouterLink to="/app">Войти</RouterLink>
        <a class="docs-link" href="http://localhost:8081" target="_blank" rel="noreferrer">
          API docs <span aria-hidden="true">↗</span>
        </a>
      </nav>
    </header>
    <main>
      <RouterView :key="$route.path" />
    </main>
  </div>
</template>

<style scoped>
nav {
  display: flex;
  align-items: center;
  gap: 24px;
  font-size: 14px;
  font-weight: 700;
  color: #a4f5c2;
}
@media (max-width: 440px) {
  nav {
    flex-direction: column;
    align-items: end;
    gap: 8px;
  }
}
</style>
