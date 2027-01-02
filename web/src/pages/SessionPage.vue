<script setup lang="ts">
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  identity,
  passwordRejected,
  requestError,
  sessionChanges,
  invitationLink,
} from '../api/identity'
import {
  canManage,
  ownershipRestriction,
  loadCabinet,
  settings,
  type Cabinet,
  type Run,
} from '../components/cabinet/cabinet'
import CabinetLayout from '../components/cabinet/CabinetLayout.vue'
import ScenariosPage from './ScenariosPage.vue'
import AgentsPage from './AgentsPage.vue'
import AuditPage from './AuditPage.vue'
import PersonalPage from './PersonalPage.vue'
import SettingsPage from './SettingsPage.vue'
import MembersPage from './MembersPage.vue'
import OnboardingWizard from '../components/cabinet/OnboardingWizard.vue'
import UiNotice from '../components/ui/UiNotice.vue'
import UiButton from '../components/ui/UiButton.vue'

const route = useRoute()
const router = useRouter()
const data = shallowRef<Cabinet>()
const error = ref('')
const notice = ref('')
const busy = ref(false)
const auditTokens = ref<string[]>([])
let pending: AbortController | undefined
const navigation = computed(() => {
  const current = data.value?.current
  const items = [
    { label: 'Мои организации', to: '/app/organizations' },
    { label: 'Профиль', to: '/app/profile' },
  ]
  if (current) {
    if (canManage(current.role))
      items.unshift(
        {
          label: 'Сотрудники',
          to: '/app/organizations/' + current.id + '/members',
        },
        {
          label: 'Журнал аудита',
          to: '/app/organizations/' + current.id + '/audit',
        },
      )
    items.unshift({
      label: 'Сценарии',
      to: '/app/organizations/' + current.id + '/scenarios',
    })
    items.unshift({
      label: 'Агенты',
      to: '/app/organizations/' + current.id + '/agents',
    })
    items.unshift({ label: 'Настройки', to: settings(current.id) })
  }
  return items.map((item) => ({
    ...item,
    active:
      route.path === item.to ||
      (route.name === 'agents' && item.to.endsWith('/agents')) ||
      (route.name === 'scenarios' && item.to.endsWith('/scenarios')),
  }))
})

function clear() {
  pending?.abort()
  data.value = undefined
  busy.value = false
  error.value = notice.value = ''
}

function signIn() {
  const cabinetPath = route.path
  clear()
  return router.replace({ path: '/login', state: { cabinetPath } })
}

function begin() {
  pending?.abort()
  pending = new AbortController()
  return pending.signal
}

async function load(retry = true, remember = false, signal = begin()): Promise<void> {
  const id = String(route.params.organizationId ?? '')
  const restricted =
    route.name === 'members' || route.name === 'audit' || route.name === 'onboarding'
  try {
    const next = await loadCabinet(route, signal, auditTokens.value.at(-1))
    if (signal.aborted) return
    const key = 'last-organization:' + next.profile.email
    if (route.path === '/app') {
      const last = localStorage.getItem(key)
      const target = last
        ? next.active.find((o) => o.id === last)
        : next.active.length === 1
          ? next.active[0]
          : undefined
      return void router.replace(target ? settings(target.id) : '/app/organizations')
    }
    if (id && (!next.current || (restricted && !canManage(next.current.role)))) {
      data.value = undefined
      return void router.replace(next.current ? settings(id) : '/app/organizations')
    }
    if (next.current && remember) localStorage.setItem(key, id)

    if (error.value === refreshError) error.value = ''
    data.value = next
  } catch (reason) {
    if (signal.aborted) return
    if (reason instanceof Response && reason.status === 401) return void signIn()
    // A failed background refresh must not unmount an open draft.
    if (
      data.value &&
      (route.params.agentId || route.params.scenarioId || route.name === 'onboarding') &&
      (!(reason instanceof Response) || reason.status >= 500)
    ) {
      error.value = refreshError
      return
    }
    data.value = undefined
    if (reason instanceof Response && [403, 404].includes(reason.status) && retry) {
      await load(false, remember, signal)
      return
    }
    error.value =
      reason instanceof Response && [403, 404].includes(reason.status)
        ? 'Не удалось обновить права доступа. Повторите загрузку.'
        : requestError(reason)
  }
}

