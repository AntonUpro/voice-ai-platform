<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from 'vue-router'
import { identity, requestError } from '../../api/identity'
import type {
  HttpResponse,
  RpcStatus,
  V1Agent,
  V1AgentBehavior,
  V1AgentModel,
  V1AgentSpeech,
  V1ListScenariosResponse,
  V1Scenario,
  V1ScenarioDiagnostic,
  V1ScenarioResult,
  V1ScenarioTexts,
  V1ScenarioVariable,
} from '../../api/generated/Api'
import {
  clearOnboardingProgress,
  readOnboardingProgress,
  skipOnboarding,
  writeOnboardingProgress,
  type OnboardingProgress,
  type OnboardingStep,
} from './onboarding'
import type { Organization } from './cabinet'
import AgentBehavior from './AgentBehavior.vue'
import AgentPublication from './AgentPublication.vue'
import AgentSpeech from './AgentSpeech.vue'
import ScenarioPublication from './ScenarioPublication.vue'
import SimulationChat from './SimulationChat.vue'
import UiButton from '../ui/UiButton.vue'

const props = defineProps<{
  organization: Organization
  models: V1AgentModel[]
  agents: V1Agent[]
  list: V1ListScenariosResponse
  email: string
}>()
const id = props.organization.id
const router = useRouter()
const stepOrder: OnboardingStep[] = ['task', 'agent', 'scenario', 'test', 'publish']
const stepItems: { id: OnboardingStep; label: string }[] = [
  { id: 'task', label: 'Задача' },
  { id: 'agent', label: 'Агент' },
  { id: 'scenario', label: 'Сценарий' },
  { id: 'test', label: 'Проверка диалога' },
  { id: 'publish', label: 'Публикация' },
]
const endings = ['agreement', 'refusal', 'undecided'] as const
type Ending = (typeof endings)[number]
type FullTexts = Record<keyof V1ScenarioTexts, string>
type FullResults = Record<Ending, Required<V1ScenarioResult>>

const textFields: { key: keyof V1ScenarioTexts; label: string }[] = [
  { key: 'greeting', label: 'Приветствие' },
  { key: 'question', label: 'Вопрос' },
  { key: 'clarification', label: 'Уточнение' },
  { key: 'agreement', label: 'Согласие' },
  { key: 'refusal', label: 'Отказ' },
  { key: 'undecided', label: 'Нет решения' },
]
const textLabels: Record<keyof V1ScenarioTexts, string> = {
  greeting: 'Приветствие',
  question: 'Вопрос',
  clarification: 'Уточнение',
  agreement: 'Согласие',
  refusal: 'Отказ',
  undecided: 'Нет решения',
}

function emptyTexts(): FullTexts {
  return {
    greeting: '',
    question: '',
    clarification: '',
    agreement: '',
    refusal: '',
    undecided: '',
  }
}
function emptyResults(): FullResults {
  return {
    agreement: { code: '', name: '' },
    refusal: { code: '', name: '' },
    undecided: { code: '', name: '' },
  }
}

const progress = ref<OnboardingProgress>(readOnboardingProgress(id, props.email) ?? {})
const step = ref<OnboardingStep>(progress.value.step ?? 'task')
const loading = ref(true)

const extraAgents = ref<V1Agent[]>([])
const extraScenarios = ref<V1Scenario[]>([])

const knownAgents = computed(() => {
  const map = new Map<string, V1Agent>()
  for (const agent of [...extraAgents.value, ...props.agents]) {
    if (agent.id && agent.status !== 'archived') map.set(agent.id, agent)
  }
  if (localAgent.value?.id) map.set(localAgent.value.id, localAgent.value)
  return [...map.values()]
})
const knownScenarios = computed(() => {
  const map = new Map<string, V1Scenario>()
  for (const scenario of [...extraScenarios.value, ...(props.list.scenarios ?? [])]) {
    if (scenario.id && scenario.status !== 'archived') map.set(scenario.id, scenario)
  }
  if (localScenario.value?.id) map.set(localScenario.value.id, localScenario.value)
  return [...map.values()]
})

const localAgent = ref<V1Agent>()
const agentCompatible = ref(true)
const agentMode = ref<'existing' | 'create'>(
  progress.value.agentId || knownAgents.value.length ? 'existing' : 'create',
)
const selectedAgentId = ref(progress.value.agentId ?? '')
const agentLoading = ref(false)
const creatingAgent = ref(false)
const agentError = ref('')
const newAgentTitle = ref('')
const newAgentName = ref('')
const newAgentDescription = ref('')
const newAgentSpeech = ref<V1AgentSpeech>({})
const newAgentBehavior = ref<V1AgentBehavior>({
  allowInterruption: true,
  responseTimeoutSeconds: 15,
  maxDurationMinutes: 5,
  classificationContext: '',
})

const localScenario = ref<V1Scenario>()
const selectedScenarioId = ref('')
const scenarioLoading = ref(false)
const scenarioCreating = ref(false)
const scenarioSaving = ref(false)
const scenarioDirty = ref(false)
const scenarioConflict = ref(false)
const scenarioError = ref('')
const newScenarioTitle = ref('Подтверждение заказа')
const scenarioTitle = ref('')
const scenarioFlow = ref<'scripted' | 'hybrid'>('scripted')
const scenarioTexts = ref<FullTexts>(emptyTexts())
const scenarioResults = ref<FullResults>(emptyResults())

