<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import { identity, requestError } from '../api/identity'
import type {
  V1ListScenariosResponse,
  V1Scenario,
  V1ScenarioTexts,
  V1ScenarioResult,
  V1ScenarioVariable,
} from '../api/generated/Api'
import { canManage, type Organization, type Run } from '../components/cabinet/cabinet'
import { variableTypes } from '../components/cabinet/scenarioVariables'
import ScenarioPreview from '../components/cabinet/ScenarioPreview.vue'
import UiButton from '../components/ui/UiButton.vue'
import UiField from '../components/ui/UiField.vue'
import UiForm from '../components/ui/UiForm.vue'

const props = defineProps<{
  organization: Organization
  list: V1ListScenariosResponse
  scenario?: V1Scenario
  run: Run
}>()
const { id, role } = props.organization
const base = '/app/organizations/' + id + '/scenarios'
const page = String(useRoute().params.scenarioId ?? '')
const editable = canManage(role)
const title = ref(props.scenario?.title ?? props.list.templates?.[0]?.title ?? '')
const texts = ref<V1ScenarioTexts>({ ...props.scenario?.texts })
const endings = ['agreement', 'refusal', 'undecided'] as const
const results = ref<Record<string, V1ScenarioResult>>(
  Object.fromEntries(endings.map((key) => [key, { ...props.scenario?.results?.[key] }])),
)
// Keep legacy finish nodes without results untouched when editing other fields.
const assignedResults = computed(() =>
  Object.fromEntries(
    Object.entries(results.value).filter(
      ([key, result]) => props.scenario?.results?.[key] || result.code != null || result.name != null,
    ),
  ),
)
const variables = ref<V1ScenarioVariable[]>(
  (props.scenario?.variables?.items ?? []).map((v) => ({ ...v })),
)
const invalidName = computed(() => {
  const names = new Set(['agent_name', 'organization_name'])
  return variables.value.findIndex((v) => {
    const name = v.name ?? ''
    if (!/^[A-Za-z_][A-Za-z_0-9]*$/.test(name) || names.has(name)) return true
    names.add(name)
    return false
  })
})
const labels: Record<keyof V1ScenarioTexts, string> = {
  greeting: 'Приветствие',
  question: 'Вопрос',
  clarification: 'Уточнение',
  agreement: 'Согласие',
  refusal: 'Отказ',
  undecided: 'Нет решения',
}

function create(templateId?: string) {
  return props.run(async () => {
    const { data } = await identity.scenarioServiceCreateScenario(id, {
      title: title.value,
      templateId,
    })
    if (!data.scenario?.id) throw new Error()
    return base + '/' + data.scenario.id
  }, '')
}

const revision = ref(props.scenario?.revision)
const saving = ref(false)
const dirty = ref(false)
const status = ref('')
const error = ref('')
let timer: number | undefined
let changes = 0
let saved = 0
let pending: Promise<void> | undefined

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (saved !== changes) event.preventDefault()
}

async function leaveEditor() {
  if (pending) await pending
  if (saved !== changes && !error.value) await save()
  return (
    saved === changes || window.confirm('Изменения не сохранены. Уйти со страницы и потерять их?')
  )
}

function schedule() {
  window.clearTimeout(timer)
  timer = window.setTimeout(save, 1200)
}
if (editable && props.scenario) {
  onBeforeRouteLeave(leaveEditor)
  onBeforeRouteUpdate(leaveEditor)
  window.addEventListener('beforeunload', warnBeforeUnload)
  watch(
    [title, texts, results, variables],
    () => {
      changes++
      dirty.value = true
      status.value = 'Есть несохранённые изменения'
      schedule()
    },
    { deep: true },
  )
}
let disposed = false
onUnmounted(() => {
  window.removeEventListener('beforeunload', warnBeforeUnload)
  disposed = true
  window.clearTimeout(timer)
})

function save() {
  pending ??= persist().finally(() => {
    pending = undefined
  })
  return pending
}

