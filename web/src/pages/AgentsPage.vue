<script setup lang="ts">
import LaunchCheck from '../components/cabinet/LaunchCheck.vue'
import ScenarioLinks from '../components/cabinet/ScenarioLinks.vue'
import ArchiveActions from '../components/cabinet/ArchiveActions.vue'
import DraftStatus from '../components/cabinet/DraftStatus.vue'
import { copyTitle, useDraft } from '../components/cabinet/useDraft'
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { identity } from '../api/identity'
import AgentPublication from '../components/cabinet/AgentPublication.vue'
import AgentBehavior from '../components/cabinet/AgentBehavior.vue'
import AgentSpeech from '../components/cabinet/AgentSpeech.vue'
import type { V1Agent, V1AgentBehavior, V1AgentModel, V1AgentSpeech } from '../api/generated/Api'
import { canManage, type Organization, type Run } from '../components/cabinet/cabinet'
import UiField from '../components/ui/UiField.vue'
import UiButton from '../components/ui/UiButton.vue'
import UiForm from '../components/ui/UiForm.vue'

const props = defineProps<{
  organization: Organization
  agents: V1Agent[]
  models: V1AgentModel[]
  agent?: V1Agent
  run: Run
}>()
const route = useRoute()
const { id, role } = props.organization
const base = '/app/organizations/' + id + '/agents'
const archive = route.params.agentId === 'archive'
const editable = canManage(role) && props.agent?.status !== 'archived'
const search = ref('')
const status = ref('')
const states: Record<string, string> = {
  draft: 'Черновик',
  published: 'Опубликован',
  archived: 'В архиве',
}
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase()
  return props.agents.filter(
    (a) => (!status.value || status.value === a.status) && a.title?.toLowerCase().includes(query),
  )
})

// Keep the revision paired with the local fields when the cabinet refreshes on focus.
const title = ref(props.agent?.title ?? '')
const name = ref(props.agent?.name ?? '')
const description = ref(props.agent?.description ?? '')
const speech = ref<V1AgentSpeech>({ ...props.agent?.speech })
const behavior = ref<V1AgentBehavior>({
  allowInterruption: true,
  responseTimeoutSeconds: 15,
  maxDurationMinutes: 5,
  classificationContext: '',
  ...props.agent?.behavior,
})
// AgentSpeech chooses catalog defaults on mount when the API has no speech settings.
let defaultSpeech: V1AgentSpeech = {}
onMounted(() => {
  if (!props.agent?.speech) defaultSpeech = { ...speech.value }
})
const body = () => ({
  title: title.value.trim(),
  name: name.value.trim(),
  description: description.value,
  behavior: behavior.value,
  speech: speech.value.language ? speech.value : undefined,
})
function compare(agent?: V1Agent) {
  return {
    Название: agent?.title,
    Имя: agent?.name,
    Описание: agent?.description,
    Речь: agent?.speech,
    Поведение: agent?.behavior,
  }
}
async function create(newTitle: string) {
  const { data } = await identity.agentServiceCreateAgent(id, {
    ...body(),
    title: newTitle,
  })
  if (!data.agent?.id) throw new Error()
  return base + '/' + data.agent.id
}
const page = String(route.params.agentId)
const {
  last,
  dirty,
  saving,
  status: saveStatus,
  error,
  conflict,
  save,
  reload,
  restore,
  copy,
} = useDraft<V1Agent>({
  initial: editable ? props.agent : undefined,
  run: props.run,
  fields: () => [title.value, name.value, description.value, speech.value, behavior.value],
  valid: () => !!title.value.trim(),
  read: async () =>
    (await identity.agentServiceGetAgent(id, page, { cache: 'no-store' })).data.agent,
  write: async (expectedRevision) => {
    const { data } = await identity.agentServiceUpdateAgent(id, page, {
      ...body(),
      expectedRevision,
    })
    if (!data.agent) throw new Error()
    return data.agent
  },
  restore: async (number, expectedRevision) =>
    (
      await identity.agentServiceRestoreAgentVersion(id, page, number, {
        expectedRevision,
      })
    ).data.agent,
  apply(agent, reloaded) {
    if (!reloaded) return
    title.value = agent.title ?? ''
    name.value = agent.name ?? ''
    description.value = agent.description ?? ''
    speech.value = { ...(agent.speech ?? defaultSpeech) }
    behavior.value = { ...agent.behavior }
  },
  copy: () => create(copyTitle(title.value)),
})
function submit() {
  if (page === 'new') return props.run(() => create(title.value.trim()), 'Черновик сохранён')
  return save()
}
</script>

