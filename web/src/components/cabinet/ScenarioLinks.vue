<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { identity } from '../../api/identity'
import type { V1ScenarioLink } from '../../api/generated/Api'
import UiButton from '../ui/UiButton.vue'

const props = defineProps<{
  org: string
  agentId?: string
  scenarioId?: string
  editable: boolean
  disabled: boolean
}>()
const links = ref<V1ScenarioLink[]>([])
const busy = ref(false)
const error = ref('')
const choice = ref('')
const connected = computed(() => links.value.filter((l) => l.connected))
const available = computed(() => links.value.filter((l) => !l.connected))
const otherId = (l: V1ScenarioLink) => (props.agentId ? l.scenarioId : l.agentId)
const title = (l: V1ScenarioLink) => (props.agentId ? l.scenarioTitle : l.agentTitle)
const selected = computed(() => available.value.find((l) => otherId(l) === choice.value))
const base = '/app/organizations/' + props.org + (props.agentId ? '/scenarios/' : '/agents/')

async function refresh(link?: V1ScenarioLink, action?: string) {
  busy.value = true
  error.value = ''
  try {
    if (link) {
      try {
        await identity.scenarioServiceChangeScenarioLink(props.org, {
          agentId: link.agentId,
          scenarioId: link.scenarioId,
          action,
        })
      } catch {
        error.value = 'Не удалось изменить связь. Проверьте настройки и права доступа.'
      }
    }
    const { data } = await identity.scenarioServiceListScenarioLinks(
      props.org,
      props.agentId ? { agentId: props.agentId } : { scenarioId: props.scenarioId },
      { cache: 'no-store' },
    )
    links.value = data.links ?? []
    if (!selected.value) choice.value = ''
  } catch {
    links.value = []
    error.value = 'Не удалось загрузить связи.'
  } finally {
    busy.value = false
  }
}
onMounted(() => refresh())
</script>

<template>
  <section class="panel" aria-label="Связи">
    <h2>
      {{ agentId ? 'Подключённые сценарии' : 'Подключённые агенты' }} ·
      {{ connected.length }}
    </h2>
    <div v-for="link in connected" :key="otherId(link)" class="row">
      <div>
        <RouterLink :to="base + otherId(link)">{{ title(link) }}</RouterLink>
        <small v-if="link.isDefault">По умолчанию</small>
        <small v-if="link.incompatibility">{{ link.incompatibility }}</small>
      </div>
      <template v-if="editable">
        <UiButton
          :disabled="busy || disabled || (!link.isDefault && !!link.incompatibility)"
          @click="refresh(link, link.isDefault ? 'clear_default' : 'set_default')"
          >{{ link.isDefault ? 'Снять выбор' : 'Сделать по умолчанию' }}</UiButton
        >
        <UiButton :disabled="busy || disabled" @click="refresh(link, 'disconnect')"
          >Отключить</UiButton
        >
      </template>
    </div>
    <template v-if="editable">
      <div v-if="available.length" class="row">
        <select
          v-model="choice"
          :aria-label="agentId ? 'Выберите сценарий' : 'Выберите агента'"
          :disabled="busy"
        >
          <option value="">
            {{ agentId ? 'Выберите сценарий' : 'Выберите агента' }}
          </option>
          <option v-for="link in available" :key="otherId(link)" :value="otherId(link)">
            {{ title(link) }}
          </option>
        </select>
        <UiButton
          :disabled="busy || disabled || !selected || !!selected.incompatibility"
          @click="refresh(selected, 'connect')"
          >Подключить</UiButton
        >
      </div>
      <p v-else-if="!busy && !error && !connected.length">
        {{ agentId ? 'Сначала создайте сценарий.' : 'Сначала создайте агента.' }}
      </p>
      <p v-if="selected?.incompatibility" role="status">
        {{ selected.incompatibility }}
      </p>
      <small v-if="available.length">Проверяются сохранённые настройки черновиков.</small>
    </template>
    <div v-if="error" role="alert">
      {{ error }} <UiButton @click="refresh()">Обновить</UiButton>
    </div>
  </section>
</template>

<style scoped>
.row {
  margin-block: 12px;
}
.row > div,
select {
  flex: 1 1 210px;
  min-width: 0;
  overflow-wrap: anywhere;
}
small {
  display: block;
}
</style>
