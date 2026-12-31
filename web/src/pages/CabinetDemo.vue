<script setup lang="ts">
import { computed, nextTick, onUnmounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import CabinetLayout from '../components/cabinet/CabinetLayout.vue'
import UiButton from '../components/ui/UiButton.vue'
import UiConfirm from '../components/ui/UiConfirm.vue'
import UiField from '../components/ui/UiField.vue'
import UiForm from '../components/ui/UiForm.vue'
import UiMenu from '../components/ui/UiMenu.vue'
import UiNotice from '../components/ui/UiNotice.vue'
import UiTable from '../components/ui/UiTable.vue'
import { organizations, demoScenarios, type Scenario } from './demo'

defineProps<{
  profile: { name: string; email: string }
  busy: boolean
  logoutError: string
}>()
defineEmits<{ logout: [] }>()

const route = useRoute()
const current = computed(() => organizations.find((org) => org.id === route.params.organizationId))
const archive = computed(() => route.query.view === 'archive')
const data = reactive(new Map(organizations.map((org) => [org.id, demoScenarios()])))
const scenarios = computed(() => data.get(current.value?.id ?? '') ?? [])
const rows = computed(() => scenarios.value.filter((row) => row.archived === archive.value))
const pending = ref<Scenario>()
const notice = ref('')
const creating = ref(false)
const draft = useTemplateRef('draft')
const heading = useTemplateRef('heading')
const name = ref('')
const error = ref('')
const loading = ref(false)
const failed = ref(false)
let timer: number

function load(fail = false) {
  window.clearTimeout(timer)
  loading.value = true
  failed.value = false
  timer = window.setTimeout(() => {
    loading.value = false
    failed.value = fail
  }, 500)
}
onUnmounted(() => window.clearTimeout(timer))
watch(
  () => route.fullPath,
  () => {
    pending.value = undefined
    creating.value = false
    notice.value = ''
    load()
  },
  { immediate: true },
)

async function startDraft() {
  name.value = error.value = notice.value = ''
  creating.value = true
  await nextTick()
  draft.value?.focus()
}

function closeDraft() {
  creating.value = false
  heading.value?.focus()
}

function createDraft() {
  const title = name.value.trim()
  if (!title || scenarios.value.some((row) => row.name === title)) {
    error.value = title
      ? 'Сценарий «' + title + '» уже есть в этой организации. Выберите другое название.'
      : 'Введите название сценария.'
    return
  }
  scenarios.value.unshift({
    id: String(scenarios.value.length),
    name: title,
    published: false,
    archived: false,
  })
  notice.value = 'Создан черновик «' + title + '»'
  closeDraft()
}

function toggleArchive(row: Scenario) {
  row.archived = !row.archived
  notice.value = 'Сценарий «' + row.name + (row.archived ? '» перенесён в архив' : '» восстановлен')
  pending.value = undefined
  heading.value?.focus()
}
</script>

<template>
  <CabinetLayout
    v-if="current"
    :current="current"
    :organizations="organizations"
    :profile="profile"
    :navigation="[
      { label: 'Сценарии', to: route.path, active: !archive },
      {
        label: 'Архив',
        to: { path: route.path, query: { view: 'archive' } },
        active: archive,
      },
    ]"
  >
    <template #profile="{ close }">
      <button type="button" :disabled="busy" @click="$emit('logout')">
        {{ busy ? 'Выходим…' : 'Выйти' }}
      </button>
      <UiNotice v-if="logoutError" error>{{ logoutError }}</UiNotice>
      <button
        type="button"
        @click="
          () => {
            close()
            load(true)
          }
        "
      >
        Показать ошибку загрузки
      </button>
    </template>

    <div class="eyebrow"><span class="eyebrow-line"></span>ДЕМОКАБИНЕТ</div>
    <div class="heading">
      <h1 ref="heading" tabindex="-1">{{ archive ? 'Архив' : 'Сценарии' }}</h1>
      <UiButton v-if="!archive && !creating" primary @click="startDraft"
        >＋ Новый черновик</UiButton
      >
    </div>
    <UiForm v-if="creating" class="panel" submit-label="Создать" @submit="createDraft">
      <UiField
        ref="draft"
        v-model="name"
        name="draft"
        label="Название сценария"
        :error="error"
        @input="error = ''"
      />
      <template #actions><UiButton @click="closeDraft">Отмена</UiButton></template>
    </UiForm>
    <UiNotice v-if="notice" dismissible @dismiss="notice = ''">{{ notice }}</UiNotice>
    <UiTable
      :key="route.fullPath"
      class="panel"
      label="Список сценариев"
      :columns="['Название', 'Статус', 'Действия']"
      :rows="rows"
      :search-text="(row) => row.name"
      :loading="loading"
      :empty="archive ? 'В архиве пока нет сценариев' : 'Пока нет сценариев'"
      :error="
        failed
          ? 'Не удалось загрузить сценарии организации «' +
            current.name +
            '». Проверьте соединение и повторите попытку.'
          : ''
      "
      @retry="load()"
    >
      <template #default="{ row }">
        <td class="title">{{ row.name }}</td>
        <td>
          <span class="badge" :class="{ live: row.published }">{{
            row.published ? 'Опубликован' : 'Черновик'
          }}</span>
        </td>
        <td class="actions">
          <UiMenu :label="'Действия для «' + row.name + '»'">
            <template #trigger>•••</template>
            <template #default="{ close }">
              <button
                type="button"
                @click="
                  () => {
                    close()
                    pending = row
                  }
                "
              >
                {{ archive ? 'Восстановить' : 'В архив' }}
              </button>
            </template>
          </UiMenu>
        </td>
      </template>
    </UiTable>
    <UiConfirm
      v-if="pending"
      :title="archive ? 'Восстановить сценарий?' : 'Перенести в архив?'"
      :confirm-label="archive ? 'Восстановить' : 'В архив'"
      @confirm="toggleArchive(pending)"
      @cancel="pending = undefined"
    >
      {{ pending.name }} · {{ current.name }}
    </UiConfirm>
  </CabinetLayout>
  <main v-else class="missing">
    Организация недоступна.
    <UiButton :disabled="busy" @click="$emit('logout')">Выйти</UiButton>
    <UiNotice v-if="logoutError" error>{{ logoutError }}</UiNotice>
    <RouterLink to="/app">Открыть демо</RouterLink>
  </main>
</template>

<style scoped>
.heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin: 12px 0 26px;
}
h1 {
  margin: 0;
  font-size: clamp(32px, 4vw, 46px);
  letter-spacing: -0.055em;
  line-height: 1.15;
}
.panel {
  padding: clamp(14px, 2.5vw, 28px);
  margin: 18px 0;
  border: 1px solid #ffffff17;
  border-radius: 14px;
  background: linear-gradient(140deg, #182335, #131e2d);
}
.title {
  font-weight: 600;
}
.badge {
  display: inline-block;
  padding: 5px 9px;
  background: #ffffff09;
  color: #bec8d6;
  border-radius: 20px;
  font-size: 12px;
}
.live {
  color: #a4f5c2;
  background: #a4f5c211;
}
.actions {
  width: 76px;
}
.missing {
  padding: 40px;
}
.missing a {
  text-decoration: underline;
}
@media (min-width: 601px) {
  .title {
    width: 60%;
  }
}
@media (max-width: 600px) {
  .actions {
    width: 46px;
  }
}
</style>
