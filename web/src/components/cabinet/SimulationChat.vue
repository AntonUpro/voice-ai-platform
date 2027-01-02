<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { identity } from '../../api/identity'
import type {
  HttpResponse,
  RpcStatus,
  V1ScenarioVariable,
  V1Simulation,
} from '../../api/generated/Api'
import { variableTypes } from './scenarioVariables'
import UiButton from '../ui/UiButton.vue'
import UiField from '../ui/UiField.vue'

const props = defineProps<{
  org: string
  agentId?: string
  scenarioId: string
  agentVersion: number
  scenarioVersion: number
  testOnly: boolean
  syntheticOnly: boolean
  variables: V1ScenarioVariable[]
}>()
const inputs = ref<string[]>(props.variables.map(() => ''))
const lines = ref<{ agent: boolean; text: string }[]>([])
const id = ref('')
let position = 0
let pending: { kind: string; text: string; eventId: string; expectedPosition: number } | undefined
const modelFailed = ref(false)
const answer = ref('')
const ending = ref('')
const error = ref('')
const busy = ref(false)

const stops: Record<string, string> = {
  max_steps: 'Остановлено: превышен лимит шагов',
  max_clarifications: 'Остановлено: исчерпан лимит уточнений',
  no_response: 'Остановлено: абонент не ответил',
}

function fillExamples() {
  inputs.value = props.variables.map((v) => v.example ?? '')
}

function failure(e: unknown) {
  const response = e as HttpResponse<unknown, RpcStatus>
  switch (response?.error?.code) {
    case 10:
      return 'Ответ уже обрабатывается или шаг изменился. Повторите прежний ответ или начните заново.'
    case 9:
      return response.error.message ?? 'Настройки несовместимы.'
    case 5:
      return 'Проверка завершена или недоступна. Начните заново.'
    case 7:
      return 'Недостаточно прав для этой проверки.'
    default:
      return 'Не удалось выполнить запрос. Попробуйте ещё раз.'
  }
}

function show(s: V1Simulation | undefined) {
  position = s?.position ?? 0
  modelFailed.value = !!s?.modelFailed
  pending = undefined
  if (s?.text) lines.value.push({ agent: true, text: s.text })
  id.value = s?.id ?? ''
  if (s?.outcome === 'finish')
    ending.value = s.result
      ? `Итог: ${s.result.name} (${s.result.code})`
      : 'Итог: завершено без бизнес-результата'
  else if (s?.outcome) ending.value = stops[s.outcome] ?? 'Остановлено'
}

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = failure(e)
  } finally {
    busy.value = false
  }
}

function stopQuietly() {
  if (id.value) identity.scenarioServiceStopSimulation(props.org, id.value).catch(() => {})
  id.value = ''
}

const start = () =>
  run(async () => {
    stopQuietly()
    lines.value = []
    answer.value = ''
    modelFailed.value = false
    ending.value = ''
    const values = Object.fromEntries(props.variables.map((v, i) => [v.name!, inputs.value[i]]))
    const { data } = await identity.scenarioServiceStartSimulation(props.org, {
      agentId: props.agentId,
      scenarioId: props.scenarioId,
      agentVersion: props.agentVersion,
      scenarioVersion: props.scenarioVersion,
      testOnly: props.testOnly,
      values: props.syntheticOnly ? undefined : values,
    })
    if (data.problem) {
      const p = data.problem
      error.value = [p.step, p.field, p.message].filter(Boolean).join(' · ')
      return
    }
    show(data.simulation)
  })

const send = (kind: 'text' | 'repeat' | 'silence') =>
  run(async () => {
    const text = kind === 'text' ? answer.value.trim() : ''
    if (kind === 'text' && !text) return
    if (pending?.kind !== kind || pending.text !== text) {
      pending = {
        eventId: crypto.randomUUID(),
        expectedPosition: position,
        kind,
        text,
      }
    }
    const { data } = await identity.scenarioServiceSendSimulationEvent(props.org, id.value, pending)
    lines.value.push({
      agent: false,
      text: kind === 'text' ? text : kind === 'repeat' ? '«Повторите»' : '… молчание',
    })
    answer.value = ''
    show(data.simulation)
  })

const stop = () =>
  run(async () => {
    await identity.scenarioServiceStopSimulation(props.org, id.value)
    id.value = ''
    ending.value = 'Проверка остановлена'
  })

onBeforeUnmount(stopQuietly)
</script>

<template>
  <section class="chat">
    <h3>Проверка в чате</h3>
    <small>Синтетические данные. Симуляция не звонит и не попадает в историю звонков.</small>
    <p v-if="syntheticOnly">Для проверки используются примеры из опубликованного сценария.</p>
    <fieldset v-else :disabled="busy || !!id">
      <UiField
        v-for="(v, i) in variables"
        :key="v.name"
        v-model="inputs[i]"
        :label="
          [
            v.name,
            v.description,
            variableTypes[v.type ?? '']?.hint,
            v.required ? 'Обязательно' : '',
          ]
            .filter(Boolean)
            .join(' · ')
        "
        :name="'simulation-' + i"
        :placeholder="v.required ? '' : v.defaultValue"
      />
    </fieldset>
    <div class="row">
      <UiButton
        v-if="variables.length && !syntheticOnly"
        :disabled="busy || !!id"
        @click="fillExamples"
        >Заполнить примерами</UiButton
      >
      <!-- A restart stops the running test and keeps the data it started with. -->
      <UiButton primary :disabled="busy" @click="start">{{
        lines.length ? 'Начать заново' : 'Начать проверку'
      }}</UiButton>
    </div>
    <ol v-if="lines.length" aria-label="Диалог">
      <li v-for="(line, i) in lines" :key="i" :class="{ agent: line.agent }">
        <small>{{ line.agent ? 'Агент' : 'Абонент' }}</small>
        <p>{{ line.text }}</p>
      </li>
    </ol>
    <p v-if="modelFailed" role="alert">
      Сбой модели. Сценарий обрабатывает ответ как неопределённый.
    </p>
    <form v-if="id" @submit.prevent="send('text')">
      <fieldset :disabled="busy">
        <UiField
          v-model="answer"
          label="Ответ абонента"
          name="simulation-answer"
          autocomplete="off"
        />
        <div class="row">
          <UiButton primary type="submit">Ответить</UiButton>
          <UiButton @click="send('silence')">Молчание</UiButton>
          <UiButton @click="send('repeat')">Просьба повторить</UiButton>
          <UiButton @click="stop">Остановить</UiButton>
        </div>
      </fieldset>
    </form>
    <p v-if="ending" role="status">{{ ending }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
<style scoped>
.chat {
  display: grid;
  gap: 12px;
  margin-top: 16px;
  overflow-wrap: anywhere;
}
fieldset {
  display: grid;
  gap: 12px;
  border: 0;
  margin: 0;
  padding: 0;
  min-width: 0;
}
ol {
  display: grid;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  justify-self: end;
  max-width: 85%;
  padding: 8px 12px;
  border-radius: 10px;
  background: #ffffff14;
}
li.agent {
  justify-self: start;
  background: #2b3b5a;
}
p {
  margin: 2px 0 0;
  white-space: pre-wrap;
}
[role='status'] {
  color: #a4f5c2;
}
[role='alert'] {
  color: #ffb2b2;
}
</style>