const run: Run = async (action, message, destination) => {
  if (busy.value) return
  const signal = begin()
  busy.value = true
  error.value = notice.value = ''
  try {
    const result = await action()
    if (signal.aborted) return
    if (destination === '/login') {
      clear()
      sessionChanges.postMessage('logout')
      await router.replace(destination)
      return
    }
    const target = destination ?? (typeof result === 'string' ? result : undefined)
    if (target && route.path !== target) {
      await router.replace(target)
      return
    }
    await load(true, false, signal)
    if (signal.aborted) return
    busy.value = false
    if (data.value) notice.value = message
  } catch (reason) {
    if (signal.aborted) return
    busy.value = false
    const status = reason instanceof Response ? reason.status : 0
    if (status === 401) {
      await signIn()
      return
    }
    if (status === 403 || status === 404) {
      data.value = undefined
      error.value = 'Действие больше недоступно. Проверьте актуальные права и данные.'
      await load()
    } else if (status === 400) {
      const detail = (reason as { error?: { message?: string } }).error?.message
      if (detail === 'transfer ownership or wait for organization cleanup to be queued') {
        error.value = ownershipRestriction
      } else if (reason instanceof Response && passwordRejected(reason)) {
        error.value =
          'Выберите другой пароль. Распространённые пароли и пароли из утечек запрещены.'
      } else if (detail === 'incompatible or unavailable agent speech') {
        error.value =
          'Голос, модели или параметры несовместимы. Проверьте настройки речи и доступность моделей.'
      } else if (detail === 'incorrect current password') {
        error.value = 'Неверный пароль. Попробуйте ещё раз.'
      } else if (detail === 'invalid organization settings') {
        error.value = 'Проверьте название и часовой пояс организации.'
      } else error.value = 'Проверьте введённые данные.'
    } else if (status === 409) {
      error.value =
        route.name === 'agents' || route.name === 'scenarios'
          ? 'Черновик изменён другим сотрудником. Скопируйте свои правки и обновите страницу.'
          : 'Пользователь уже приглашён или состоит в организации.'
    } else error.value = requestError(reason)
  }
  window.scrollTo(0, 0)
}

function changeAuditPage(token?: string) {
  if (token) auditTokens.value.push(token)
  else auditTokens.value.pop()
  clear()
  void load()
  window.scrollTo(0, 0)
}

function refresh() {
  auditTokens.value = []
  clear()
  void load(true, true)
}
const refreshError = 'Не удалось обновить кабинет. Проверьте подключение.'
function focus() {
  if (!busy.value && data.value) void load()
}
function restore(event: PageTransitionEvent) {
  if (event.persisted) refresh()
}
watch(
  () => route.fullPath,
  () => {
    if (route.name !== 'organizations') invitationLink.token = invitationLink.id = ''
    refresh()
  },
  { immediate: true },
)
window.addEventListener('focus', focus)
window.addEventListener('pagehide', clear)
window.addEventListener('pageshow', restore)
sessionChanges.addEventListener('message', refresh)
onUnmounted(() => {
  clear()
  window.removeEventListener('focus', focus)
  window.removeEventListener('pagehide', clear)
  window.removeEventListener('pageshow', restore)
  sessionChanges.removeEventListener('message', refresh)
})
</script>

