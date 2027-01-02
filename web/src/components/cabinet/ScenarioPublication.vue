<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { identity, requestError } from '../../api/identity'
import type { V1Scenario, V1ScenarioDiagnostic } from '../../api/generated/Api'
import VersionHistory from './VersionHistory.vue'
import UiButton from '../ui/UiButton.vue'
import UiField from '../ui/UiField.vue'

const props = defineProps<{
  org: string
  scenario: V1Scenario
  editable: boolean
  disabled: boolean
  describe: (issue: V1ScenarioDiagnostic) => string
  hideHistory?: boolean
}>()
const emit = defineEmits<{
  published: [scenario: V1Scenario]
  restore: [number: number]
  reload: []
}>()
const review = ref<V1Scenario>()
const busy = ref(false)
const stale = ref(false)
const comment = ref('')
const error = ref('')
const version = computed(() => props.scenario.published)

type Graph = { nodes?: Record<string, unknown>; [key: string]: unknown }
function graph(text?: string): Graph {
  try {
    return JSON.parse(text ?? '') as Graph
  } catch {
    return {}
  }
}
// Editor metadata is not part of a version.
function settings(source: string | undefined, rest: Partial<V1Scenario>) {
  const { nodes = {}, editor: _editor, ...other } = graph(source)
  const results = Object.entries(rest.results ?? {})
    .map(([step, r]) => step + ': ' + r.code + ' (' + r.name + ')')
    .sort()
    .join('\n')
  const variables = (rest.variables?.items ?? [])
    .map((v) =>
      [
        v.name,
        v.type,
        v.required ? 'обязательная' : 'необязательная',
        v.description,
        v.example && 'Пример ' + v.example,
        v.defaultValue && 'По умолчанию ' + v.defaultValue,
      ]
        .filter(Boolean)
        .join(' · '),
    )
    .join('\n')
  return {
    values: {
      Режим: rest.mode,
      Язык: 'ru',
      Переменные: variables || '—',
      Результаты: results || '—',
      'Параметры графа': JSON.stringify(other),
    } as Record<string, string | undefined>,
    steps: Object.fromEntries(
      Object.entries(nodes).map(([id, n]) => [id, JSON.stringify(n, null, 2)]),
    ),
  }
}
async function readVersion(number: number) {
  const { data } = await identity.scenarioServiceGetScenarioVersion(
    props.org,
    props.scenario.id!,
    number,
    { cache: 'no-store' },
  )
  const v = data.version
  if (!v) throw new Error()
  const { values, steps } = settings(v.source, v)
  const fields: Record<string, string | undefined> = {
    ...values,
    Язык: v.language,
  }
  for (const [id, step] of Object.entries(steps)) fields['Шаг ' + id] = step
  return { ...v, fields }
}
const changes = computed(() => {
  const draft = settings(review.value?.source, review.value ?? {})
  const before = review.value?.published
  const old = before ? settings(before.source, before) : undefined
  const rows = Object.keys(draft.values)
    .filter((key) => !old || old.values[key] !== draft.values[key])
    .map((key) => ({
      key,
      before: old?.values[key],
      after: draft.values[key],
    }))
  const ids = new Set([...Object.keys(draft.steps), ...Object.keys(old?.steps ?? {})])
  const names = (pick: (id: string) => boolean) => [...ids].filter(pick).sort().join(', ')
  if (!old) {
    rows.push({
      key: 'Шаги',
      before: undefined,
      after: names((id) => id in draft.steps),
    })
  } else {
    for (const [label, pick] of [
      ['Добавленные шаги', (id: string) => !(id in old.steps)],
      [
        'Изменённые шаги',
        (id: string) => id in old.steps && id in draft.steps && old.steps[id] !== draft.steps[id],
      ],
      ['Удалённые шаги', (id: string) => !(id in draft.steps)],
    ] as const) {
      const list = names(pick)
      if (list) rows.push({ key: label, before: undefined, after: list })
    }
  }
  return rows
})
const blocked = computed(() => review.value?.validation?.error)

watch(
  () => [props.disabled, props.scenario],
  () => {
    review.value = undefined
    stale.value = false
    error.value = ''
  },
)