const launchReady = ref(false)
const launchBusy = ref(false)
const launchError = ref('')
const launchVariables = ref<V1ScenarioVariable[]>([])
const testKey = ref(0)

const finishing = ref(false)
const finishingError = ref('')

let applying = false
let editVersion = 0
let saveTimer: number | undefined
let scenarioSavePromise: Promise<void> | undefined

const currentAgent = computed(() => {
  if (localAgent.value?.id) return localAgent.value
  return knownAgents.value.find((a) => a.id === progress.value.agentId)
})
const currentScenario = computed(() => {
  if (localScenario.value?.id) return localScenario.value
  return knownScenarios.value.find((s) => s.id === progress.value.scenarioId)
})
const tested = computed(
  () =>
    !!localAgent.value?.id &&
    !!localScenario.value?.id &&
    !!localAgent.value.revision &&
    !!localScenario.value.revision &&
    progress.value.testedAgentRevision === localAgent.value.revision &&
    progress.value.testedScenarioRevision === localScenario.value.revision,
)
const agentPublished = computed(
  () => !!localAgent.value?.published && !localAgent.value.hasUnpublishedChanges,
)
const scenarioPublished = computed(
  () => !!localScenario.value?.published && !localScenario.value.hasUnpublishedChanges,
)
const bothPublished = computed(() => agentPublished.value && scenarioPublished.value)
const partialPublished = computed(
  () =>
    (agentPublished.value && !scenarioPublished.value) ||
    (scenarioPublished.value && !agentPublished.value),
)
const scenarioSaveText = computed(() => {
  if (scenarioSaving.value) return 'Сохраняем…'
  if (scenarioDirty.value) return 'Есть несохранённые изменения'
  return localScenario.value ? 'Черновик сохранён' : ''
})

function operationError(reason: unknown, fallback: string) {
  if (!(reason instanceof Response)) return 'Не удалось связаться с сервером. Попробуйте ещё раз.'
  const detail = (reason as HttpResponse<unknown, RpcStatus>).error?.message
  if (reason.status === 409) {
    return 'Черновик изменён другим сотрудником. Загрузите актуальную редакцию.'
  }
  if (reason.status === 429) {
    return detail?.startsWith('Достигнут')
      ? detail
      : 'Слишком много запросов. Подождите и попробуйте ещё раз.'
  }
  if (detail && /[А-Яа-я]/.test(detail)) return detail
  if (reason.status === 400) return 'Проверьте введённые данные и доступность настроек.'
  return reason.status >= 500 ? fallback : requestError(reason)
}

function saveProgress(patch: Partial<OnboardingProgress> = {}) {
  progress.value = { ...progress.value, ...patch }
  writeOnboardingProgress(id, props.email, progress.value)
}

function setStep(next: OnboardingStep) {
  step.value = next
  saveProgress({ step: next })
}

async function skip() {
  if (!(await leave())) return
  skipOnboarding(id, props.email)
  scenarioDirty.value = false
  await router.push('/app/organizations/' + id + '/settings')
}

function chooseTask(taskId: string) {
  saveProgress({ taskId })
}

function agentState(agent?: V1Agent) {
  if (!agent) return 'Не выбран'
  const parts: string[] = []
  if (agent.status === 'archived') parts.push('В архиве')
  else if (agent.published?.number) parts.push('Опубликована версия ' + agent.published.number)
  else parts.push('Черновик')
  if (agent.revision) parts.push('редакция ' + agent.revision)
  if (agent.hasUnpublishedChanges) parts.push('есть неопубликованные изменения')
  return parts.join(' · ')
}

function scenarioState(scenario?: V1Scenario) {
  if (!scenario) return 'Не выбран'
  const version = scenario.published?.number ?? scenario.version ?? 0
  const parts: string[] = []
  if (scenario.status === 'archived') parts.push('В архиве')
  else if (version > 0) parts.push('Опубликована версия ' + version)
  else parts.push('Черновик')
  if (scenario.revision) parts.push('редакция ' + scenario.revision)
  if (scenario.hasUnpublishedChanges) parts.push('есть неопубликованные изменения')
  return parts.join(' · ')
}

function updateExtraAgent(agent: V1Agent) {
  const index = extraAgents.value.findIndex((a) => a.id === agent.id)
  if (index >= 0) extraAgents.value[index] = agent
  else if (!props.agents.some((a) => a.id === agent.id)) extraAgents.value.push(agent)
}
function updateExtraScenario(scenario: V1Scenario) {
  const index = extraScenarios.value.findIndex((s) => s.id === scenario.id)
  if (index >= 0) extraScenarios.value[index] = scenario
  else if (!props.list.scenarios?.some((s) => s.id === scenario.id))
    extraScenarios.value.push(scenario)
}

