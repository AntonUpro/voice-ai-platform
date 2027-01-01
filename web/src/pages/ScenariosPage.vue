<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import { identity, requestError } from '../api/identity'
import type {
  V1ListScenariosResponse,
  V1Scenario,
  V1ScenarioTexts,
  V1ScenarioDiagnostic,
  V1ScenarioResult,
  V1ScenarioVariable,
} from '../api/generated/Api'
import { canManage, type Organization, type Run } from '../components/cabinet/cabinet'
import { variableTypes } from '../components/cabinet/scenarioVariables'
import ScenarioPreview from '../components/cabinet/ScenarioPreview.vue'
import UiButton from '../components/ui/UiButton.vue'
import UiField from '../components/ui/UiField.vue'
import UiConfirm from '../components/ui/UiConfirm.vue'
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
      ([key, result]) =>
        props.scenario?.results?.[key] || result.code != null || result.name != null,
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

const customTitle = ref('')
const importText = ref('')
function create(templateId: string, name = title.value, source?: string) {
  return props.run(async () => {
    const { data } = await identity.scenarioServiceCreateScenario(id, {
      title: name,
      templateId,
      source,
    })
    if (!data.scenario?.id) throw new Error()
    return base + '/' + data.scenario.id
  }, '')
}
const copyTitle = () => [...(title.value + ' (копия)')].slice(0, 256).join('')

const mode = ref(props.scenario?.mode ?? 'scripted')
const validation = ref(props.scenario?.validation)
function diagnostic(issue: V1ScenarioDiagnostic) {
  const step = issue.step ?? ''
  const label =
    formAvailable.value && Object.hasOwn(labels, step)
      ? labels[step as keyof V1ScenarioTexts]
      : step
  return [label, issue.field === 'revision' ? '' : issue.field, issue.message]
    .filter(Boolean)
    .join(' · ')
}
const revision = ref(props.scenario?.revision)
// The form edits the template structure. Any other graph is edited as JSON.
const formAvailable = ref(props.scenario?.formAvailable ?? false)
const view = ref<'form' | 'json'>(formAvailable.value ? 'form' : 'json')
const savedSource = ref(props.scenario?.source ?? '')
const sourceText = ref(savedSource.value)
const sourceInvalid = ref(props.scenario?.sourceInvalid ?? false)
const sourceBusy = ref(false)
const sourceStatus = ref('')
const confirming = ref(false)
let applying = false
// The unsaved JSON went into a copy, so leaving must not warn about it.
let copiedSource = false
const saving = ref(false)
const dirty = ref(false)
const checkingStale = computed(
  () => dirty.value || saving.value || sourceBusy.value || sourceText.value !== savedSource.value,
)
const status = ref('')
const error = ref('')
let timer: number | undefined
let changes = 0
let saved = 0
let pending: Promise<void> | undefined

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (saved !== changes || sourceText.value !== savedSource.value) event.preventDefault()
}

async function flush() {
  if (pending) await pending
  if (saved !== changes && !error.value) await save()
}

