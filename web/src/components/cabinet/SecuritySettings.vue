<script setup lang="ts">
import { computed, ref } from 'vue'
import { identity } from '../../api/identity'
import type { V1UserSession } from '../../api/generated/Api'
import { ownershipRestriction, type Run } from './cabinet'
import UiButton from '../ui/UiButton.vue'
import UiConfirm from '../ui/UiConfirm.vue'
import UiField from '../ui/UiField.vue'
import UiForm from '../ui/UiForm.vue'

const props = defineProps<{
  sessions: V1UserSession[]
  owner: boolean
  run: Run
}>()
const currentPassword = ref('')
const newPassword = ref('')
const repeat = ref('')
const deletionPassword = ref('')
const confirming = ref(false)
const lengthError = computed(() => {
  const size = Array.from(newPassword.value).length
  return size && (size < 15 || size > 128) ? 'Введите от 15 до 128 символов.' : ''
})
const mismatch = computed(() =>
  repeat.value && repeat.value !== newPassword.value ? 'Пароли не совпадают.' : '',
)

function changePassword() {
  if (lengthError.value || mismatch.value) return
  const body = {
    currentPassword: currentPassword.value,
    newPassword: newPassword.value,
  }
  currentPassword.value = newPassword.value = repeat.value = ''
  return props.run(() => identity.identityServiceChangePassword(body), 'Пароль изменён')
}

function cancelDeletion() {
  confirming.value = false
  deletionPassword.value = ''
}

function deleteAccount() {
  const password = deletionPassword.value
  cancelDeletion()
  return props.run(() => identity.identityServiceDeleteAccount({ password }), '', '/login')
}
</script>

<template>
  <UiForm class="panel compact-form" submit-label="Изменить пароль" @submit="changePassword">
    <h2>Смена пароля</h2>
    <UiField
      v-model="currentPassword"
      label="Текущий пароль"
      name="currentPassword"
      type="password"
      autocomplete="current-password"
      required
    />
    <UiField
      v-model="newPassword"
      label="Новый пароль (15–128 символов)"
      name="newPassword"
      type="password"
      autocomplete="new-password"
      :error="lengthError"
      required
    />
    <UiField
      v-model="repeat"
      label="Повторите новый пароль"
      name="repeat"
      type="password"
      autocomplete="new-password"
      :error="mismatch"
      required
    />
  </UiForm>
  <section class="panel">
    <h2>Активные сессии</h2>
    <p v-if="!sessions.length">Нет активных сессий</p>
    <div v-for="session in sessions" :key="session.id" class="row">
      <div>
        <strong>{{ session.device }} · {{ session.browser }}</strong>
        <span v-if="session.current"> · Текущая сессия</span>
        <small v-if="session.lastActiveAt"
          >Последняя активность · {{ new Date(session.lastActiveAt).toLocaleString('ru') }}</small
        >
      </div>
      <UiButton
        v-if="session.id"
        @click="
          run(
            () => identity.identityServiceRevokeSession(session.id!),
            'Сессия завершена',
            session.current ? '/login' : undefined,
          )
        "
        >Завершить сессию</UiButton
      >
    </div>
    <UiButton @click="run(() => identity.identityServiceLogoutAll(), '', '/login')"
      >Выйти на всех устройствах</UiButton
    >
  </section>
  <section class="panel danger">
    <h2>Удаление учётной записи</h2>
    <p>
      Вы выйдете на всех устройствах и потеряете членство во всех организациях. История действий
      сохранится без указания автора. Повторная регистрация не вернёт доступ.
    </p>
    <template v-if="owner">
      <p>{{ ownershipRestriction }}</p>
      <RouterLink to="/app/organizations">Мои организации</RouterLink>
    </template>
    <UiForm v-else submit-label="Удалить учётную запись" @submit="confirming = true">
      <UiField
        v-model="deletionPassword"
        label="Пароль для удаления"
        name="deletionPassword"
        type="password"
        autocomplete="current-password"
        required
      />
      <UiConfirm
        v-if="confirming"
        title="Удалить учётную запись?"
        confirm-label="Удалить"
        @cancel="cancelDeletion"
        @confirm="deleteAccount"
      >
        Отменить удаление и восстановить членства будет невозможно.
      </UiConfirm>
    </UiForm>
  </section>
</template>

<style scoped>
span {
  color: #a4f5c2;
}
</style>
