<script setup lang="ts" generic="T extends { id: string }">
import { computed, ref, useTemplateRef, watch } from 'vue'
import UiButton from './UiButton.vue'
import UiField from './UiField.vue'
import UiNotice from './UiNotice.vue'

const props = withDefaults(
  defineProps<{
    rows: T[]
    columns: string[]
    searchText: (row: T) => string
    label: string
    empty: string
    loading?: boolean
    error?: string
    pageSize?: number
  }>(),
  { pageSize: 5 },
)
defineEmits<{ retry: [] }>()
const search = useTemplateRef('search')
const query = ref('')
const page = ref(1)
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  return props.rows.filter((row) => props.searchText(row).toLowerCase().includes(term))
})
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / props.pageSize)))
const visible = computed(() =>
  filtered.value.slice((page.value - 1) * props.pageSize, page.value * props.pageSize),
)
watch(query, () => (page.value = 1))
watch(pages, (count) => (page.value = Math.min(page.value, count)))
</script>

<template>
  <section :aria-label="label">
    <UiField
      ref="search"
      v-model="query"
      type="search"
      label="Поиск"
      placeholder="Введите запрос"
    />
    <div v-if="loading" class="state" role="status">Загрузка…</div>
    <UiNotice v-else-if="error" error>
      {{ error }}
      <template #action
        ><UiButton
          @click="
            () => {
              search?.focus()
              $emit('retry')
            }
          "
          >Повторить</UiButton
        ></template
      >
    </UiNotice>
    <div v-else-if="!visible.length" class="state" role="status">
      {{ query.trim() ? 'Ничего не найдено' : empty }}
      <UiButton
        v-if="query.trim()"
        @click="
          () => {
            query = ''
            search?.focus()
          }
        "
        >Сбросить поиск</UiButton
      >
    </div>
    <template v-else>
      <table :aria-label="label">
        <thead>
          <tr>
            <th v-for="column in columns" :key="column" scope="col">{{ column }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in visible" :key="row.id">
            <slot :row="row" />
          </tr>
        </tbody>
      </table>
      <footer>
        <span aria-live="polite">Страница {{ page }} из {{ pages }}</span>
        <UiButton :disabled="page === 1" @click="page--">Назад</UiButton>
        <UiButton :disabled="page === pages" @click="page++">Далее</UiButton>
      </footer>
    </template>
  </section>
</template>

<style scoped>
section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 15px;
}
.state {
  display: grid;
  justify-items: center;
  gap: 16px;
  padding: 40px 0;
}
table {
  width: 100%;
  border-collapse: collapse;
}
th {
  text-align: left;
  color: #aab4c3;
  font-size: 12px;
  font-weight: 500;
}
th,
tr :deep(td) {
  padding: 12px 8px;
  border-bottom: 1px solid #ffffff14;
  overflow-wrap: anywhere;
}
footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
footer span {
  margin-right: auto;
  color: #aab4c3;
  font-size: 13px;
}
@media (max-width: 600px) {
  thead {
    position: absolute;
    clip-path: inset(50%);
    width: 1px;
    height: 1px;
    overflow: hidden;
  }
  table,
  tbody {
    display: block;
  }
  tbody tr {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
    padding: 16px 0;
    border-bottom: 1px solid #ffffff14;
  }
  tr :deep(td) {
    padding: 0;
    border: 0;
  }
  tr :deep(td:last-child) {
    grid-area: 1 / 2 / span 2;
  }
}
</style>
