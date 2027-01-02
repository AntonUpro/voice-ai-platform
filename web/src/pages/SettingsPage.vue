<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { identity } from '../api/identity'
import type { V1Agent, V1ListScenariosResponse, V1OwnershipTransfer } from '../api/generated/Api'
import {
  canManage,
  roles,
  settings,
  type Organization,
  type Member,
  type Run,
} from '../components/cabinet/cabinet'
import {
  isOnboardingSkipped,
  readOnboardingProgress,
  skipOnboarding,
} from '../components/cabinet/onboarding'
import OrganizationForm from '../components/cabinet/OrganizationForm.vue'
import TestingUsage from '../components/cabinet/TestingUsage.vue'
import UiButton from '../components/ui/UiButton.vue'
import UiField from '../components/ui/UiField.vue'
import UiForm from '../components/ui/UiForm.vue'
import UiNotice from '../components/ui/UiNotice.vue'

const props = defineProps<{
  organization: Organization
  members: Member[]
  transfer?: Required<V1OwnershipTransfer>
  agents: V1Agent[]
  scenarios: V1ListScenariosResponse
  email: string
  run: Run
}>()
const route = useRoute()
const { id, role } = props.organization
const onboarding = ref(readOnboardingProgress(id, props.email))
const onboardingSkipped = ref(isOnboardingSkipped(id, props.email))
const empty = computed(
  () => !props.agents.some((a) => a.status !== 'archived') && !props.scenarios.scenarios?.length,
)
const wizardEnabled = computed(() => canManage(role) && !onboardingSkipped.value)
const progressAgent = computed(() => props.agents.find((a) => a.id === onboarding.value?.agentId))
const progressScenario = computed(() =>
  props.scenarios.scenarios?.find((s) => s.id === onboarding.value?.scenarioId),
)
function skip() {
  skipOnboarding(id, props.email)
  onboardingSkipped.value = true
}
const admins = computed(() => props.members.filter((m) => m.role === 'admin'))
const recipient = ref('')
const password = ref('')
const deleting = ref(false)
const confirmation = ref('')
const deletionPassword = ref('')
function propose() {
  const body = { recipientId: recipient.value, password: password.value }
  password.value = ''
  return props.run(
    () => identity.identityServiceProposeOwnershipTransfer(id, body),
    'Предложение отправлено',
  )
}
function remove() {
  if (confirmation.value !== props.organization.name) return
  const body = { name: confirmation.value, password: deletionPassword.value }
  deletionPassword.value = ''
  return props.run(
    () => identity.identityServiceRequestOrganizationDeletion(id, body),
    'Запрошено удаление',
    '/app/organizations',
  )
}
</script>
<template>
  <div class="eyebrow">Ваша роль · {{ roles[role] }}</div>
  <h1>Настройки организации</h1>
  <section v-if="wizardEnabled && onboarding" class="panel onboarding">
    <h2>Продолжить мастер первого агента</h2>
    <p>Черновики сохранены в обычных разделах. Можно вернуться к мастеру с того же места.</p>
    <small v-if="progressAgent">
      Агент «{{ progressAgent.title }}» ·
      {{
        progressAgent.published
          ? 'опубликована версия ' + progressAgent.published.number
          : 'черновик'
      }}
    </small>
    <small v-if="progressScenario">
      Сценарий «{{ progressScenario.title }}» ·
      {{
        progressScenario.version ? 'опубликована версия ' + progressScenario.version : 'черновик'
      }}
    </small>
    <div class="row">
      <RouterLink :to="'/app/organizations/' + id + '/onboarding'">Продолжить мастер</RouterLink>
      <UiButton @click="skip">Пропустить мастер</UiButton>
    </div>
  </section>
  <section v-else-if="wizardEnabled && empty" class="panel onboarding">
    <h2>Первый агент организации</h2>
    <p>
      Пройдите необязательный мастер: выберите задачу, создайте агента, настройте шаблон, проверьте
      диалог и опубликуйте версии. Все изменения сохраняются в обычных черновиках.
    </p>
    <div class="row">
      <RouterLink :to="'/app/organizations/' + id + '/onboarding'">Начать мастер</RouterLink>
      <UiButton @click="skip">Пропустить мастер</UiButton>
    </div>
  </section>
  <UiNotice v-if="route.params.transferId && route.params.transferId !== transfer?.id" error
    >Предложение по ссылке больше недоступно.
    <RouterLink :to="settings(id)">К текущим настройкам</RouterLink></UiNotice
  >
  <section class="panel">
    <OrganizationForm v-if="canManage(role)" :organization="organization" :run="run" />
    <template v-else
      ><h2>{{ organization.name }}</h2>
      Часовой пояс · {{ organization.timezone }}</template
    >
  </section>
  <TestingUsage v-if="role === 'owner'" :key="id" :org="id" />
  <section v-if="role === 'owner' || transfer" class="panel">
    <h2>Передача владения</h2>
    <template
      v-if="transfer && (!route.params.transferId || route.params.transferId === transfer.id)"
    >
      <p v-if="role === 'owner'">
        Получатель ·
        {{ admins.find((m) => m.userId === transfer?.recipientId)?.email }}
      </p>
      <p v-else>
        Вам предложено стать владельцем. После принятия прежний владелец станет администратором.
      </p>
      <small
        >Предложение действует до {{ new Date(transfer.expiresAt).toLocaleString('ru') }}</small
      >
      <div class="row">
        <UiButton
          v-if="role === 'owner'"
          @click="
            run(
              () => identity.identityServiceRevokeOwnershipTransfer(id, transfer!.id),
              'Предложение отозвано',
              settings(id),
            )
          "
          >Отозвать предложение</UiButton
        >
        <template v-else>
          <UiButton
            primary
            @click="
              run(
                () => identity.identityServiceAcceptOwnershipTransfer(id, transfer!.id),
                'Вы стали владельцем',
                settings(id),
              )
            "
            >Принять владение</UiButton
          >
          <UiButton
            @click="
              run(
                () => identity.identityServiceDeclineOwnershipTransfer(id, transfer!.id),
                'Предложение отклонено',
                settings(id),
              )
            "
            >Отказаться</UiButton
          >
        </template>
      </div>
    </template>
    <template v-if="role === 'owner'">
      <UiForm
        v-if="admins.length"
        class="compact-form"
        submit-label="Предложить передачу"
        @submit="propose"
      >
        <p>
          У администратора будет 24 часа на ответ. Новое предложение отменяет предыдущее. После
          принятия вы станете администратором.
        </p>
        <label
          >Администратор<select v-model="recipient" required>
            <option disabled value="">Выберите получателя</option>
            <option v-for="m in admins" :key="m.userId" :value="m.userId">
              {{ m.name }} · {{ m.email }}
            </option>
          </select></label
        >
        <UiField
          v-model="password"
          label="Ваш пароль"
          type="password"
          autocomplete="current-password"
          required
        />
      </UiForm>
      <p v-else>Для передачи владения сначала назначьте администратора в разделе «Сотрудники».</p>
    </template>
  </section>
  <section v-if="role === 'owner'" class="panel danger">
    <h2>Удаление организации</h2>
    <p>
      Сотрудники потеряют доступ, звонки и кампании будут заблокированы. В течение 30 дней вы
      сможете восстановить организацию в разделе «Мои организации».
    </p>
    <UiButton v-if="!deleting" @click="deleting = true">Удалить организацию</UiButton>
    <UiForm v-else submit-label="Подтвердить удаление" @submit="remove">
      <UiField
        v-model="confirmation"
        :label="'Введите название «' + organization.name + '»'"
        :error="confirmation && confirmation !== organization.name ? 'Название не совпадает' : ''"
        required
      />
      <UiField
        v-model="deletionPassword"
        label="Пароль для удаления"
        type="password"
        autocomplete="current-password"
        required
      />
      <template #actions
        ><UiButton
          @click="
            () => {
              deleting = false
              confirmation = deletionPassword = ''
            }
          "
          >Отмена</UiButton
        ></template
      >
    </UiForm>
  </section>
</template>
