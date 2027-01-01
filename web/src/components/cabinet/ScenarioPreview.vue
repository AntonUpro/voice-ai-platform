<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { identity, requestError } from '../../api/identity'
import { variableTypes } from './scenarioVariables'
import type {
  V1Agent,
  V1ScenarioVariable,
  V1PreviewScenarioResponse,
} from '../../api/generated/Api'
import UiButton from '../ui/UiButton.vue'
import UiField from '../ui/UiField.vue'

const props = defineProps<{
  organization: string
  scenario: string
  revision?: number
  custom: boolean
  dirty: boolean
  variables: V1ScenarioVariable[]
  labels: Record<string, string>
}>()
const agents = ref<V1Agent[]>([])
const agentId = ref('')
const agentError = ref('')
onMounted(async () => {
  try {
    const { data } = await identity.agentServiceListAgents(props.organization)
    agents.value = data.agents ?? []
  } catch {
    agentError.value = 'Не удалось загрузить имена агентов. Можно проверить с тестовым именем.'
  }
})
const inputs = ref<string[]>([])
const result = ref<V1PreviewScenarioResponse>()
const busy = ref(false)
let generation = 0
function fillExamples() {
  inputs.value = props.variables.map((v) => v.example ?? '')
}
watch(
  () => props.variables.map((v) => v.name),
  () => {
    inputs.value = props.variables.map(() => '')
  },
  { immediate: true },
)
watch(
  [inputs, agentId, () => props.dirty, () => props.revision],
  () => {
    generation++
    result.value = undefined
  },
  { deep: true },
)

function problemLocation(step = '', field = '') {
  if (props.custom) return [step, field]
  if (field === 'result.code' || field === 'result.name') return [props.labels[step]]
  if (field !== 'reply.text') return [props.labels[step], field]
  return [step === 'greeting' ? 'Приветствие и вопрос' : props.labels[step], 'Текст реплики']
}

async function preview() {
  if (props.dirty || busy.value) return
  const current = generation
  busy.value = true
  result.value = undefined
  try {
    const values = Object.fromEntries(props.variables.map((v, i) => [v.name!, inputs.value[i]]))
    const { data } = await identity.scenarioServicePreviewScenario(
      props.organization,
      props.scenario,
      { expectedRevision: props.revision, values, agentId: agentId.value },
    )
    if (current === generation) result.value = data
  } catch (e) {
    if (current === generation)
      result.value = {
        problem:
          e instanceof Response && e.status === 409
            ? 'Черновик изменился. Обновите страницу.'
            : requestError(e),
      }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="panel">
    <h2>Проверка подстановки</h2>
    <small>Введите синтетические данные. Значения проверки не сохраняются.</small>
    <label
      >Имя агента для проверки
      <select v-model="agentId">
        <option value="">Без агента · тестовое имя</option>
        <option v-for="agent in agents" :key="agent.id" :value="agent.id">
          {{ agent.title }} · {{ agent.name }}
        </option>
      </select>
    </label>
    <small v-if="agentError">{{ agentError }}</small>
    <div v-for="(v, i) in variables" :key="i">
      <UiField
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
        :name="'test-' + i"
        :placeholder="v.required ? '' : v.defaultValue"
      />
    </div>
    <div class="row">
      <UiButton v-if="variables.length" @click="fillExamples">Заполнить примерами</UiButton>
      <UiButton primary :disabled="busy || dirty" @click="preview">Проверить подстановку</UiButton>
    </div>
    <small v-if="dirty">Проверка доступна после сохранения черновика.</small>
    <p v-if="result?.problem" role="alert">
      {{
        [...problemLocation(result.step, result.field), result.problem].filter(Boolean).join(' · ')
      }}
    </p>
    <div v-else-if="result?.replies" role="status">
      <h3>Подготовленные реплики</h3>
      <small v-for="warning in result.warnings" :key="warning.step">
        {{ [...problemLocation(warning.step, warning.field), warning.message].join(' · ') }}
      </small>
      <template v-if="custom">
        <div v-for="(reply, key) in result.replies" :key="key">
          <small>{{ key }}</small>
          <p>{{ reply }}</p>
        </div>
      </template>
      <template v-else>
        <template v-for="(label, key) in labels" :key="key">
          <template v-if="result.replies[key]">
            <small>{{ key === 'question' ? 'Приветствие и вопрос' : label }}</small>
            <p>{{ result.replies[key] }}</p>
          </template>
        </template>
      </template>
    </div>
  </section>
</template>
<style scoped>
select {
  display: block;
  max-width: 100%;
  margin-top: 7px;
  padding: 10px;
  font: inherit;
  color: inherit;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
}
section {
  display: grid;
  gap: 16px;
  margin-top: 16px;
  overflow-wrap: anywhere;
}
p {
  white-space: pre-wrap;
}
[role='alert'] {
  color: #ffaca8;
}
</style>
