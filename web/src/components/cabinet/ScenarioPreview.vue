<script setup lang="ts">
import { ref, watch } from 'vue'
import { identity, requestError } from '../../api/identity'
import type { V1ScenarioVariable, V1PreviewScenarioResponse } from '../../api/generated/Api'
import UiButton from '../ui/UiButton.vue'
import UiField from '../ui/UiField.vue'

const props = defineProps<{
  organization: string
  scenario: string
  revision?: number
  dirty: boolean
  variables: V1ScenarioVariable[]
  labels: Record<string, string>
}>()
const hints: Record<string, string> = {
  text: 'Текст',
  number: 'Число',
  rubles: 'Рубли, например 21,02',
  date: 'ГГГГ-ММ-ДД',
  time: 'ЧЧ:ММ',
}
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
  [inputs, () => props.dirty, () => props.revision],
  () => {
    generation++
    result.value = undefined
  },
  { deep: true },
)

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
      { expectedRevision: props.revision, values },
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
    <small
      >Без агента используем имя «Анна». Введите синтетические данные. Значения проверки не
      сохраняются.</small
    >
    <div v-for="(v, i) in variables" :key="i">
      <UiField
        v-model="inputs[i]"
        :label="
          [v.name, v.description, hints[v.type ?? ''], v.required ? 'Обязательно' : '']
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
      {{ [labels[result.step ?? ''], result.field, result.problem].filter(Boolean).join(' · ') }}
    </p>
    <div v-else-if="result?.replies" role="status">
      <h3>Подготовленные реплики</h3>
      <template v-for="(label, key) in labels" :key="key">
        <template v-if="result.replies[key]">
          <small>{{ key === 'question' ? 'Приветствие и вопрос' : label }}</small>
          <p>{{ result.replies[key] }}</p>
        </template>
      </template>
    </div>
  </section>
</template>
<style scoped>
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
