<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { identity, requestError, sessionChanges } from '../api/identity'
import UiNotice from '../components/ui/UiNotice.vue'
import UiButton from '../components/ui/UiButton.vue'
import CabinetDemo from './CabinetDemo.vue'

const route = useRoute()
const router = useRouter()
const profile = ref<{ name: string; email: string }>()
const error = ref('')
const busy = ref(false)
const logoutError = ref('')
let pending: AbortController | undefined

function clear() {
  pending?.abort()
  profile.value = undefined
  error.value = ''
  logoutError.value = ''
}

async function check() {
  pending?.abort()
  if (busy.value) return
  error.value = ''
  pending = new AbortController()
  const { signal } = pending
  try {
    const { data } = await identity.identityServiceGetProfile({
      signal,
      cache: 'no-store',
    })
    if (signal.aborted) return
    if (!data?.name || !data.email) throw new Error()
    profile.value = { name: data.name, email: data.email }
  } catch (reason) {
    if (signal.aborted) return
    profile.value = undefined
    if (reason instanceof Response && reason.status === 401) {
      await router.replace('/login')
    } else {
      error.value = requestError(reason)
    }
  }
}

async function logout() {
  if (busy.value) return
  pending?.abort()
  busy.value = true
  logoutError.value = ''
  try {
    await identity.identityServiceLogout()
  } catch (reason) {
    if (!(reason instanceof Response && reason.status === 401)) {
      logoutError.value = requestError(reason)
      return
    }
  } finally {
    busy.value = false
  }
  clear()
  sessionChanges.postMessage('logout')
  await router.replace('/login')
}

function refresh() {
  clear()
  void check()
}

function restore(event: PageTransitionEvent) {
  if (event.persisted) refresh()
}

watch(() => route.fullPath, check, { immediate: true })
window.addEventListener('focus', check)
window.addEventListener('pagehide', clear)
window.addEventListener('pageshow', restore)
sessionChanges.addEventListener('message', refresh)
onUnmounted(() => {
  clear()
  window.removeEventListener('focus', check)
  window.removeEventListener('pagehide', clear)
  window.removeEventListener('pageshow', restore)
  sessionChanges.removeEventListener('message', refresh)
})
</script>

<template>
  <CabinetDemo
    v-if="profile"
    :key="profile.email"
    :profile="profile"
    :busy="busy"
    :logout-error="logoutError"
    @logout="logout"
  />
  <main v-else>
    <UiNotice v-if="error" error>
      {{ error }}
      <template #action><UiButton @click="check">Повторить</UiButton></template>
    </UiNotice>
    <p v-else role="status">Проверяем сессию…</p>
  </main>
</template>

<style scoped>
main {
  max-width: 540px;
  margin: 10vh auto;
  padding: 20px;
}
</style>
