<script setup lang="ts">
import LaunchCheck from '../components/cabinet/LaunchCheck.vue'
import ScenarioLinks from '../components/cabinet/ScenarioLinks.vue'
import ArchiveActions from '../components/cabinet/ArchiveActions.vue'
import DraftStatus from '../components/cabinet/DraftStatus.vue'
import { copyTitle, useDraft } from '../components/cabinet/useDraft'
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { identity } from '../api/identity'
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
import ScenarioPublication from '../components/cabinet/ScenarioPublication.vue'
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
const publication = props.list.scenarios?.find((item) => item.id === page)
const archive = page === 'archive'
const editable = canManage(role) && props.scenario?.status !== 'archived'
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
        current.value?.results?.[key] || result.code != null || result.name != null,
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
const mode = ref(props.scenario?.mode ?? 'scripted')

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
const view = ref<'form' | 'json'>(props.scenario?.formAvailable ? 'form' : 'json')
const sourceText = ref(props.scenario?.source ?? '')
const formFields = () => ({
  texts: texts.value,
  results: assignedResults.value,
  mode: mode.value,
})
const definitions = () => ({ items: variables.value })
const {
  last,
  saving,
  dirty,
  status,
  error,
  conflict,
  confirming,
  save,
  flush,
  reload,
  restore,
  copy,
} = useDraft<V1Scenario>({
  initial: props.scenario && editable ? props.scenario : undefined,
  run: props.run,
  fields: () => [
    title.value,
    mode.value,
    texts.value,
    results.value,
    variables.value,
    sourceText.value,
  ],
  valid: () => !!title.value.trim(),
  read: async () =>
    (await identity.scenarioServiceGetScenario(id, page, { cache: 'no-store' })).data.scenario,
  write: async (expectedRevision, confirmCustom) => {
    const common = {
      title: title.value,
      variables: definitions(),
      expectedRevision,
    }
    if (view.value === 'json') {
      const { data } = await identity.scenarioServiceSaveScenarioSource(id, page, {
        ...common,
        source: sourceText.value,
        confirmCustom,
      })
      if (data.requiresConfirmation) return
      if (!data.scenario) throw new Error()
      return data.scenario
    }
    const { data } = await identity.scenarioServiceUpdateScenario(id, page, {
      ...common,
      ...formFields(),
    })
    if (!data.scenario) throw new Error()
    return data.scenario
  },
  restore: async (number, expectedRevision) =>
    (
      await identity.scenarioServiceRestoreScenarioVersion(id, page, number, {
        expectedRevision,
      })
    ).data.scenario,
  apply(scenario, reloaded) {
    if (reloaded) title.value = scenario.title ?? ''
    mode.value = scenario.mode ?? 'scripted'
    sourceText.value = scenario.source ?? ''
    if (!scenario.formAvailable) view.value = 'json'
    texts.value = { ...scenario.texts }
    results.value = Object.fromEntries(endings.map((key) => [key, { ...scenario.results?.[key] }]))
    variables.value = (scenario.variables?.items ?? []).map((v) => ({ ...v }))
  },
  copy: async () => {
    const { data } = await identity.scenarioServiceDuplicateScenario(id, page, {
      title: copyTitle(title.value),
      snapshot: {
        source: sourceText.value,
        variables: definitions(),
        ...(view.value === 'form' ? formFields() : {}),
      },
    })
    if (!data.scenario?.id) throw new Error()
    return base + '/' + data.scenario.id
  },
})
const current = computed(() => last.value ?? props.scenario)
const revision = computed(() => current.value?.revision)
const validation = computed(() => current.value?.validation)
const formAvailable = computed(() => current.value?.formAvailable)
const checkingStale = computed(() => dirty.value || saving.value)

async function showJson() {
  if (view.value === 'json') return
  await flush()
  if (!dirty.value && conflict.value === undefined) view.value = 'json'
}

function comparison(scenario?: V1Scenario): Record<string, unknown> {
  const fields: Record<string, unknown> = {
    Название: scenario ? scenario.title : title.value,
    Переменные: scenario ? (scenario.variables?.items ?? []) : variables.value,
  }
  if (view.value === 'json') {
    fields['JSON графа'] = scenario ? scenario.source : sourceText.value
  } else {
    fields['Режим'] = scenario ? scenario.mode : mode.value
    for (const key of Object.keys(labels) as (keyof V1ScenarioTexts)[]) {
      fields[labels[key]] = scenario ? scenario.texts?.[key] : texts.value[key]
    }
    fields['Результаты'] = scenario ? scenario.results : assignedResults.value
    // Include changes outside the form, such as graph limits and editor metadata.
    fields['JSON до правок в форме'] = scenario ? scenario.source : sourceText.value
  }
  return fields
}
</script>