async function loadAgentInto(agentId: string, remember: boolean) {
  agentLoading.value = true
  agentError.value = ''
  try {
    const { data } = await identity.agentServiceGetAgent(id, agentId, { cache: 'no-store' })
    if (!data.agent?.id) throw new Error()
    localAgent.value = data.agent
    agentCompatible.value = !!data.compatible
    updateExtraAgent(data.agent)
    if (remember)
      saveProgress({
        agentId: data.agent.id,
        testedAgentRevision: undefined,
        testedScenarioRevision: undefined,
      })
    return true
  } catch (reason) {
    if (remember && reason instanceof Response && [403, 404].includes(reason.status)) {
      localAgent.value = undefined
      saveProgress({ agentId: undefined, testedAgentRevision: undefined })
    }
    agentError.value = operationError(reason, 'Не удалось загрузить агента.')
    return false
  } finally {
    agentLoading.value = false
  }
}

async function selectAgent(value: string) {
  selectedAgentId.value = value
  agentError.value = ''
  if (!value || localAgent.value?.id === value) return
  localAgent.value = undefined
  saveProgress({ agentId: undefined, testedAgentRevision: undefined })
  await loadAgentInto(value, true)
}

function selectAgentEvent(event: Event) {
  void selectAgent((event.target as HTMLSelectElement).value)
}

function setAgentMode(mode: 'existing' | 'create') {
  agentMode.value = mode
  agentError.value = ''
  if (
    mode === 'existing' &&
    selectedAgentId.value &&
    localAgent.value?.id !== selectedAgentId.value
  )
    void selectAgent(selectedAgentId.value)
}

async function createAgentAndContinue() {
  agentError.value = ''
  const title = newAgentTitle.value.trim()
  if (!title) {
    agentError.value = 'Укажите название агента.'
    return
  }
  if (!newAgentSpeech.value.language) {
    agentError.value = 'Выберите доступный язык и голос агента.'
    return
  }
  creatingAgent.value = true
  try {
    const { data } = await identity.agentServiceCreateAgent(id, {
      title,
      name: newAgentName.value.trim(),
      description: newAgentDescription.value,
      speech: newAgentSpeech.value,
      behavior: newAgentBehavior.value,
    })
    if (!data.agent?.id) throw new Error()
    updateExtraAgent(data.agent)
    selectedAgentId.value = data.agent.id
    agentMode.value = 'existing'
    localAgent.value = undefined
    saveProgress({ agentId: data.agent.id, testedAgentRevision: undefined })
    if (!(await loadAgentInto(data.agent.id, false))) return
    if (!agentCompatible.value) {
      agentError.value =
        'Настройки голоса и моделей несовместимы. Исправьте их в карточке агента или выберите другого.'
      return
    }
    setStep('scenario')
  } catch (reason) {
    agentError.value = operationError(reason, 'Не удалось создать агента. Проверьте данные.')
  } finally {
    creatingAgent.value = false
  }
}

function applyScenario(scenario: V1Scenario) {
  applying = true
  try {
    localScenario.value = scenario
    scenarioTitle.value = scenario.title ?? ''
    scenarioFlow.value = scenario.mode === 'hybrid' ? 'hybrid' : 'scripted'
    scenarioTexts.value = {
      greeting: scenario.texts?.greeting ?? '',
      question: scenario.texts?.question ?? '',
      clarification: scenario.texts?.clarification ?? '',
      refusal: scenario.texts?.refusal ?? '',
      agreement: scenario.texts?.agreement ?? '',
      undecided: scenario.texts?.undecided ?? '',
    }
    scenarioResults.value = Object.fromEntries(
      endings.map((key) => [
        key,
        {
          code: scenario.results?.[key]?.code ?? '',
          name: scenario.results?.[key]?.name ?? '',
        },
      ]),
    ) as FullResults
    scenarioDirty.value = false
    scenarioConflict.value = false
    scenarioError.value = ''
    editVersion++
  } finally {
    applying = false
  }
}

async function loadScenarioInto(scenarioId: string, remember: boolean) {
  scenarioLoading.value = true
  scenarioError.value = ''
  try {
    const { data } = await identity.scenarioServiceGetScenario(id, scenarioId, {
      cache: 'no-store',
    })
    const scenario = data.scenario
    if (!scenario?.id) throw new Error()
    if (!scenario.formAvailable) {
      scenarioError.value =
        'Этот сценарий нельзя настроить в мастере без JSON. Выберите другой сценарий или создайте новый из шаблона.'
      localScenario.value = undefined
      if (remember) saveProgress({ scenarioId: undefined, testedScenarioRevision: undefined })
      return false
    }
    applyScenario(scenario)
    updateExtraScenario(scenario)
    if (remember)
      saveProgress({
        scenarioId: scenario.id,
        testedAgentRevision: undefined,
        testedScenarioRevision: undefined,
      })
    return true
  } catch (reason) {
    if (remember && reason instanceof Response && [403, 404].includes(reason.status)) {
      localScenario.value = undefined
      saveProgress({ scenarioId: undefined, testedScenarioRevision: undefined })
    }
    scenarioError.value = operationError(reason, 'Не удалось загрузить сценарий.')
    return false
  } finally {
    scenarioLoading.value = false
  }
}

async function selectScenario(value: string) {
  selectedScenarioId.value = value
  scenarioError.value = ''
  if (!value) return
  if (!(await loadScenarioInto(value, true))) selectedScenarioId.value = ''
}

