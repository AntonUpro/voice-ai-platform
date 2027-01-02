<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { identity, requestError } from '../../api/identity'
import type { V1TestingLimits, V1TestingUsage } from '../../api/generated/Api'
import UiForm from '../ui/UiForm.vue'
import UiButton from '../ui/UiButton.vue'
import UiNotice from '../ui/UiNotice.vue'

const props = defineProps<{ org: string }>()
const limits = ref<V1TestingLimits>()
const usage = ref<V1TestingUsage[]>([])
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const fields = {
  agents: 'Агенты',
  scenarios: 'Сценарии',
  simulations: 'Одновременные проверки',
}
const budgets = {
  characters: 'Символы синтеза',
  tokens: 'Токены языковых моделей',
}

async function refresh(save = false) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  saved.value = false
  try {
    if (save && limits.value) {
      const { characters, tokens } = limits.value
      await identity.agentServiceUpdateTestingLimits(props.org, {
        limits: {
          ...limits.value,
          characters: characters || undefined,
          tokens: tokens || undefined,
        },
      })
      saved.value = true
    }
    const { data } = await identity.agentServiceGetTestingUsage(props.org)
    limits.value = data.limits
    usage.value = data.usage ?? []
  } catch (e) {
    error.value =
      e instanceof Response && e.status === 400
        ? 'Проверьте лимиты. Допустимы целые неотрицательные числа.'
        : requestError(e)
  } finally {
    busy.value = false
  }
}
onMounted(() => refresh())
</script>

<template>
  <section class="panel">
    <h2>Лимиты и расход на тестирование</h2>
    <UiNotice v-if="error" error>{{ error }}</UiNotice>
    <UiButton v-if="!limits" :disabled="busy" @click="refresh()">Обновить данные</UiButton>
    <template v-else>
      <p>За всё время, без звонков и незавершённых запросов</p>
      <ul v-if="usage.length">
        <li v-for="row in usage" :key="JSON.stringify([row.purpose, row.model, row.unit])">
          <strong>{{
            row.purpose === 'voice_preview'
              ? 'Прослушивание · TTS'
              : row.purpose === 'text_simulation'
                ? 'Текстовая проверка · LLM'
                : row.purpose
          }}</strong>
          · {{ row.model }} · {{ row.quantity }}
          {{ row.unit === 'character' ? 'симв.' : row.unit === 'token' ? 'ток.' : row.unit }}
          ·
          {{ row.costRub == null ? 'Стоимость неизвестна' : row.costRub + ' ₽' }}
        </li>
      </ul>
      <p v-else>Модели ещё не использовались.</p>
      <UiForm
        submit-label="Сохранить лимиты"
        :busy="busy"
        @submit="refresh(true)"
        @input="saved = false"
      >
        <small>Архив входит в лимит. Число публикаций не ограничено.</small>
        <div class="fields">
          <label v-for="(label, key) in fields" :key="key"
            >{{ label }}
            <input
              v-model.number="limits[key]"
              type="number"
              min="0"
              max="2147483647"
              required
              :disabled="busy"
            />
          </label>
        </div>
        <small
          >Пустое поле снимает ограничение. Ноль запрещает новые обращения к модели. Последний ответ
          может превысить остаток токенов.</small
        >
        <div class="fields">
          <label v-for="(label, key) in budgets" :key="key"
            >{{ label }}
            <input
              v-model="limits[key]"
              inputmode="numeric"
              pattern="[0-9]+"
              maxlength="19"
              placeholder="Без лимита"
              :disabled="busy"
            />
          </label>
        </div>
        <template #actions
          ><UiButton :disabled="busy" @click="refresh()">Обновить данные</UiButton></template
        >
      </UiForm>
      <p v-if="saved" role="status">Лимиты сохранены</p>
    </template>
  </section>
</template>

<style scoped>
.fields {
  display: grid;
  gap: 12px;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr));
  align-items: end;
}
li {
  overflow-wrap: anywhere;
  margin-bottom: 8px;
}
</style>
