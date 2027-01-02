<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { identity } from '../../api/identity'
import type {
  HttpResponse,
  RpcStatus,
  V1ScenarioVariable,
  V1Simulation,
  V1SimulationDebug,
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
  debugAvailable: boolean
  variables: V1ScenarioVariable[]
}>()
const emit = defineEmits<{ completed: [] }>()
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
// Diagnostics arrive with the state. Toggling only reveals them locally.
const debugMode = ref(false)
const debug = ref<V1SimulationDebug>()
const copied = ref('')

const stops: Record<string, string> = {
  max_steps: 'Остановлено: превышен лимит шагов',
  max_clarifications: 'Остановлено: исчерпан лимит уточнений',
  no_response: 'Остановлено: абонент не ответил',
}
const intents: Record<string, string> = {
  yes: 'да',
  no: 'нет',
  unknown: 'не определено',
  repeat: 'повтор',
  silence: 'молчание',
}
const sources: Record<string, string> = {
  start: 'Начало проверки',
  rule: 'Правило сценария',
  model: 'Модель классификации',
  model_failed: 'Сбой модели',
  repeat: 'Просьба повторить',
  silence: 'Молчание',
}
function label(map: Record<string, string>, code?: string) {
  return code ? [map[code] ?? code, '(' + code + ')'].join(' ') : '—'
}
function transition(next: { intent?: string; step?: string }) {
  return label(intents, next.intent) + ' → ' + (next.step ?? '—')
}
function stepLabel(step: { fromStep?: string; step?: string; outcome?: string }) {
  if (step.fromStep) return step.fromStep + ' → ' + (step.step || 'остановлено (' + step.outcome + ')')
  return 'Старт: ' + (step.step || step.outcome || '—')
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
  debug.value = s?.debug
  pending = undefined
  if (s?.text) lines.value.push({ agent: true, text: s.text })
  id.value = s?.id ?? ''
  if (s?.outcome === 'finish')
    ending.value = s.result
      ? `Итог: ${s.result.name} (${s.result.code})`
      : 'Итог: завершено без бизнес-результата'
  else if (s?.outcome) ending.value = stops[s.outcome] ?? 'Остановлено'
  if (s?.outcome) emit('completed')
}

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await action()
  } catch (e) {
    const status = (e as HttpResponse<unknown, RpcStatus>)?.error
    const current = status?.details?.find((d) => d['@type'] === 'type.googleapis.com/platform.v1.Simulation')
    if (status?.code === 10 && current && (current.position ?? 0) > position) {
      show(current as V1Simulation)
      copied.value = ''
      error.value = 'Шаг изменился. Показан актуальный ответ агента. Ваш ответ не принят.'
    } else {
      error.value = failure(e)
    }
  } finally {
    busy.value = false
  }
}

async function stopQuietly() {
  if (id.value) await identity.scenarioServiceStopSimulation(props.org, id.value).catch(() => {})
  id.value = ''
}

const start = () =>
  run(async () => {
    await stopQuietly()
    lines.value = []
    answer.value = ''
    modelFailed.value = false
    ending.value = ''
    debug.value = undefined
    copied.value = ''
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
    copied.value = ''
    show(data.simulation)
  })

const stop = () =>
  run(async () => {
    await identity.scenarioServiceStopSimulation(props.org, id.value)
    id.value = ''
    copied.value = ''
    ending.value = 'Проверка остановлена'
  })

