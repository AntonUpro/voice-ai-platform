<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { identity, requestError } from '../../api/identity'
import type { V1Agent, V1AgentVersion } from '../../api/generated/Api'
import VersionHistory from './VersionHistory.vue'
import UiButton from '../ui/UiButton.vue'
import UiField from '../ui/UiField.vue'

const props = defineProps<{
  org: string
  agent: V1Agent
  editable: boolean
  disabled: boolean
  hideHistory?: boolean
}>()
const emit = defineEmits<{
  published: [agent: V1Agent]
  restore: [number: number]
  reload: []
}>()
const review = ref<V1Agent>()
const compatible = ref(false)
const busy = ref(false)
const stale = ref(false)
const comment = ref('')
const error = ref('')
const version = computed(() => props.agent.published)

function settings(a?: V1Agent | V1AgentVersion) {
  const s = a?.speech
  const b = a?.behavior
  return {
    'Имя в разговоре': a?.name,
    Язык: s?.language,
    Голос: s?.voice,
    Распознавание: s?.asr,
    Синтез: s?.tts,
    Понимание: s?.llm,
    'Скорость, %': s?.speedPercent ?? 'По умолчанию',
    'Высота, полутоны': s?.pitchSemitones ?? 'По умолчанию',
    Перебивание: b?.allowInterruption ? 'Разрешено' : 'Запрещено',
    'Ожидание, с': b?.responseTimeoutSeconds,
    'Длительность, мин': b?.maxDurationMinutes,
    'Контекст Hybrid': b?.classificationContext,
  }
}
async function readVersion(number: number) {
  const { data } = await identity.agentServiceGetAgentVersion(props.org, props.agent.id!, number, {
    cache: 'no-store',
  })
  const v = data.version
  if (!v) throw new Error()
  return { ...v, fields: settings(v) }
}
const changes = computed(() => {
  const previous = settings(review.value?.published)
  const next = settings(review.value)
  return (Object.keys(next) as Array<keyof typeof next>)
    .filter((key) => !review.value?.published || previous[key] !== next[key])
    .map((key) => ({ key, before: previous[key], after: next[key] }))
})

watch(
  () => [props.disabled, props.agent],
  () => {
    review.value = undefined
    stale.value = false
    error.value = ''
  },
)

async function check() {
  const draft = props.agent
  if (!draft.id) return
  busy.value = true
  error.value = ''
  try {
    const { data } = await identity.agentServiceGetAgent(props.org, draft.id, {
      cache: 'no-store',
    })
    if (props.disabled || draft !== props.agent) return
    if (!data.agent?.revision || data.agent.revision !== draft.revision) {
      stale.value = true
      return
    }
    review.value = data.agent
    compatible.value = !!data.compatible
    if (data.agent.published && !data.agent.hasUnpublishedChanges) emit('published', data.agent)
  } catch (reason) {
    error.value = requestError(reason)
  } finally {
    busy.value = false
  }
}

async function publish() {
  const draft = review.value
  if (!draft?.id || !compatible.value || props.disabled) return
  busy.value = true
  error.value = ''
  try {
    const { data } = await identity.agentServicePublishAgent(props.org, draft.id, {
      expectedRevision: draft.revision,
      comment: comment.value,
    })
    if (!data.agent?.published) throw new Error()
    if (props.agent.revision === draft.revision) emit('published', data.agent)
    review.value = undefined
    comment.value = ''
  } catch (reason) {
    review.value = undefined
    if (reason instanceof Response && reason.status === 409) stale.value = true
    else
      error.value =
        reason instanceof Response && reason.status === 400
          ? 'Проверьте доступность моделей и голоса перед повторной публикацией.'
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
      <p v-if="agent.hasUnpublishedChanges">Есть неопубликованные изменения</p>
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
        <p v-if="!compatible" role="alert">
          Выберите доступные совместимые модели и голос и сохраните черновик.
        </p>
        <template v-else>
          <p>Модели и голос совместимы.</p>
          <p>Проверка совместимости не проверяет звучание. Прослушайте голос перед выпуском.</p>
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
        v-else-if="!version || agent.hasUnpublishedChanges"
        :disabled="busy || disabled"
        @click="check"
        >Проверить перед публикацией</UiButton
      >
    </template>
    <VersionHistory
      v-if="!hideHistory && version?.number && agent.revision"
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