<template>
  <template v-if="!page || archive">
    <div class="row">
      <h1>{{ archive ? 'Архив сценариев' : 'Сценарии' }}</h1>
      <RouterLink v-if="canManage(role)" :to="archive ? base : base + '/archive'">{{
        archive ? 'Все сценарии' : 'Архив'
      }}</RouterLink>
      <RouterLink v-if="editable && !archive" :to="base + '/templates'">Шаблоны</RouterLink>
    </div>
    <p v-if="!list.scenarios?.length" role="status">
      {{ archive ? 'Архив пуст.' : 'Сценариев пока нет.' }}
    </p>
    <div v-else class="panel table-wrap">
      <table>
        <thead>
          <tr>
            <th>Название</th>
            <th>Режим</th>
            <th>Версия</th>
            <th v-if="role !== 'viewer'">Агентов</th>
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
            <td v-if="role !== 'viewer'">{{ item.agentCount ?? 0 }}</td>
            <td>
              {{
                item.status === 'draft'
                  ? 'Черновик'
                  : item.status === 'published'
                    ? 'Опубликован'
                    : 'В архиве'
              }}{{ item.hasUnpublishedChanges ? ' · Есть неопубликованные изменения' : '' }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </template>
  <template v-else>
    <RouterLink :to="base">← Все сценарии</RouterLink>
    <template v-if="role === 'viewer' && publication">
      <h1>{{ publication.title }}</h1>
      <LaunchCheck :org="id" :scenario-id="page" :version="publication.version" />
    </template>
    <template v-else-if="page === 'templates' && editable">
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
      <small
        >{{ scenario?.status === 'archived' ? 'В архиве' : 'Черновик' }} · Редакция
        {{ editable ? revision : scenario.revision }}</small
      >
      <div v-if="editable" class="row" role="group" aria-label="Режим редактора">
        <UiButton
          :primary="view === 'form'"
          :disabled="!formAvailable || dirty || saving || conflict !== undefined"
          @click="view = 'form'"
          >Форма</UiButton
        >
        <UiButton :primary="view === 'json'" @click="showJson">JSON</UiButton>
        <UiButton :disabled="saving" @click="copy()">Дублировать</UiButton>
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
        :disabled="conflict !== undefined"
        @submit="save()"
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
        <DraftStatus
          :last="last"
          :saving="saving"
          :error="error"
          :status="status"
          :conflict="conflict"
          :local="comparison()"
          :remote="comparison(conflict ?? undefined)"
          @reload="reload"
          @copy="copy"
        />
      </UiForm>
      <section v-else-if="!formAvailable" class="panel">
        <p>Сценарий создан в JSON-редакторе. Ниже можно проверить реплики.</p>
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
        :busy="saving"
        :disabled="conflict !== undefined"
        @submit="save()"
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
        <p v-if="current?.sourceInvalid" role="alert">
          JSON не разобран. Текст сохранён как черновик. Исправьте его и сохраните снова.
        </p>
        <small v-if="!dirty && status === 'saved'" role="status">JSON сохранён</small>
      </UiForm>
      <UiConfirm
        v-if="confirming"
        title="Граф станет пользовательским"
        confirm-label="Сохранить граф"
        @confirm="save(true)"
        @cancel="confirming = false"
      >
        <p>
          Структура перестанет соответствовать шаблону «Подтверждение заказа», и форма станет
          недоступна. Отмена оставит прежний вариант. Можно сохранить эти правки в копии.
        </p>
        <UiButton @click="copy()">Создать копию с этим JSON</UiButton>
      </UiConfirm>
      <section v-if="validation" class="panel" aria-live="polite">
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
      <ScenarioLinks
        v-if="scenario.status !== 'archived'"
        :key="revision"
        :org="id"
        :scenario-id="page"
        :editable="editable"
        :disabled="dirty || saving || conflict !== undefined"
      />
      <LaunchCheck
        v-if="scenario && scenario.status !== 'archived'"
        :org="id"
        :scenario-id="page"
        :version="(last ?? scenario).version"
      />
      <ScenarioPublication
        v-if="current"
        :org="id"
        :scenario="current"
        :editable="editable"
        :disabled="checkingStale || conflict !== undefined"
        :describe="diagnostic"
        @reload="reload"
        @published="last = $event"
        @restore="restore"
      />
      <ArchiveActions
        v-if="scenario && canManage(role)"
        :org="id"
        kind="scenario"
        :item="last ?? scenario"
        :disabled="dirty || saving || conflict !== undefined"
        :run="run"
      />
      <ScenarioPreview
        v-if="scenario.status !== 'archived'"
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
