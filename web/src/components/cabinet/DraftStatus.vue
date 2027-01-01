<script setup lang="ts">
import { computed, ref } from 'vue'
import UiButton from '../ui/UiButton.vue'
import type { DraftInfo, SaveStatus } from './useDraft'

const props = defineProps<{
  last?: DraftInfo
  conflict?: DraftInfo | null
  status: SaveStatus
  error: string
  saving: boolean
  local: Record<string, unknown>
  remote: Record<string, unknown>
}>()
defineEmits<{ copy: []; reload: [] }>()
const messages = {
  idle: '',
  dirty: 'Есть несохранённые изменения',
  saved: 'Черновик сохранён',
  loaded: 'Загружена актуальная редакция',
}
const comparing = ref(false)
const display = (value: unknown) =>
  typeof value === 'string' ? value : JSON.stringify(value, null, 2)
const changes = computed(() =>
  Object.keys(props.local).filter(
    (key) => display(props.local[key]) !== display(props.remote[key]),
  ),
)
const date = (iso: string) => new Date(iso).toLocaleString('ru-RU')
</script>

<template>
  <div class="draft">
    <small v-if="last?.updatedAt"
      >Последнее сохранение ·
      <time :datetime="last.updatedAt">{{ date(last.updatedAt) }}</time></small
    >
    <p v-if="error" role="alert">{{ error }}</p>
    <small v-if="saving" role="status">Сохраняем изменения…</small>
    <small v-else-if="!error && !conflict" role="status">{{ messages[status] }}</small>
    <template v-if="conflict === null && !saving">
      <strong role="alert">Конфликт правок. Не удалось загрузить общий черновик.</strong>
      <UiButton @click="$emit('reload')">Повторить загрузку</UiButton>
      <UiButton @click="$emit('copy')">Сохранить копию</UiButton>
    </template>
    <template v-if="conflict">
      <strong role="alert">Конфликт правок · Редакция {{ conflict.revision }}</strong>
      <span
        >Изменил(а) {{ conflict.updatedBy || 'Бывший участник' }} ·
        <time v-if="conflict.updatedAt" :datetime="conflict.updatedAt">{{
          date(conflict.updatedAt)
        }}</time>
      </span>
      <div class="row">
        <UiButton :aria-expanded="comparing" @click="comparing = !comparing">Сравнить</UiButton>
        <UiButton primary :disabled="saving" @click="$emit('copy')">Сохранить копию</UiButton>
        <UiButton :disabled="saving" @click="$emit('reload')"
          >Загрузить актуальную редакцию</UiButton
        >
      </div>
      <small>Загрузка заменит ваши несохранённые изменения.</small>
      <template v-if="comparing">
        <small v-if="!changes.length">Различий нет.</small>
        <div v-for="key in changes" :key="key">
          <strong>{{ key }}</strong>
          <div class="diff">
            <div>
              <small>Ваш вариант</small>
              <pre>{{ display(local[key]) || '—' }}</pre>
            </div>
            <div>
              <small>Общий черновик</small>
              <pre>{{ display(remote[key]) || '—' }}</pre>
            </div>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<style scoped>
.draft {
  display: grid;
  gap: 10px;
  min-width: 0;
  overflow-wrap: anywhere;
}
[role='alert'] {
  color: #ffaca8;
}
.diff {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
  gap: 12px;
  margin-top: 8px;
}
pre {
  white-space: pre-wrap;
  font: inherit;
  background: #101827;
  padding: 12px;
  border-radius: 8px;
  max-height: 24rem;
  overflow: auto;
}
</style>
