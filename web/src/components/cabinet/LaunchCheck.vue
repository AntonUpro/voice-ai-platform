<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { identity } from '../../api/identity'
import type {
  HttpResponse,
  RpcStatus,
  V1LaunchOption,
  V1ScenarioVariable,
} from '../../api/generated/Api'
import UiButton from '../ui/UiButton.vue'
import SimulationChat from './SimulationChat.vue'

const props = defineProps<{
  org: string
  agentId?: string
  scenarioId?: string
  version?: number
}>()
const options = ref<V1LaunchOption[]>([])
const drafts = ref(false)
const index = ref(0)
const pair = computed(() => options.value[index.value])
const agent = ref(0)
const scenario = ref(0)
const testOnly = computed(() => !agent.value || !scenario.value)
const busy = ref(false)
const error = ref('')
const result = ref('')
// Set by a successful check. The chat starts with the checked selection.
const checked = ref<V1ScenarioVariable[]>()

function versions(latest = 0) {
  if (!drafts.value) return [latest]
  return Array.from({ length: latest }, (_, i) => latest - i)
}

function choose() {
  agent.value = pair.value?.agentVersion ?? 0
  scenario.value = pair.value?.scenarioVersion ?? 0
}
watch(index, choose)
watch([agent, scenario, index], () => {
  result.value = error.value = ''
  checked.value = undefined
})

async function refresh() {
  if (busy.value) return
  busy.value = true
  result.value = error.value = ''
  checked.value = undefined
  try {
    const { data } = await identity.scenarioServiceListLaunchOptions(
      props.org,
      props.agentId ? { agentId: props.agentId } : { scenarioId: props.scenarioId },
      { cache: 'no-store' },
    )
    drafts.value = !!data.canTestDrafts
    options.value = data.options ?? []
    if (props.scenarioId && (drafts.value || props.version)) {
      options.value.push({
        scenarioId: props.scenarioId,
        scenarioVersion: options.value[0]?.scenarioVersion ?? props.version,
        agentTitle: 'Без агента · только логика сценария',
      })
    }
    index.value = 0
    choose()
  } catch {
    options.value = []
    error.value = 'Не удалось загрузить варианты запуска.'
  } finally {
    busy.value = false
  }
}

async function check() {
  const p = pair.value
  if (!p) return
  busy.value = true
  result.value = error.value = ''
  checked.value = undefined
  try {
    const { data } = await identity.scenarioServiceCheckLaunch(props.org, {
      agentId: p.agentId,
      scenarioId: p.scenarioId,
      agentVersion: agent.value,
      scenarioVersion: scenario.value,
      testOnly: testOnly.value,
    })
    const agentLabel = p.agentId
      ? 'Агент ' + (agent.value ? 'v' + agent.value : '· черновик ' + data.agentRevision)
      : 'Без агента'
    const scenarioLabel =
      'сценарий ' + (scenario.value ? 'v' + scenario.value : '· черновик ' + data.scenarioRevision)
    result.value = [
      testOnly.value ? 'Доступно для теста' : 'Пара готова к запуску',
      agentLabel + ', ' + scenarioLabel,
      data.mode === 'hybrid' ? 'Hybrid' : 'Scripted',
      data.language,
    ].join(' · ')
    checked.value = data.variables?.items ?? []
  } catch (e) {
    const response = e as HttpResponse<unknown, RpcStatus>
    error.value =
      response?.error?.code === 9
        ? (response.error.message ?? 'Настройки несовместимы.')
        : 'Пара недоступна. Обновите список и проверьте связь и версии.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <details
    class="panel launch"
    @toggle="($event.target as HTMLDetailsElement).open && !pair && refresh()"
  >
    <summary>Конфигурация запуска</summary>
    <fieldset :disabled="busy">
      <template v-if="pair">
        <label
          >{{ agentId ? 'Сценарий для запуска' : 'Агент для запуска' }}
          <select v-model="index">
            <option v-for="(p, i) in options" :key="i" :value="i">
              {{ agentId ? p.scenarioTitle : p.agentTitle
              }}{{ agentId && p.isDefault ? ' · по умолчанию' : '' }}
            </option>
          </select></label
        >
        <div class="row">
          <label v-if="pair.agentId"
            >Версия агента
            <select v-model="agent" aria-label="Версия агента">
              <option v-for="n in versions(pair.agentVersion)" :key="n" :value="n">v{{ n }}</option>
              <option v-if="drafts" :value="0">Черновик</option>
            </select></label
          >
          <label
            >Версия сценария
            <select v-model="scenario" aria-label="Версия сценария">
              <option v-for="n in versions(pair.scenarioVersion)" :key="n" :value="n">
                v{{ n }}
              </option>
              <option v-if="drafts" :value="0">Черновик</option>
            </select></label
          >
        </div>
        <p v-if="testOnly">Только для теста. Используются сохранённые настройки.</p>
      </template>
      <p v-else-if="!busy && !error">Нет доступных конфигураций.</p>
      <div class="row">
        <UiButton v-if="pair" primary @click="check">Проверить конфигурацию</UiButton>
        <UiButton @click="refresh">Обновить список</UiButton>
      </div>
    </fieldset>
    <p v-if="result" role="status">{{ result }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <SimulationChat
      v-if="checked && pair"
      :org="org"
      :synthetic-only="!drafts"
      :debug-available="drafts"
      :agent-id="pair.agentId"
      :scenario-id="pair.scenarioId!"
      :agent-version="agent"
      :scenario-version="scenario"
      :test-only="testOnly"
      :variables="checked"
    />
  </details>
</template>
<style scoped>
summary {
  cursor: pointer;
  font-weight: 700;
}
fieldset {
  border: 0;
  margin: 0;
  padding: 0;
  min-width: 0;
}
label {
  display: grid;
  gap: 6px;
  flex: 1 1 180px;
  min-width: 0;
}
select {
  width: 100%;
  min-width: 0;
}
.row,
fieldset > label {
  margin-top: 14px;
}
[role='status'] {
  color: #a4f5c2;
}
[role='alert'] {
  color: #ffb2b2;
}
@media (max-width: 720px) {
  details[open] {
    position: fixed;
    inset: 0;
    z-index: 100;
    margin: 0;
    overflow: auto;
    overscroll-behavior: contain;
    border-radius: 0;
    background: #141d30;
  }
  details[open] summary {
    position: sticky;
    top: 0;
    z-index: 1;
    background: #141d30;
    padding-block: 12px;
  }
  details[open] summary::after {
    content: 'Свернуть';
    float: right;
    font-weight: 400;
  }
  :global(body:has(details.launch[open])) {
    overflow: hidden;
  }
}
</style>
