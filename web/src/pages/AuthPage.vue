<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { identity, passwordRejected, requestError, sessionChanges } from '../api/identity'
import UiField from '../components/ui/UiField.vue'
import UiForm from '../components/ui/UiForm.vue'
import UiNotice from '../components/ui/UiNotice.vue'

const screens = {
  login: ['Вход в кабинет', 'Войти'],
  register: ['Регистрация', 'Зарегистрироваться'],
  resend: ['Новое письмо', 'Отправить ссылку'],
  verify: ['Подтверждение email', 'Подтвердить email'],
  forgot: ['Восстановление пароля', 'Отправить ссылку'],
  reset: ['Новый пароль', 'Сменить пароль'],
}
const { mode } = defineProps<{ mode: keyof typeof screens }>()
const router = useRouter()
const route = useRoute()
const name = ref('')
const email = ref('')
const password = ref('')
const repeat = ref('')
const busy = ref(false)
const error = ref('')
const sent = ref(false)
const token = ref('')
const message = ref(mode === 'login' ? history.state?.notice : '')
const newPassword = mode === 'register' || mode === 'reset'
const link = mode === 'verify' || mode === 'reset'
const mismatch = computed(() =>
  repeat.value && repeat.value !== password.value ? 'Пароли не совпадают.' : '',
)
const lengthError = computed(() => {
  const size = Array.from(password.value).length
  return newPassword && size && (size < 15 || size > 128) ? 'Введите от 15 до 128 символов.' : ''
})

if (link) {
  watch(
    () => route.hash,
    (hash) => {
      if (!hash) return
      token.value = new URLSearchParams(hash.slice(1)).get('token') ?? ''
      error.value = password.value = repeat.value = ''
      void router.replace({ path: route.path })
    },
    { immediate: true },
  )
}

const controller = new AbortController()
onUnmounted(() => controller.abort())
const params = { signal: controller.signal }

