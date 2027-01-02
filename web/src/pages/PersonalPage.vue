<script setup lang="ts">
import { ref } from 'vue'
import { useRoute } from 'vue-router'
import { identity, invitationLink } from '../api/identity'
import {
  roles,
  settings,
  type Cabinet,
  type Organization,
  type Invitation,
  type Run,
} from '../components/cabinet/cabinet'
import SecuritySettings from '../components/cabinet/SecuritySettings.vue'
import OrganizationForm from '../components/cabinet/OrganizationForm.vue'
import UiButton from '../components/ui/UiButton.vue'
import UiConfirm from '../components/ui/UiConfirm.vue'
import UiField from '../components/ui/UiField.vue'
import UiForm from '../components/ui/UiForm.vue'
import UiNotice from '../components/ui/UiNotice.vue'

const props = defineProps<{ data: Cabinet; run: Run }>()
const route = useRoute()
const name = ref(props.data.profile.name)
const leaving = ref<Organization>()
function accept(invite: Invitation) {
  const id = invite.organizationId
  const body =
    invitationLink.id === id ? { token: invitationLink.token } : { invitationId: invite.id }
  invitationLink.id = invitationLink.token = ''
  return props.run(
    () => identity.identityServiceAcceptInvitation(id, body),
    'Приглашение принято',
    settings(id),
  )
}
function leave(org: Organization) {
  leaving.value = undefined
  return props.run(
    () => identity.identityServiceLeaveOrganization(org.id),
    'Вы вышли из организации',
  )
}
</script>
<template>
  <template v-if="route.name === 'profile'">
    <h1>Профиль</h1>
    <UiForm
      class="panel compact-form"
      submit-label="Сохранить имя"
      @submit="
        run(() => identity.identityServiceUpdateProfile({ name: name.trim() }), 'Имя сохранено')
      "
    >
      <p>Email · {{ data.profile.email }}</p>
      <UiField
        v-model="name"
        name="name"
        label="Имя"
        autocomplete="name"
        required
        pattern=".*\S.*"
      />
    </UiForm>
    <SecuritySettings
      :sessions="data.sessions"
      :owner="data.organizations.some((o) => o.role === 'owner')"
      :run="run"
    />
  </template>
  <template v-else>
    <h1>Мои организации</h1>
    <UiNotice
      v-if="
        invitationLink.id && !data.invitations.some((i) => i.organizationId === invitationLink.id)
      "
      error
      >Приглашение недоступно. Проверьте срок ссылки и email учётной записи.</UiNotice
    >
    <section v-if="data.invitations.length" class="panel">
      <h2>Входящие приглашения</h2>
      <div v-for="invite in data.invitations" :key="invite.id" class="row">
        <div>
          <strong>{{ invite.organizationName }}</strong> ·
          {{ roles[invite.role] }}
          <small>{{ invite.organizationId }}</small>
          <small>До {{ new Date(invite.expiresAt).toLocaleString('ru') }}</small>
        </div>
        <UiButton primary @click="accept(invite)">Принять приглашение</UiButton>
      </div>
    </section>
    <section v-if="data.organizations.length" class="panel">
      <h2>Организации</h2>
      <div v-for="org in data.organizations" :key="org.id" class="row">
        <div>
          <RouterLink v-if="org.status === 'active'" :to="settings(org.id)">{{
            org.name
          }}</RouterLink>
          <strong v-else>{{ org.name }}</strong> · {{ roles[org.role] }}
          <small>{{ org.id }}</small>
        </div>
        <template v-if="org.status === 'pending_deletion' && org.role === 'owner'">
          <small
            >Ожидает удаления. Восстановление доступно в течение 30 дней с момента запроса.</small
          >
          <UiButton
            @click="
              run(
                () => identity.identityServiceRestoreOrganization(org.id),
                'Организация восстановлена',
                settings(org.id),
              )
            "
            >Восстановить</UiButton
          >
        </template>
        <UiButton v-else-if="org.role !== 'owner'" @click="leaving = org"
          >Выйти из организации</UiButton
        >
      </div>
    </section>
    <section class="panel">
      <h2>Новая организация</h2>
      <OrganizationForm :run="run" />
    </section>
    <UiConfirm
      v-if="leaving"
      title="Выйти из организации?"
      confirm-label="Выйти"
      @cancel="leaving = undefined"
      @confirm="leave(leaving)"
    >
      {{ leaving.name }} · {{ leaving.id }}. Для возвращения понадобится новое приглашение.
    </UiConfirm>
  </template>
</template>