<template>
  <CabinetLayout
    v-if="data"
    :key="data.profile.email"
    :current="data.current"
    :organizations="data.active"
    :profile="data.profile"
    :navigation="navigation"
  >
    <template #profile="{ close }">
      <RouterLink to="/app/profile" @click="close">Профиль</RouterLink>
      <button
        type="button"
        :disabled="busy"
        @click="
          () => {
            close()
            run(() => identity.identityServiceLogout(), '', '/login')
          }
        "
      >
        Выйти
      </button>
    </template>
    <UiNotice v-if="error || notice" :error="!!error" dismissible @dismiss="error = notice = ''">{{
      error || notice
    }}</UiNotice>
    <p v-if="busy" role="status">Сохраняем изменения…</p>
    <div
      class="workspace"
      :key="
        route.name === 'agents' || route.name === 'scenarios' || route.name === 'onboarding'
          ? [route.path, data.current?.role, data.profile.email].join('|')
          : [
              route.path,
              data.current?.role,
              data.current?.name,
              data.current?.timezone,
              data.profile.name,
            ].join('|')
      "
      :inert="busy"
    >
      <AgentsPage
        v-if="data.current && route.name === 'agents'"
        :organization="data.current"
        :agents="data.agents"
        :models="data.models"
        :agent="data.agent"
        :run="run"
      />
      <ScenariosPage
        v-else-if="data.current && route.name === 'scenarios'"
        :organization="data.current"
        :list="data.scenarios"
        :scenario="data.scenario"
        :run="run"
      />
      <AuditPage
        v-else-if="data.current && route.name === 'audit'"
        :audit="data.audit"
        :page="auditTokens.length + 1"
        @change="changeAuditPage"
      />
      <MembersPage
        v-else-if="data.current && route.name === 'members'"
        :organization="data.current"
        :members="data.members"
        :invitations="data.invitations"
        :run="run"
      />
      <OnboardingWizard
        v-else-if="data.current && route.name === 'onboarding'"
        :organization="data.current"
        :models="data.models"
        :agents="data.agents"
        :list="data.scenarios"
        :email="data.profile.email"
      />
      <SettingsPage
        v-else-if="data.current"
        :organization="data.current"
        :members="data.members"
        :transfer="data.transfer"
        :agents="data.agents"
        :scenarios="data.scenarios"
        :email="data.profile.email"
        :run="run"
      />
      <PersonalPage v-else :data="data" :run="run" />
    </div>
  </CabinetLayout>
  <main v-else class="loading">
    <UiNotice v-if="error" error
      >{{ error
      }}<template #action><UiButton @click="refresh">Повторить</UiButton></template></UiNotice
    >
    <p v-else role="status">Загружаем кабинет…</p>
  </main>
</template>

<style>
.loading {
  max-width: 540px;
  margin: 10vh auto;
  padding: 20px;
}
.workspace {
  line-height: 1.55;
}
.workspace h1 {
  font-size: clamp(30px, 4vw, 44px);
  letter-spacing: -0.045em;
  line-height: 1.15;
  margin: 16px 0 26px;
}
.workspace h2 {
  font-size: 19px;
  margin: 0 0 16px;
}
.workspace p,
.workspace small {
  color: #bec8d6;
}
.workspace small {
  display: block;
  font-size: 13px;
}
.workspace .panel {
  padding: clamp(14px, 2.5vw, 24px);
  margin: 18px 0;
  border: 1px solid #ffffff17;
  border-radius: 14px;
  background: linear-gradient(140deg, #182335, #131e2d);
}
.workspace .row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 14px 0;
}
.workspace .row + .row {
  border-top: 1px solid #ffffff17;
}
.workspace a {
  color: #a4f5c2;
  font-weight: 700;
}
.workspace form {
  grid-template-columns: minmax(0, 1fr);
}
.workspace .compact-form,
.workspace .danger form {
  grid-template-columns: minmax(0, 560px);
}
.workspace .paired-form {
  container-type: inline-size;
}
.workspace form .field-pair {
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr);
}
@container (min-width: 720px) {
  .workspace form .field-pair {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
.workspace select {
  display: block;
  font: inherit;
  font-size: 16px;
  margin: 7px 0;
  width: 100%;
  min-width: 0;
  padding: 11px;
  color: inherit;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
}
.workspace .danger {
  border-color: #ef817c66;
}
.workspace .danger h2 {
  color: #ffaca8;
}
</style>