<template>
  <template v-if="!route.params.agentId || archive">
    <div class="row">
      <h1>{{ archive ? 'Архив агентов' : 'Агенты' }}</h1>
      <RouterLink v-if="canManage(role)" :to="archive ? base : base + '/archive'">{{
        archive ? 'Все агенты' : 'Архив'
      }}</RouterLink>
      <UiButton v-if="editable && !archive" primary @click="$router.push(base + '/new')"
        >Создать агента</UiButton
      >
    </div>
    <div class="filters">
      <UiField v-model="search" name="search" type="search" label="Поиск по названию" />
      <label v-if="!archive"
        >Состояние<select v-model="status">
          <option value="">Все состояния</option>
          <option
            v-for="(label, key) in {
              draft: states.draft,
              published: states.published,
            }"
            :key="key"
            :value="key"
          >
            {{ label }}
          </option>
        </select></label
      >
    </div>
    <p v-if="!filtered.length" role="status">
      {{ search || status ? 'Агенты не найдены.' : archive ? 'Архив пуст.' : 'Агентов пока нет.' }}
    </p>
    <div class="cards">
      <RouterLink v-for="item in filtered" :key="item.id" class="panel" :to="base + '/' + item.id">
        <small
          >{{ states[item.status ?? '']
          }}<template v-if="item.published"> · Версия {{ item.published.number }}</template
          ><template v-if="item.revision"> · Редакция {{ item.revision }}</template></small
        >
        <p v-if="item.hasUnpublishedChanges">Есть неопубликованные изменения</p>
        <h2>{{ item.title }}</h2>
        <p>{{ item.name || 'Имя не задано' }}</p>
        <p v-if="item.speech">
          {{ item.speech.language }} ·
          {{
            models
              .find((m) => m.id === item.speech?.tts)
              ?.voices?.find((v) => v.id === item.speech?.voice)?.name ?? item.speech.voice
          }}
        </p>
        <p v-if="role !== 'viewer'">Сценариев · {{ item.scenarioCount ?? 0 }}</p>
        <small v-if="item.description">{{ item.description }}</small>
      </RouterLink>
    </div>
    <AgentSpeech
      v-if="!archive"
      class="panel"
      v-model="speech"
      :org="id"
      :models="models"
      samples-only
    />
  </template>
  <template v-else>
    <RouterLink :to="base">← Все агенты</RouterLink>
    <template v-if="agent || (editable && route.params.agentId === 'new')">
      <h1>{{ last?.title ?? agent?.title ?? 'Новый агент' }}</h1>
      <small v-if="agent?.revision"
        >{{ agent?.status === 'archived' ? 'В архиве' : 'Черновик' }} · Редакция
        {{ editable ? last?.revision : agent.revision }}</small
      >
      <UiForm
        v-if="editable"
        class="panel paired-form"
        submit-label="Сохранить черновик"
        :busy="saving"
        :disabled="conflict !== undefined"
        @submit="submit"
      >
        <div class="field-pair">
          <UiField
            v-model="title"
            name="title"
            maxlength="256"
            label="Название в кабинете"
            required
            pattern=".*\S.*"
          />
          <UiField v-model="name" name="name" maxlength="256" label="Имя агента в разговоре" />
        </div>
        <label
          >Описание<textarea
            v-model="description"
            name="description"
            maxlength="4096"
            rows="4"
          ></textarea>
        </label>
        <AgentSpeech v-model="speech" :org="id" :models="models" />
        <AgentBehavior v-model="behavior" />
        <DraftStatus
          v-if="agent"
          :last="last"
          :saving="saving"
          :error="error"
          :status="saveStatus"
          :conflict="conflict"
          :local="compare(body())"
          :remote="compare(conflict ?? undefined)"
          @reload="reload"
          @copy="copy"
        />
      </UiForm>
      <section v-else class="panel">
        <small>Имя агента в разговоре</small>
        <p>{{ agent?.name || 'Не задано' }}</p>
        <small>Описание</small>
        <p>{{ agent?.description || 'Нет описания' }}</p>
        <AgentSpeech
          :model-value="agent?.speech ?? {}"
          :org="id"
          :models="models"
          :samples-only="role === 'viewer'"
          readonly
        />
        <AgentBehavior :model-value="agent?.behavior ?? {}" readonly />
      </section>
      <ScenarioLinks
        v-if="agent && role !== 'viewer' && agent.status !== 'archived'"
        :key="last?.revision"
        :org="id"
        :agent-id="page"
        :editable="editable"
        :disabled="dirty || saving || conflict !== undefined"
      />
      <LaunchCheck v-if="agent && agent.status !== 'archived'" :org="id" :agent-id="page" />
      <AgentPublication
        v-if="agent"
        :org="id"
        :agent="last ?? agent"
        :editable="editable"
        :disabled="dirty || saving || conflict !== undefined"
        @reload="reload"
        @published="last = $event"
        @restore="restore"
      />
      <ArchiveActions
        v-if="agent && canManage(role)"
        :org="id"
        kind="agent"
        :item="last ?? agent"
        :disabled="dirty || saving || conflict !== undefined"
        :run="run"
      />
    </template>
    <p v-else role="status">Агент недоступен.</p>
  </template>
</template>

<style scoped>
.filters,
.cards {
  display: grid;
  gap: 16px;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
}
label {
  font-size: 13px;
  font-weight: 600;
}
.cards a {
  margin: 8px 0;
  font-weight: 400;
}
.cards a:hover,
.cards a:focus-visible {
  border-color: #a4f5c2;
}
.cards h2 {
  margin: 12px 0;
}
textarea {
  display: block;
  width: 100%;
  resize: vertical;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
  padding: 11px 13px;
  color: inherit;
  font: inherit;
  font-size: 16px;
  margin-top: 7px;
}
section p {
  white-space: pre-wrap;
}
</style>