async function leaveEditor() {
  await flush()
  return (
    (saved === changes && (copiedSource || sourceText.value === savedSource.value)) ||
    window.confirm('Изменения не сохранены. Уйти со страницы и потерять их?')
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
    [title, mode, texts, results, variables],
    () => {
      if (applying) return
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
  if (disposed || saving.value || !props.scenario || !title.value.trim()) return
  window.clearTimeout(timer)
  const sent = changes
  saving.value = true
  error.value = ''
  try {
    const { data } = await identity.scenarioServiceUpdateScenario(id, page, {
      title: title.value,
      expectedRevision: revision.value,
      mode: view.value === 'form' ? mode.value : undefined,
      texts: formAvailable.value ? { ...texts.value } : undefined,
      results: formAvailable.value ? assignedResults.value : undefined,
      variables: { items: variables.value.map((v) => ({ ...v })) },
    })
    if (!data.scenario?.revision) throw new Error()
    validation.value = data.scenario.validation
    revision.value = data.scenario.revision
    savedSource.value = data.scenario.source ?? ''
    if (view.value === 'form') sourceText.value = savedSource.value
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

// Show what the server stored, without treating it as an edit to autosave.
async function apply(scenario: V1Scenario) {
  applying = true
  validation.value = scenario.validation
  mode.value = scenario.mode ?? 'scripted'
  revision.value = scenario.revision
  formAvailable.value = scenario.formAvailable ?? false
  sourceInvalid.value = scenario.sourceInvalid ?? false
  savedSource.value = sourceText.value = scenario.source ?? ''
  texts.value = { ...scenario.texts }
  results.value = Object.fromEntries(endings.map((key) => [key, { ...scenario.results?.[key] }]))
  await nextTick()
  applying = false
}

async function showJson() {
  if (view.value === 'json') return
  await flush()
  sourceText.value = savedSource.value
  view.value = 'json'
}

async function saveSource(confirm = false) {
  confirming.value = false
  await flush()
  if (disposed || sourceBusy.value) return
  sourceBusy.value = true
  error.value = ''
  try {
    const { data } = await identity.scenarioServiceSaveScenarioSource(id, page, {
      expectedRevision: revision.value,
      source: sourceText.value,
      confirmCustom: confirm,
    })
    if (data.requiresConfirmation) {
      confirming.value = true
      return
    }
    if (!data.scenario?.revision) throw new Error()
    await apply(data.scenario)
    sourceStatus.value = data.scenario.sourceInvalid
      ? 'Текст сохранён, но JSON не разобран'
      : 'JSON сохранён'
  } catch (reason) {
    error.value =
      reason instanceof Response && reason.status === 409
        ? 'Черновик изменён другим сотрудником. Скопируйте свой JSON и обновите страницу.'
        : requestError(reason)
  } finally {
    sourceBusy.value = false
  }
}

function copy(source?: string) {
  return props.run(async () => {
    await flush()
    const { data } = source
      ? await identity.scenarioServiceCreateScenario(id, {
          title: copyTitle(),
          templateId: 'custom',
          source,
        })
      : await identity.scenarioServiceDuplicateScenario(id, page, {
          title: copyTitle(),
        })
    if (!data.scenario?.id) throw new Error()
    copiedSource = !!source
    return base + '/' + data.scenario.id
  }, '')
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
            <td>
              {{ item.mode === 'scripted' ? 'Scripted' : item.mode === 'hybrid' ? 'Hybrid' : '—' }}
            </td>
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
        @submit="create(item.id ?? '')"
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
      <UiForm
        class="panel"
        submit-label="Создать в JSON-редакторе"
        @submit="create('custom', customTitle, importText)"
      >
        <h2>Расширенный редактор</h2>
        <small
          >Оставьте JSON пустым, чтобы начать с минимального рабочего примера, или вставьте граф для
          импорта. Незавершённый JSON тоже сохранится как черновик.</small
        >
        <UiField
          v-model="customTitle"
          name="custom-title"
          label="Название в кабинете"
          required
          pattern=".*\S.*"
          maxlength="256"
        />
        <label
          >JSON графа
          <textarea v-model="importText" name="import" rows="10" spellcheck="false"></textarea>
        </label>
      </UiForm>
    </template>
    <template v-else-if="scenario">
      <h1>{{ editable ? title : scenario.title }}</h1>
      <small>Черновик · Редакция {{ editable ? revision : scenario.revision }}</small>
      <div v-if="editable" class="row" role="group" aria-label="Режим редактора">
        <UiButton
          :primary="view === 'form'"
          :disabled="!formAvailable || sourceText !== savedSource"
          @click="view = 'form'"
          >Форма</UiButton
        >
        <UiButton :primary="view === 'json'" @click="showJson">JSON</UiButton>
        <UiButton @click="copy()">Дублировать</UiButton>
      </div>
      <small v-if="editable && view === 'json' && !formAvailable"
        >Структура графа отличается от шаблона, поэтому форма недоступна. Она вернётся, когда граф
        снова совпадёт с шаблоном.</small
      >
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
        <template v-if="view === 'form'">
          <label
            >Режим сценария
            <select v-model="mode" name="mode">
              <option value="scripted">Scripted</option>
              <option value="hybrid">Hybrid</option>
            </select>
          </label>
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
            <small
              v-if="
                assignedResults[key] && (!results[key].code?.trim() || !results[key].name?.trim())
              "
              role="alert"
              >Заполните код и название для проверки сценария.</small
            >
          </fieldset>
        </template>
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
          <label>Имя<input v-model="v.name" :name="'variable-' + i" /></label>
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
      <section v-else-if="!formAvailable" class="panel">
        <p>Структура сценария отличается от шаблона. Её видят администраторы.</p>
      </section>
      <section v-else class="panel">
        <div v-for="(label, key) in labels" :key="key">
          <small>{{ label }}</small>
          <p>{{ scenario.texts?.[key] || 'Не задано' }}</p>
          <small v-if="scenario.results?.[key]"
            >Результат · {{ scenario.results[key].name }} ({{ scenario.results[key].code }})</small
          >
        </div>
      </section>
      <UiForm
        v-if="editable && view === 'json'"
        class="panel"
        submit-label="Сохранить JSON"
        :busy="sourceBusy"
        @submit="saveSource()"
      >
        <h2>JSON графа</h2>
        <small
          >В поле <code>mode</code> укажите <code>scripted</code> или <code>hybrid</code>.
          Метаданные редактора храните в поле <code>editor</code>. Проверка графа их не
          получает.</small
        >
        <label
          >Граф
          <textarea v-model="sourceText" name="source" rows="18" spellcheck="false"></textarea>
        </label>
        <p v-if="sourceInvalid" role="alert">
          JSON не разобран. Текст сохранён как черновик. Исправьте его и сохраните снова.
        </p>
        <p v-if="error" role="alert">{{ error }}</p>
        <small v-else role="status">{{ sourceStatus }}</small>
      </UiForm>
      <UiConfirm
        v-if="confirming"
        title="Граф станет пользовательским"
        confirm-label="Сохранить граф"
        @confirm="saveSource(true)"
        @cancel="confirming = false"
      >
        <p>
          Структура перестанет соответствовать шаблону «Подтверждение заказа», и форма станет
          недоступна. Отмена оставит прежний вариант. Можно сохранить эти правки в копии.
        </p>
        <UiButton @click="copy(sourceText)">Создать копию с этим JSON</UiButton>
      </UiConfirm>
      <section v-if="editable && validation" class="panel" aria-live="polite">
        <h2>Проверка сценария</h2>
        <small v-if="checkingStale">Сохраните изменения для проверки.</small>
        <template v-else>
          <p v-if="validation.error" role="alert">
            Публикация и запуск заблокированы.
            {{ diagnostic(validation.error) }}
          </p>
          <p v-else-if="validation.canPublish">Структура сценария допускает публикацию.</p>
          <template v-if="validation.warnings?.length">
            <h3>Предупреждения</h3>
            <ul>
              <li v-for="(issue, i) in validation.warnings" :key="i">
                {{ diagnostic(issue) }}
              </li>
            </ul>
          </template>
        </template>
      </section>
      <ScenarioPreview
        v-if="formAvailable || editable"
        :custom="!formAvailable"
        :organization="id"
        :scenario="page"
        :variables="variables"
        :labels="labels"
        :revision="revision"
        :dirty="checkingStale"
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
section {
  overflow-wrap: anywhere;
}
section p {
  white-space: pre-wrap;
}
[role='alert'] {
  color: #ffaca8;
}
</style>