async function copyDialog() {
  const text = lines.value
    .map((line) => (line.agent ? 'Агент: ' : 'Абонент: ') + line.text)
    .join('\n')
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const area = document.createElement('textarea')
    area.value = text
    area.setAttribute('readonly', '')
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    document.execCommand('copy')
    area.remove()
  }
  copied.value = 'Диалог скопирован'
}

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
      <UiButton v-if="lines.length" @click="copyDialog">Скопировать диалог</UiButton>
    </div>
    <label v-if="debugAvailable" class="debug-toggle">
      <input v-model="debugMode" type="checkbox" name="simulation-debug" />
      Режим отладки
    </label>
    <p v-if="copied" role="status">{{ copied }}</p>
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
    <section v-if="debugAvailable && debugMode" class="debug" aria-label="Отладка">
      <h4>Отладка</h4>
      <template v-if="debug">
        <h5>Путь разговора</h5>
        <ol v-if="debug.path?.length" aria-label="Путь разговора">
          <li v-for="(step, i) in debug.path" :key="i">
            <small>{{ step.position ? 'Шаг ' + step.position : 'Старт' }}</small>
            <p>{{ stepLabel(step) }}</p>
            <small>
              {{ label(intents, step.intent) }} ·
              {{ label(sources, step.decisionSource) }} ·
              {{ step.durationMs ?? 0 }} мс
              <template v-if="step.errors?.length"> · {{ step.errors.join(', ') }}</template>
            </small>
          </li>
        </ol>
        <dl>
          <div>
            <dt>Текущий шаг</dt>
            <dd>{{ debug.currentStep || '—' }}</dd>
          </div>
          <div>
            <dt>Следующий шаг</dt>
            <dd>
              <template v-if="debug.nextSteps?.length">
                {{ debug.nextSteps.map(transition).join('; ') }}
              </template>
              <template v-else>—</template>
            </dd>
          </div>
          <div>
            <dt>Намерение</dt>
            <dd>{{ label(intents, debug.intent) }}</dd>
          </div>
          <div>
            <dt>Источник решения</dt>
            <dd>{{ label(sources, debug.decisionSource) }}</dd>
          </div>
          <div>
            <dt>Тестовые переменные</dt>
            <dd>
              <ul v-if="debug.variables?.length">
                <li v-for="variable in debug.variables" :key="variable.name">
                  {{ variable.name }}: {{ variable.value || '—' }}
                </li>
              </ul>
              <template v-else>Нет</template>
            </dd>
          </div>
          <div>
            <dt>Ошибки</dt>
            <dd>
              <ul v-if="debug.errors?.length">
                <li v-for="(issue, i) in debug.errors" :key="i">
                  <template v-if="issue.position">Шаг {{ issue.position }}: </template>
                  {{ issue.message }} ({{ issue.code }})
                </li>
              </ul>
              <template v-else>Нет</template>
            </dd>
          </div>
          <div>
            <dt>Время обработки</dt>
            <dd>{{ debug.durationMs ?? 0 }} мс</dd>
          </div>
        </dl>
      </template>
      <p v-else>Диагностика появится после начала проверки.</p>
    </section>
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
ol[aria-label='Диалог'] {
  display: grid;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
ol[aria-label='Диалог'] > li {
  justify-self: end;
  max-width: 85%;
  padding: 8px 12px;
  border-radius: 10px;
  background: #ffffff14;
}
ol[aria-label='Диалог'] > li.agent {
  justify-self: start;
  background: #2b3b5a;
}
p {
  margin: 2px 0 0;
  white-space: pre-wrap;
}
.debug-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  justify-self: start;
}
.debug {
  border-top: 1px solid #ffffff22;
  padding-top: 12px;
}
.debug h4,
.debug h5 {
  margin: 0 0 8px;
}
.debug ol,
.debug ul {
  margin: 0 0 8px;
  padding-left: 20px;
}
.debug ol > li,
.debug ul > li {
  margin-bottom: 6px;
}
.debug dl {
  display: grid;
  gap: 8px;
  margin: 0;
}
.debug dl > div {
  display: grid;
  grid-template-columns: minmax(140px, 200px) 1fr;
  gap: 8px;
}
.debug dt {
  color: #b6c2d9;
}
.debug dd {
  margin: 0;
}
[role='status'] {
  color: #a4f5c2;
}
[role='alert'] {
  color: #ffb2b2;
}
</style>
