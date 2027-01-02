<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { requestError } from '../../api/identity'
import UiButton from '../ui/UiButton.vue'

type Release = {
  number?: number
  author?: string
  comment?: string
  publishedAt?: string
  fields: Record<string, string | number | undefined>
}
const props = defineProps<{
  latest: number
  editable: boolean
  disabled: boolean
  read: (number: number) => Promise<Release>
}>()
const emit = defineEmits<{ restore: [number: number] }>()
const open = ref(false)
const selected = ref(Math.max(1, props.latest - 1))
const compared = ref(props.latest > 1 ? props.latest : 0)
const releases = ref<Release[]>([])
const error = ref('')
const keys = computed(() => [...new Set(releases.value.flatMap((v) => Object.keys(v.fields)))])
watch([open, selected, compared], async (_, __, cleanup) => {
  let stale = false
  cleanup(() => {
    stale = true
  })
  releases.value = []
  error.value = ''
  if (!open.value) return
  try {
    const numbers = [selected.value]
    if (compared.value && compared.value !== selected.value) numbers.push(compared.value)
    const data = await Promise.all(numbers.map((n) => props.read(n)))
    if (!stale) releases.value = data
  } catch (reason) {
    if (!stale) error.value = requestError(reason)
  }
})
function restore(number: number) {
  if (
    window.confirm(
      `Заменить общий черновик версией ${number}? Текущие правки будут потеряны. Публикация останется прежней.`,
    )
  )
    emit('restore', number)
}
</script>

<template>
  <section class="history">
    <UiButton :aria-expanded="open" @click="open = !open">История версий</UiButton>
    <template v-if="open">
      <div class="row">
        <label
          >Версия
          <select v-model="selected">
            <option v-for="n in latest" :key="n" :value="n">{{ n }}</option>
          </select>
        </label>
        <label v-if="latest > 1"
          >Сравнить с версией
          <select v-model="compared">
            <option :value="0">Без сравнения</option>
            <option v-for="n in latest" :key="n" :value="n" :disabled="n === selected">
              {{ n }}
            </option>
          </select>
        </label>
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-else-if="!releases.length" role="status">Загружаем версии…</p>
      <table v-else>
        <thead>
          <tr>
            <th>Настройка</th>
            <th v-for="v in releases" :key="v.number">
              Версия {{ v.number }}
              <small
                >{{ v.author || 'Автор недоступен' }} ·
                {{ v.publishedAt && new Date(v.publishedAt).toLocaleString('ru') }}</small
              >
              <p>{{ v.comment || 'Без комментария' }}</p>
              <UiButton v-if="editable && v.number" :disabled="disabled" @click="restore(v.number)"
                >Восстановить версию {{ v.number }}</UiButton
              >
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="key in keys"
            :key="key"
            :class="{
              changed:
                releases.length === 2 && releases[0]?.fields[key] !== releases[1]?.fields[key],
            }"
          >
            <th>{{ key }}</th>
            <td v-for="v in releases" :key="v.number">
              {{ v.fields[key] ?? '—' }}
            </td>
          </tr>
        </tbody>
      </table>
    </template>
  </section>
</template>

<style scoped>
.history {
  margin-top: 1rem;
  overflow-x: auto;
}
.row {
  margin: 1rem 0;
}
select {
  width: auto;
  margin-left: 0.5rem;
}
table {
  width: 100%;
  min-width: 32rem;
  table-layout: fixed;
  border-collapse: collapse;
}
small {
  display: block;
  font-weight: normal;
}
th,
td {
  text-align: left;
  vertical-align: top;
  padding: 0.65rem;
  white-space: pre-wrap;
  border-bottom: 1px solid #ffffff26;
}
tr.changed {
  background: #a4f5c21a;
}
.changed th {
  border-left: 3px solid #a4f5c2;
}
</style>