function selectScenarioEvent(event: Event) {
  void selectScenario((event.target as HTMLSelectElement).value)
}

async function createScenarioFromTemplate() {
  scenarioError.value = ''
  const title = newScenarioTitle.value.trim()
  if (!title) {
    scenarioError.value = 'Укажите название сценария.'
    return
  }
  scenarioCreating.value = true
  try {
    const { data } = await identity.scenarioServiceCreateScenario(id, {
      templateId: 'order-confirmation',
      title,
    })
    const scenario = data.scenario
    if (!scenario?.id) throw new Error()
    if (!scenario.formAvailable) throw new Error()
    applyScenario(scenario)
    updateExtraScenario(scenario)
    saveProgress({
      scenarioId: scenario.id,
      testedAgentRevision: undefined,
      testedScenarioRevision: undefined,
    })
  } catch (reason) {
    scenarioError.value = operationError(reason, 'Не удалось создать сценарий из шаблона.')
  } finally {
    scenarioCreating.value = false
  }
}

function scheduleScenarioSave() {
  window.clearTimeout(saveTimer)
  if (scenarioConflict.value) return
  saveTimer = window.setTimeout(() => {
    void saveScenario()
  }, 900)
}

watch(
  [scenarioTitle, scenarioFlow, scenarioTexts, scenarioResults],
  () => {
    if (applying || !localScenario.value?.id) return
    editVersion++
    scenarioDirty.value = true
    if (!scenarioConflict.value) scenarioError.value = ''
    scheduleScenarioSave()
  },
  { deep: true, flush: 'sync' },
)

async function persistScenario(manual: boolean) {
  const scenario = localScenario.value
  if (!scenario?.id) return
  if (manual) window.clearTimeout(saveTimer)
  if (manual && !scenarioConflict.value) scenarioError.value = ''
  if (!scenarioTitle.value.trim()) {
    scenarioDirty.value = true
    scenarioError.value = 'Укажите название сценария.'
    return
  }
  if (!scenarioDirty.value) return
  if (scenarioConflict.value) return
  const sent = editVersion
  const expected = scenario.revision
  if (!expected) {
    scenarioError.value = 'Не удалось определить редакцию сценария. Загрузите его снова.'
    return
  }
  scenarioSaving.value = true
  try {
    const results = Object.fromEntries(
      endings
        .filter(
          (key) =>
            scenario.results?.[key] ||
            scenarioResults.value[key].code ||
            scenarioResults.value[key].name,
        )
        .map((key) => [
          key,
          { code: scenarioResults.value[key].code, name: scenarioResults.value[key].name },
        ]),
    )
    const { data } = await identity.scenarioServiceUpdateScenario(id, scenario.id, {
      title: scenarioTitle.value.trim(),
      mode: scenarioFlow.value,
      expectedRevision: expected,
      texts: { ...scenarioTexts.value },
      variables: scenario.variables,
      results,
    })
    if (!data.scenario?.revision) throw new Error()
    localScenario.value = data.scenario
    updateExtraScenario(data.scenario)
    scenarioError.value = ''
    if (sent === editVersion) scenarioDirty.value = false
  } catch (reason) {
    if (reason instanceof Response && reason.status === 409) {
      scenarioConflict.value = true
    }
    scenarioError.value = operationError(reason, 'Не удалось сохранить черновик сценария.')
  } finally {
    scenarioSaving.value = false
  }
}

function saveScenario(manual = false) {
  window.clearTimeout(saveTimer)
  if (scenarioSavePromise) return scenarioSavePromise
  scenarioSavePromise = persistScenario(manual).finally(() => {
    scenarioSavePromise = undefined
    if (scenarioDirty.value && !scenarioConflict.value && !scenarioError.value)
      scheduleScenarioSave()
  })
  return scenarioSavePromise
}

async function flushScenario() {
  window.clearTimeout(saveTimer)
  if (scenarioSavePromise) await scenarioSavePromise
  if (scenarioDirty.value && !scenarioConflict.value) await saveScenario(true)
}

async function leave() {
  await flushScenario()
  return (
    !scenarioDirty.value ||
    window.confirm('Изменения не сохранены. Уйти со страницы и потерять их?')
  )
}

async function backToAgent() {
  await flushScenario()
  if (!scenarioDirty.value) setStep('agent')
}

function warn(event: BeforeUnloadEvent) {
  if (scenarioDirty.value) event.preventDefault()
}

async function reloadScenario() {
  const scenarioId = localScenario.value?.id ?? progress.value.scenarioId
  if (!scenarioId) return
  if (step.value === 'publish') setStep('scenario')
  await loadScenarioInto(scenarioId, false)
}

async function resetScenarioChoice() {
  await flushScenario()
  if (scenarioDirty.value) return
  localScenario.value = undefined
  selectedScenarioId.value = ''
  scenarioDirty.value = false
  scenarioConflict.value = false
  scenarioError.value = ''
  saveProgress({ scenarioId: undefined, testedScenarioRevision: undefined })
}

async function ensureLink() {
  const agentId = localAgent.value?.id
  const scenarioId = localScenario.value?.id
  if (!agentId || !scenarioId) throw new Error('missing')
  await identity.scenarioServiceChangeScenarioLink(id, {
    agentId,
    scenarioId,
    action: 'connect',
  })
}