async function persist() {
  if (invalidName.value >= 0 || disposed || saving.value || !props.scenario || !title.value.trim())
    return
  window.clearTimeout(timer)
  const sent = changes
  saving.value = true
  error.value = ''
  try {
    const { data } = await identity.scenarioServiceUpdateScenario(id, page, {
      title: title.value,
      expectedRevision: revision.value,
      texts: { ...texts.value },
      results: assignedResults.value,
      variables: { items: variables.value.map((v) => ({ ...v })) },
    })
    if (!data.scenario?.revision) throw new Error()
    revision.value = data.scenario.revision
    saved = sent
    dirty.value = sent !== changes
    if (sent === changes) status.value = 'Черновик сохранён'
    else if (!disposed) schedule()
  } catch (reason) {
    if (disposed) return
    if (reason instanceof Response && [401, 403, 404].includes(reason.status)) {
      void props.run(async () => {
        throw reason
      }, '')
      return
    }
    error.value =
      reason instanceof Response && reason.status === 409
        ? 'Черновик изменён другим сотрудником. Скопируйте свои правки и обновите страницу.'
        : requestError(reason)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <template v-if="!page">
    <div class="row">
      <h1>Сценарии</h1>
      <RouterLink v-if="editable" :to="base + '/templates'">Шаблоны</RouterLink>
    </div>
    <p v-if="!list.scenarios?.length" role="status">Сценариев пока нет.</p>
    <div v-else class="panel table-wrap">
      <table>
        <thead>
          <tr>
            <th>Название</th>
            <th>Режим</th>
            <th>Версия</th>
            <th>Агентов</th>
            <th>Состояние</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in list.scenarios" :key="item.id">
            <td>
              <RouterLink :to="base + '/' + item.id">{{ item.title }}</RouterLink>
            </td>
            <td>{{ item.mode === 'scripted' ? 'Scripted' : 'Hybrid' }}</td>
            <td>{{ item.version ? 'v' + item.version : '—' }}</td>
            <td>{{ item.agentCount ?? 0 }}</td>
            <td>{{ item.status === 'draft' ? 'Черновик' : item.status }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </template>
  <template v-else>
    <RouterLink :to="base">← Все сценарии</RouterLink>
    <template v-if="page === 'templates' && editable">
      <h1>Шаблоны</h1>
      <UiForm
        v-for="item in list.templates"
        :key="item.id"
        class="panel"
        submit-label="Создать черновик"
        @submit="create(item.id)"
      >
        <h2>{{ item.title }}</h2>
        <small>Сценарий уточняет ответ и завершает разговор. Заказ в магазине не меняется.</small>
        <UiField
          v-model="title"
          name="title"
          label="Название в кабинете"
          required
          pattern=".*\S.*"
          maxlength="256"
        />
      </UiForm>
    </template>
    <template v-else-if="scenario">
      <h1>{{ editable ? title : scenario.title }}</h1>
      <small>Черновик · Редакция {{ editable ? revision : scenario.revision }}</small>
      <UiForm
        v-if="editable"
        class="panel"
        submit-label="Сохранить черновик"
        :busy="saving"
        @submit="save"
      >
        <UiField
          v-model="title"
          name="title"
          label="Название в кабинете"
          required
          pattern=".*\S.*"
          maxlength="256"
        />
        <label v-for="(label, key) in labels" :key="key"
          >{{ label }}
          <textarea v-model="texts[key]" :name="key" rows="2"></textarea>
        </label>
        <h2>Результаты разговора</h2>
        <small>Согласие абонента не означает, что магазин подтвердил заказ.</small>
        <fieldset v-for="key in endings" :key="key">
          <legend>{{ labels[key] }}</legend>
          <label>Код результата<input v-model="results[key].code" :name="key + '-code'" /></label>
          <label
            >Название результата<input v-model="results[key].name" :name="key + '-name'"
          /></label>
          <small v-if="assignedResults[key] && (!results[key].code?.trim() || !results[key].name?.trim())"
            role="alert"
            >Заполните код и название для проверки сценария.</small
          >
        </fieldset>
        <h2>Переменные</h2>
        <small>
          Для номера заказа добавьте текстовую переменную order_id и вставьте в реплику
          <code v-text="'{{order_id}}'"></code>. Для имени агента используйте
          <code v-text="'{{agent_name}}'"></code>, для названия организации —
          <code v-text="'{{organization_name}}'"></code>. Начните имя с латинской буквы или
          подчёркивания. Дальше можно использовать и цифры.
        </small>
        <fieldset v-for="(v, i) in variables" :key="i">
          <legend>Переменная {{ i + 1 }}</legend>
          <label>Имя<input v-model="v.name" :name="'variable-' + i" required /></label>
          <label
            >Тип<select v-model="v.type">
              <option v-for="(type, key) in variableTypes" :key="key" :value="key">
                {{ type.label }}
              </option>
            </select></label
          >
          <label>Описание<input v-model="v.description" /></label>
          <label>Синтетический пример<input v-model="v.example" :name="'example-' + i" /></label>
          <label><input v-model="v.required" type="checkbox" /> Обязательная</label>
          <label v-if="!v.required">По умолчанию<input v-model="v.defaultValue" /></label>
          <UiButton @click="variables.splice(i, 1)">Удалить переменную</UiButton>
          <small v-if="invalidName === i" role="alert"
            >Укажите допустимое уникальное имя. Системные имена заняты.</small
          >
        </fieldset>
        <div>
          <UiButton :disabled="variables.length >= 100" @click="variables.push({ type: 'text' })"
            >Добавить переменную</UiButton
          >
        </div>
        <p v-if="error" role="alert">{{ error }}</p>
        <small v-else role="status">{{ saving ? 'Сохраняем изменения…' : status }}</small>
      </UiForm>
      <section v-else class="panel">
        <div v-for="(label, key) in labels" :key="key">
          <small>{{ label }}</small>
          <p>{{ scenario.texts?.[key] || 'Не задано' }}</p>
          <small v-if="scenario.results?.[key]"
            >Результат · {{ scenario.results[key].name }} ({{ scenario.results[key].code }})</small
          >
        </div>
      </section>
      <ScenarioPreview
        :organization="id"
        :scenario="page"
        :variables="variables"
        :labels="labels"
        :revision="revision"
        :dirty="saving || dirty"
      />
    </template>
    <p v-else role="status">Сценарий недоступен.</p>
  </template>
</template>

<style scoped>
.table-wrap {
  overflow-x: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  text-align: left;
}
th,
td {
  padding: 12px;
}
th {
  color: #bec8d6;
  font-size: 13px;
}
td {
  border-top: 1px solid #ffffff17;
}
td:first-child {
  min-width: 140px;
  overflow-wrap: anywhere;
}
label {
  font-size: 13px;
  font-weight: 600;
}
fieldset {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(210px, 100%), 1fr));
  gap: 14px;
  align-items: center;
  border: 1px solid #ffffff36;
  border-radius: 10px;
  min-width: 0;
  padding: 16px;
}
legend {
  padding: 0 6px;
}
select,
input:not([type='checkbox']),
textarea {
  display: block;
  width: 100%;
  resize: vertical;
  margin-top: 7px;
  padding: 11px 13px;
  font: inherit;
  font-size: 16px;
  font-weight: 400;
  color: inherit;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
}
section p {
  white-space: pre-wrap;
}
[role='alert'] {
  color: #ffaca8;
}
</style>