async function submit() {
  if (busy.value || mismatch.value || lengthError.value) return
  error.value = message.value = ''
  busy.value = true
  const address = { email: email.value.trim() }
  try {
    const action = sent.value && mode === 'register' ? 'resend' : mode
    switch (action) {
      case 'login':
        await identity.identityServiceLogin({ ...address, password: password.value }, params)
        sessionChanges.postMessage('login')
        await router.replace(history.state?.cabinetPath ?? '/app')
        return
      case 'verify':
        await identity.identityServiceVerifyEmail({ token: token.value }, params)
        await router.replace({
          path: '/login',
          state: { notice: 'Email подтверждён. Войдите в кабинет.' },
        })
        return
      case 'reset':
        await identity.identityServiceResetPassword(
          { token: token.value, newPassword: password.value },
          params,
        )
        sessionChanges.postMessage('reset')
        await router.replace({
          path: '/login',
          state: { notice: 'Пароль изменён. Войдите с новым паролем.' },
        })
        return
      case 'forgot':
        await identity.identityServiceRequestPasswordReset(address, params)
        break
      case 'register':
        await identity.identityServiceRegister(
          { ...address, name: name.value.trim(), password: password.value },
          params,
        )
        break
      case 'resend':
        await identity.identityServiceResendVerification(address, params)
        break
    }
    password.value = repeat.value = ''
    if (sent.value) message.value = 'Повторный запрос принят. Откройте последнее письмо.'
    sent.value = true
  } catch (reason) {
    if (params.signal.aborted) return
    if (reason instanceof Response && reason.status === 401) {
      error.value = 'Проверьте email и пароль. Для входа нужно подтвердить email.'
    } else if (reason instanceof Response && reason.status === 400) {
      if (passwordRejected(reason)) {
        error.value =
          'Выберите другой пароль. Распространённые пароли и пароли из утечек запрещены.'
      } else if (link) {
        token.value = ''
      } else {
        error.value = mode === 'register' ? 'Проверьте имя и email.' : 'Проверьте email.'
      }
    } else {
      error.value = requestError(reason)
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="auth">
    <div class="eyebrow"><span class="eyebrow-line"></span>ЛИЧНЫЙ КАБИНЕТ</div>
    <h1>{{ sent ? 'Проверьте почту' : screens[mode][0] }}</h1>
    <UiNotice v-if="message">{{ message }}</UiNotice>
    <template v-if="link && !token">
      <UiNotice error>Ссылка недействительна, устарела или уже использована.</UiNotice>
      <RouterLink :to="mode === 'verify' ? '/resend-verification' : '/forgot-password'"
        >Запросить новую ссылку</RouterLink
      >
    </template>
    <UiForm
      v-else
      :submit-label="sent ? 'Отправить ещё раз' : screens[mode][1]"
      :busy="busy"
      @submit="submit"
    >
      <template v-if="sent">
        <p v-if="mode === 'forgot'">
          Если учётная запись с адресом <strong>{{ email }}</strong> существует, на почту придёт
          ссылка для смены пароля. Она действует 30 минут.
        </p>
        <p v-else>
          Если адрес <strong>{{ email }}</strong> ещё не подтверждён, откройте ссылку из письма в
          течение 24 часов.
        </p>
      </template>
      <template v-else>
        <p v-if="mode === 'verify'">Подтвердите адрес из письма, чтобы войти в кабинет.</p>
        <p v-if="mode === 'forgot'">Укажите email, с которым вы регистрировались.</p>
        <p v-if="mode === 'resend'">Введите email для повторного подтверждения адреса.</p>
        <UiField
          v-if="mode === 'register'"
          v-model="name"
          label="Имя"
          name="name"
          autocomplete="name"
          required
          pattern=".*\S.*"
          :disabled="busy"
        />
        <UiField
          v-if="!link"
          v-model="email"
          label="Email"
          name="email"
          type="email"
          autocomplete="username"
          required
          :disabled="busy"
        />
        <UiField
          v-if="newPassword || mode === 'login'"
          v-model="password"
          :label="mode === 'reset' ? 'Новый пароль' : 'Пароль'"
          name="password"
          type="password"
          :autocomplete="newPassword ? 'new-password' : 'current-password'"
          required
          :disabled="busy"
          :error="lengthError"
        />
        <template v-if="newPassword">
          <small v-if="!lengthError">От 15 до 128 символов, можно использовать пробелы.</small>
          <UiField
            v-model="repeat"
            label="Повторите пароль"
            name="repeat"
            type="password"
            autocomplete="new-password"
            required
            :disabled="busy"
            :error="mismatch"
          />
        </template>
      </template>
      <UiNotice v-if="error" error>{{ error }}</UiNotice>
    </UiForm>
    <nav>
      <template v-if="mode === 'login'">
        <RouterLink to="/forgot-password">Забыли пароль?</RouterLink>
        <RouterLink to="/register">Регистрация</RouterLink>
        <RouterLink to="/resend-verification">Не пришло письмо подтверждения?</RouterLink>
      </template>
      <RouterLink v-else to="/login">Перейти ко входу</RouterLink>
    </nav>
  </section>
</template>

<style scoped>
.auth {
  display: grid;
  gap: 20px;
  width: min(100%, 460px);
  margin: clamp(24px, 7vh, 90px) auto;
  padding: clamp(18px, 4vw, 36px);
  border: 1px solid #ffffff17;
  border-radius: 16px;
  background: linear-gradient(140deg, #182335, #131e2d);
  overflow-wrap: anywhere;
  font-size: 14px;
}
h1 {
  margin: 0;
  font-size: clamp(24px, 4vw, 34px);
  line-height: 1.18;
  letter-spacing: -0.04em;
}
p,
small {
  margin: 0;
  line-height: 1.6;
  color: #bec8d6;
}
small {
  margin-top: -16px;
}
nav {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 16px;
  border-top: 1px solid #ffffff17;
  padding-top: 20px;
}
a {
  color: #a4f5c2;
  font-weight: 600;
}
a:hover {
  text-decoration: underline;
}
:deep(form button) {
  width: 100%;
}
</style>