async function check() {
  const draft = props.scenario
  if (!draft.id) return
  busy.value = true
  error.value = ''
  try {
    const { data } = await identity.scenarioServiceGetScenario(props.org, draft.id, {
      cache: 'no-store',
    })
    if (props.disabled || draft !== props.scenario) return
    if (!data.scenario?.revision || data.scenario.revision !== draft.revision) {
      stale.value = true
      return
    }
    review.value = data.scenario
    if (data.scenario.published && !data.scenario.hasUnpublishedChanges)
      emit('published', data.scenario)
  } catch (reason) {
    error.value = requestError(reason)
  } finally {
    busy.value = false
  }
}

async function publish() {
  const draft = review.value
  if (!draft?.id || !draft.validation?.canPublish || props.disabled) return
  busy.value = true
  error.value = ''
  try {
    const { data } = await identity.scenarioServicePublishScenario(props.org, draft.id, {
      expectedRevision: draft.revision,
      comment: comment.value,
    })
    if (!data.scenario?.published) throw new Error()
    if (props.scenario.revision === draft.revision) emit('published', data.scenario)
    review.value = undefined
    comment.value = ''
  } catch (reason) {
    review.value = undefined
    if (reason instanceof Response && reason.status === 409) stale.value = true
    else
      error.value =
        reason instanceof Response && reason.status === 400
          ? 'Сценарий не прошёл проверку. Исправьте ошибки и проверьте снова.'
          : requestError(reason)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="panel">
    <h2 v-if="version">Опубликована версия {{ version.number }}</h2>
    <h2 v-else>Публикация</h2>
    <template v-if="version">
      <small
        >{{ version.author || 'Автор недоступен' }} ·
        {{ version.publishedAt && new Date(version.publishedAt).toLocaleString('ru') }}</small
      >
      <p v-if="version.comment">{{ version.comment }}</p>
      <p v-if="scenario.hasUnpublishedChanges">Есть неопубликованные изменения</p>
    </template>
    <template v-if="editable">
      <p v-if="error" role="alert">{{ error }}</p>
      <template v-if="stale">
        <p role="alert">Черновик изменился. Загрузите новую редакцию и проверьте её снова.</p>
        <UiButton :disabled="disabled || busy" @click="emit('reload')"
          >Загрузить новую редакцию</UiButton
        >
      </template>
      <template v-else-if="review">
        <h3>Проверка редакции {{ review.revision }}</h3>
        <table>
          <thead>
            <tr>
              <th>Настройка</th>
              <th v-if="review.published">Версия {{ review.published.number }}</th>
              <th>Черновик</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in changes" :key="row.key">
              <th>{{ row.key }}</th>
              <td v-if="review.published">{{ row.before ?? '—' }}</td>
              <td>{{ row.after ?? '—' }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="review.published && !changes.length">Граф и настройки не изменились.</p>
        <p v-if="blocked" role="alert">Публикация заблокирована. {{ describe(blocked) }}</p>
        <template v-if="review.validation?.warnings?.length">
          <h4>Предупреждения</h4>
          <ul>
            <li v-for="(issue, i) in review.validation.warnings" :key="i">
              {{ describe(issue) }}
            </li>
          </ul>
        </template>
        <template v-if="!blocked">
          <p v-if="review.validation?.warnings?.length">
            Предупреждения не блокируют выпуск. Проверьте их и подтвердите публикацию.
          </p>
          <UiField
            v-model="comment"
            name="publicationComment"
            maxlength="4096"
            label="Комментарий (необязательно)"
          />
          <UiButton primary :disabled="busy || disabled" @click="publish"
            >Подтвердить публикацию</UiButton
          >
        </template>
        <UiButton :disabled="busy" @click="review = undefined">Отмена</UiButton>
      </template>
      <UiButton
        v-else-if="!version || scenario.hasUnpublishedChanges"
        :disabled="busy || disabled"
        @click="check"
        >Проверить перед публикацией</UiButton
      >
    </template>
    <VersionHistory
      v-if="!hideHistory && version?.number && scenario.revision"
      :key="version.number"
      :latest="version.number"
      :read="readVersion"
      :editable="editable"
      :disabled="disabled || busy"
      @restore="emit('restore', $event)"
    />
  </section>
</template>

<style scoped>
section {
  overflow-wrap: anywhere;
}
table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
}
td,
th {
  text-align: left;
  padding: 8px 4px;
  vertical-align: top;
  border-bottom: 1px solid #ffffff26;
  white-space: pre-wrap;
}
button {
  margin: 12px 8px 0 0;
}
</style>