async function prepareTest() {
  launchBusy.value = true
  launchError.value = ''
  launchReady.value = false
  launchVariables.value = []
  try {
    if (scenarioDirty.value) await flushScenario()
    if (scenarioDirty.value || scenarioError.value || scenarioConflict.value) return
    const agentId = localAgent.value?.id
    const scenarioId = localScenario.value?.id
    if (!agentId || !scenarioId) {
      launchError.value = 'Сначала выберите агента и сценарий.'
      return
    }
    await ensureLink()
    const { data } = await identity.scenarioServiceCheckLaunch(id, {
      agentId,
      scenarioId,
      agentVersion: 0,
      scenarioVersion: 0,
      testOnly: true,
    })
    if (
      data.agentRevision !== localAgent.value?.revision ||
      data.scenarioRevision !== localScenario.value?.revision
    ) {
      saveProgress({ testedAgentRevision: undefined, testedScenarioRevision: undefined })
      launchError.value = 'Черновики изменились. Обновите страницу и проверьте новые редакции.'
      return
    }
    launchVariables.value = data.variables?.items ?? []
    launchReady.value = true
    testKey.value++
  } catch (reason) {
    if (reason instanceof Error && reason.message === 'missing') {
      launchError.value = 'Сначала выберите агента и сценарий.'
    } else {
      launchError.value = operationError(reason, 'Не удалось подготовить проверку диалога.')
    }
  } finally {
    launchBusy.value = false
  }
}

async function goToTest() {
  scenarioError.value = ''
  if (!localScenario.value?.id) return
  await flushScenario()
  if (scenarioDirty.value || scenarioError.value || scenarioConflict.value || scenarioSaving.value)
    return
  setStep('test')
  await prepareTest()
}

function markTested() {
  const agent = localAgent.value
  const scenario = localScenario.value
  if (!agent?.revision || !scenario?.revision) return
  saveProgress({
    testedAgentRevision: agent.revision,
    testedScenarioRevision: scenario.revision,
  })
}

async function backToTest() {
  setStep('test')
  await prepareTest()
}

function goToPublish() {
  if (!launchReady.value || !tested.value) return
  setStep('publish')
}

const diagnosticLabels = textLabels
function diagnostic(issue: V1ScenarioDiagnostic) {
  const step = issue.step ?? ''
  const label = Object.hasOwn(diagnosticLabels, step)
    ? diagnosticLabels[step as keyof V1ScenarioTexts]
    : step
  return [label, issue.field === 'revision' ? '' : issue.field, issue.message]
    .filter(Boolean)
    .join(' · ')
}

function onAgentPublished(agent: V1Agent) {
  localAgent.value = agent
  updateExtraAgent(agent)
  if (bothPublished.value) void finish()
}

function onScenarioPublished(scenario: V1Scenario) {
  updateExtraScenario(scenario)
  applyScenario(scenario)
  if (bothPublished.value) void finish()
}

async function reloadAgent() {
  if (!localAgent.value?.id) return
  setStep('agent')
  const agentId = localAgent.value.id
  localAgent.value = undefined
  await loadAgentInto(agentId, false)
}

async function finish() {
  if (finishing.value || !bothPublished.value || !localAgent.value?.id) return
  finishing.value = true
  finishingError.value = ''
  try {
    await ensureLink()
    const agentId = localAgent.value.id
    clearOnboardingProgress(id, props.email)
    await router.replace('/app/organizations/' + id + '/agents/' + agentId)
  } catch (reason) {
    finishingError.value = operationError(reason, 'Не удалось открыть карточку агента.')
  } finally {
    finishing.value = false
  }
}

function normalizeStep() {
  let next = step.value
  if (!progress.value.taskId) next = 'task'
  else if (!localAgent.value?.id) {
    if (next !== 'task') next = 'agent'
  } else if (!localScenario.value?.id) {
    if (stepOrder.indexOf(next) > stepOrder.indexOf('scenario')) next = 'scenario'
  } else if (next === 'publish' && !tested.value) next = 'test'
  if (next !== step.value) {
    step.value = next
    saveProgress({ step: next })
  }
}

async function restore() {
  if (progress.value.agentId && !props.agents.some((a) => a.id === progress.value.agentId)) {
    saveProgress({ agentId: undefined, testedAgentRevision: undefined })
  }
  if (
    progress.value.scenarioId &&
    !props.list.scenarios?.some((s) => s.id === progress.value.scenarioId)
  ) {
    saveProgress({ scenarioId: undefined, testedScenarioRevision: undefined })
  }
  await Promise.all([
    progress.value.agentId ? loadAgentInto(progress.value.agentId, false) : Promise.resolve(false),
    progress.value.scenarioId
      ? loadScenarioInto(progress.value.scenarioId, false)
      : Promise.resolve(false),
  ])
  selectedAgentId.value = progress.value.agentId ?? ''
  if (!knownAgents.value.length) agentMode.value = 'create'
  normalizeStep()
  loading.value = false
  if (step.value === 'test') await prepareTest()
}

onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
onMounted(() => {
  window.addEventListener('beforeunload', warn)
  void restore()
})
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', warn)
  window.clearTimeout(saveTimer)
})
</script>

<template>
  <p v-if="loading" role="status">Загружаем мастер…</p>
  <template v-else>
    <div class="eyebrow">Первый агент организации</div>
    <div class="row master-head">
      <h1>Мастер первого агента</h1>
      <UiButton :disabled="creatingAgent || scenarioCreating || finishing" @click="skip"
        >Пропустить мастер</UiButton
      >
    </div>
    <p>
      Необязательный мастер использует обычные операции кабинета. Черновики сохраняются в разделах
      «Агенты» и «Сценарии», поэтому настройку можно прервать и продолжить позже.
    </p>
    <section class="panel">
      <h2>Ход настройки</h2>
      <ol class="steps" aria-label="Шаги мастера">
        <li
          v-for="(item, index) in stepItems"
          :key="item.id"
          :class="{
            current: item.id === step,
            done: stepOrder.indexOf(item.id) < stepOrder.indexOf(step),
          }"
          :aria-current="item.id === step ? 'step' : undefined"
        >
          <span>{{ index + 1 }}</span>{{ item.label }}
        </li>
      </ol>
      <div class="summary">
        <div>
          <small>Задача</small>
          <strong>{{
            progress.taskId === 'order-confirmation' ? 'Подтверждение заказа' : 'Не выбрана'
          }}</strong>
        </div>
        <div>
          <small>Агент</small>
          <strong>{{ currentAgent?.title || 'Не выбран' }}</strong>
          <small v-if="currentAgent">{{ agentState(currentAgent) }}</small>
        </div>
        <div>
          <small>Сценарий</small>
          <strong>{{ currentScenario?.title || 'Не выбран' }}</strong>
          <small v-if="currentScenario">{{ scenarioState(currentScenario) }}</small>
        </div>
      </div>
      <p v-if="progress.taskId" class="saved">
        Прогресс мастера сохранён. Вернуться к нему можно в настройках организации.
      </p>
    </section>

    <section v-if="step === 'task'" class="panel">
      <h2>Выберите задачу</h2>
      <p>Начните с готового шаблона разговора. Его можно изменить без редактирования JSON.</p>
      <label class="choice">
        <input
          type="radio"
          name="task"
          value="order-confirmation"
          :checked="progress.taskId === 'order-confirmation'"
          @change="chooseTask('order-confirmation')"
        />
        <span>
          <strong>Подтверждение заказа</strong>
          <small
            >Агент уточняет, подтверждает ли абонент заказ, и фиксирует результат разговора.</small
          >
        </span>
      </label>
      <div class="actions">
        <UiButton primary :disabled="!progress.taskId" @click="setStep('agent')"
          >Далее к агенту</UiButton
        >
      </div>
    </section>

    <section v-else-if="step === 'agent'" class="panel">
      <h2>Агент</h2>
      <p>Выберите существующего агента или создайте нового с доступным голосом.</p>
      <div class="actions tabs">
        <UiButton
          :primary="agentMode === 'existing'"
          :disabled="!knownAgents.length || creatingAgent"
          @click="setAgentMode('existing')"
          >Выбрать существующего</UiButton
        >
        <UiButton
          :disabled="agentLoading"
          :primary="agentMode === 'create'"
          @click="setAgentMode('create')"
          >Создать нового</UiButton
        >
      </div>
      <template v-if="agentMode === 'existing'">
        <label v-if="knownAgents.length"
          >Агент
          <select
            :value="selectedAgentId"
            name="agent"
            :disabled="agentLoading || creatingAgent"
            @change="selectAgentEvent"
          >
            <option value="" disabled>Выберите агента</option>
            <option v-for="item in knownAgents" :key="item.id" :value="item.id">
              {{ item.title }} · {{ agentState(item) }}
            </option>
          </select>
        </label>
        <p v-else role="status">В организации пока нет агентов. Создайте первого.</p>
        <UiButton
          v-if="agentError && selectedAgentId && !agentLoading"
          @click="selectAgent(selectedAgentId)"
          >Повторить загрузку</UiButton
        >
        <p v-if="agentLoading" role="status">Загружаем агента…</p>
        <div v-if="localAgent" class="object-state">
          <strong>{{ localAgent.title }}</strong>
          <small>{{ agentState(localAgent) }}</small>
          <small v-if="!agentCompatible" role="alert"
            >Настройки голоса и моделей несовместимы. Исправьте их в карточке агента.</small
          >
        </div>
      </template>
      <template v-else>
        <label
          >Название в кабинете
          <input
            v-model="newAgentTitle"
            name="title"
            required
            pattern=".*\S.*"
            maxlength="256"
            autocomplete="off"
          />
        </label>
        <label
          >Имя агента в разговоре
          <input v-model="newAgentName" name="name" maxlength="256" autocomplete="off" />
        </label>
        <label
          >Описание
          <textarea
            v-model="newAgentDescription"
            name="description"
            rows="3"
            maxlength="4096"
          ></textarea>
        </label>
        <AgentSpeech v-model="newAgentSpeech" :org="id" :models="models" />
        <details>
          <summary>Поведение агента</summary>
          <AgentBehavior v-model="newAgentBehavior" />
        </details>
      </template>
      <p v-if="agentError" role="alert">{{ agentError }}</p>
      <div class="actions">
        <UiButton :disabled="creatingAgent" @click="setStep('task')">Назад</UiButton>
        <UiButton
          v-if="agentMode === 'existing'"
          primary
          :disabled="!localAgent || !agentCompatible || agentLoading || creatingAgent"
          @click="setStep('scenario')"
          >К сценарию</UiButton
        >
        <UiButton
          v-else
          primary
          :disabled="creatingAgent || !newAgentTitle.trim() || !newAgentSpeech.language"
          @click="createAgentAndContinue"
          >{{ creatingAgent ? 'Создаём…' : 'Создать и перейти к сценарию' }}</UiButton
        >
      </div>
    </section>

    <section v-else-if="step === 'scenario'" class="panel">
      <h2>Сценарий</h2>
      <p>
        Настройте шаблон «Подтверждение заказа»: реплики и результаты разговора. JSON не требуется.
      </p>
      <template v-if="!localScenario">
        <label v-if="knownScenarios.length"
          >Существующий сценарий
          <select
            :value="selectedScenarioId"
            :disabled="scenarioLoading || scenarioCreating"
            @change="selectScenarioEvent"
          >
            <option value="">Создать новый из шаблона</option>
            <option v-for="item in knownScenarios" :key="item.id" :value="item.id">
              {{ item.title }} · {{ scenarioState(item) }}
            </option>
          </select>
        </label>
        <label
          >Название нового сценария
          <input
            v-model="newScenarioTitle"
            name="title"
            required
            pattern=".*\S.*"
            maxlength="256"
            autocomplete="off"
          />
        </label>
        <small>Будет создан черновик из системного шаблона «Подтверждение заказа».</small>
        <p v-if="scenarioLoading" role="status">Загружаем сценарий…</p>
        <p v-if="scenarioError" role="alert">{{ scenarioError }}</p>
        <div class="actions">
          <UiButton :disabled="scenarioCreating || scenarioLoading" @click="setStep('agent')"
            >Назад</UiButton
          >
          <UiButton
            primary
            :disabled="scenarioCreating || scenarioLoading || !newScenarioTitle.trim()"
            @click="createScenarioFromTemplate"
            >{{ scenarioCreating ? 'Создаём…' : 'Создать черновик сценария' }}</UiButton
          >
        </div>
      </template>
      <template v-else>
        <div class="row scenario-head">
          <div>
            <strong>{{ localScenario.title }}</strong>
            <small>{{ scenarioState(localScenario) }}</small>
          </div>
          <UiButton :disabled="scenarioLoading || scenarioSaving" @click="resetScenarioChoice"
            >Выбрать другой</UiButton
          >
        </div>
        <label
          >Название в кабинете
          <input v-model="scenarioTitle" name="title" required pattern=".*\S.*" maxlength="256" />
        </label>
        <label
          >Режим сценария
          <select v-model="scenarioFlow" name="mode">
            <option value="scripted">Scripted</option>
            <option value="hybrid">Hybrid</option>
          </select>
        </label>
        <div class="texts">
          <label v-for="field in textFields" :key="field.key"
            >{{ field.label }}
            <textarea v-model="scenarioTexts[field.key]" :name="field.key" rows="2"></textarea>
          </label>
        </div>
        <h3>Результаты разговора</h3>
        <small>Согласие абонента не означает, что магазин подтвердил заказ.</small>
        <div class="results">
          <fieldset v-for="key in endings" :key="key">
            <legend>{{ textLabels[key] }}</legend>
            <label
              >Код результата
              <input v-model="scenarioResults[key].code" :name="key + '-code'" />
            </label>
            <label
              >Название результата
              <input v-model="scenarioResults[key].name" :name="key + '-name'" />
            </label>
          </fieldset>
        </div>
        <p v-if="scenarioError" role="alert">
          {{ scenarioError }}
          <UiButton v-if="scenarioConflict" @click="reloadScenario"
            >Загрузить актуальную редакцию</UiButton
          >
        </p>
        <p v-else-if="scenarioSaveText" role="status">{{ scenarioSaveText }}</p>
        <div class="actions">
          <UiButton :disabled="scenarioSaving || scenarioLoading" @click="backToAgent"
            >Назад</UiButton
          >
          <UiButton :disabled="scenarioSaving || scenarioLoading" @click="saveScenario(true)"
            >Сохранить черновик</UiButton
          >
          <UiButton
            primary
            :disabled="scenarioSaving || scenarioLoading || scenarioConflict"
            @click="goToTest"
            >К проверке диалога</UiButton
          >
        </div>
      </template>
    </section>

    <section v-else-if="step === 'test'" class="panel">
      <h2>Проверка диалога</h2>
      <p>
        Проверьте черновики агента и сценария в текстовом чате. Симуляция не звонит и не попадает в
        историю звонков.
      </p>
      <p v-if="launchBusy" role="status">Проверяем конфигурацию…</p>
      <p v-if="launchError" role="alert">
        {{ launchError }}
        <UiButton @click="prepareTest">Повторить</UiButton>
      </p>
      <template v-if="launchReady && localAgent?.id && localScenario?.id">
        <p role="status">
          Доступно для теста · Агент · черновик {{ localAgent.revision }}, сценарий · черновик
          {{ localScenario.revision }}
        </p>
        <SimulationChat
          :key="testKey"
          :org="id"
          :agent-id="localAgent.id"
          :scenario-id="localScenario.id"
          :agent-version="0"
          :scenario-version="0"
          :test-only="true"
          :synthetic-only="false"
          :debug-available="true"
          :variables="launchVariables"
          @completed="markTested"
        />
      </template>
      <p v-if="launchReady && tested" role="status">Диалог проверен. Можно публиковать версии.</p>
      <div class="actions">
        <UiButton :disabled="launchBusy" @click="setStep('scenario')">Назад</UiButton>
        <UiButton primary :disabled="!launchReady || !tested || launchBusy" @click="goToPublish"
          >К публикации</UiButton
        >
      </div>
    </section>

    <section v-else class="panel">
      <h2>Публикация</h2>
      <p>
        Проверьте сравнение с текущей версией и явно подтвердите публикацию каждого объекта.
        Повторная попытка не создаёт дубликат уже выпущенной версии.
      </p>
      <p v-if="partialPublished" role="status">
        Частичная публикация сохранена. Опубликуйте оставшийся объект: уже выпущенная версия
        сохранится без дубликата.
      </p>
      <div v-if="localAgent?.id" role="group" aria-label="Публикация агента">
        <h3>Агент «{{ localAgent.title }}»</h3>
        <small>{{ agentState(localAgent) }}</small>
        <AgentPublication
          :org="id"
          :agent="localAgent"
          :editable="true"
          :disabled="finishing"
          hide-history
          @published="onAgentPublished"
          @reload="reloadAgent"
        />
      </div>
      <div v-if="localScenario?.id" role="group" aria-label="Публикация сценария">
        <h3>Сценарий «{{ localScenario.title }}»</h3>
        <small>{{ scenarioState(localScenario) }}</small>
        <ScenarioPublication
          :org="id"
          :scenario="localScenario"
          :editable="true"
          :disabled="finishing"
          :describe="diagnostic"
          hide-history
          @published="onScenarioPublished"
          @reload="reloadScenario"
        />
      </div>
      <p v-if="bothPublished" role="status">Обе версии опубликованы.</p>
      <p v-if="finishing" role="status">Открываем карточку агента…</p>
      <p v-if="finishingError" role="alert">{{ finishingError }}</p>
      <div class="actions">
        <UiButton :disabled="finishing" @click="backToTest">Назад</UiButton>
        <UiButton primary :disabled="!bothPublished || finishing" @click="finish"
          >Открыть карточку агента</UiButton
        >
      </div>
    </section>
  </template>
