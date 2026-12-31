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
      <a class="docs-link" href="http://localhost:8081" target="_blank" rel="noreferrer">
        API docs <span aria-hidden="true">↗</span>
      </a>
    </header>
    <main>
      <RouterView />
    </main>
  </div>
</template>