</template>

<style scoped>
h1 {
  margin-bottom: 8px !important;
}
h3 {
  margin: 18px 0 8px;
}
label,
legend {
  font-size: 13px;
  font-weight: 600;
}
input:not([type='checkbox']):not([type='radio']),
select,
textarea {
  display: block;
  width: 100%;
  min-width: 0;
  resize: vertical;
  margin: 7px 0;
  padding: 11px 13px;
  font: inherit;
  font-size: 16px;
  font-weight: 400;
  color: inherit;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
}
fieldset {
  min-width: 0;
  margin: 0;
  padding: 14px;
  border: 1px solid #ffffff36;
  border-radius: 10px;
}
.steps {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  padding: 0;
  margin: 0 0 16px;
  list-style: none;
}
.steps li {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  color: #bec8d6;
  border: 1px solid #ffffff17;
  border-radius: 999px;
  font-size: 13px;
}
.steps li span {
  display: inline-grid;
  width: 22px;
  height: 22px;
  place-items: center;
  border-radius: 50%;
  background: #ffffff12;
  font-weight: 700;
}
.steps li.current {
  color: #101827;
  background: #a4f5c2;
  border-color: #a4f5c2;
  font-weight: 700;
}
.steps li.current span {
  background: #1018271a;
}
.steps li.done {
  border-color: #a4f5c266;
  color: #a4f5c2;
}
.summary {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(180px, 100%), 1fr));
  gap: 10px;
}
.summary > div,
.object-state {
  display: grid;
  gap: 4px;
  min-width: 0;
  padding: 10px 12px;
  border: 1px solid #ffffff17;
  border-radius: 10px;
  overflow-wrap: anywhere;
}
.choice {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px;
  border: 1px solid #ffffff36;
  border-radius: 10px;
  cursor: pointer;
}
.choice input {
  margin-top: 3px;
  accent-color: #a4f5c2;
}
.choice span {
  display: grid;
  gap: 4px;
}
.choice small {
  font-weight: 400;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}
.tabs {
  margin: 0 0 16px;
}
.texts,
.results {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
  gap: 14px;
  margin-block: 14px;
}
.scenario-head {
  padding-block: 4px;
}
.scenario-head > div {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.saved {
  margin-top: 12px;
}
[role='alert'] {
  color: #ffaca8;
}
[role='status'] {
  color: #a4f5c2;
}
@media (max-width: 600px) {
  .master-head {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
