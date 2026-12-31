<script setup lang="ts">
import type { V1AgentBehavior } from '../../api/generated/Api'

defineProps<{ readonly?: boolean }>()
const behavior = defineModel<V1AgentBehavior>({ required: true })

// HTML maxlength counts UTF-16 units. Platform counts Unicode code points.
function validateContext(event: Event) {
  const input = event.currentTarget as HTMLTextAreaElement
  const invalid = Array.from(input.value).length > 4096 || input.value.includes('\0')
  input.setCustomValidity(invalid ? 'Введите до 4096 символов без нулевого байта.' : '')
}
</script>

<template>
  <fieldset :disabled="readonly">
    <legend>Поведение агента</legend>
    <label>
      <input v-model="behavior.allowInterruption" name="allowInterruption" type="checkbox" />
      Абонент может перебивать агента
    </label>
    <div class="limits">
      <label
        >Ожидание ответа, с
        <input
          v-model="behavior.responseTimeoutSeconds"
          name="responseTimeoutSeconds"
          type="number"
          min="1"
          max="60"
          required
        />
      </label>
      <label
        >Предел разговора, мин
        <input
          v-model="behavior.maxDurationMinutes"
          name="maxDurationMinutes"
          type="number"
          min="1"
          max="60"
          required
        />
      </label>
    </div>
    <small>Оба значения от 1 до 60. Агент начинает разговор без дополнительной паузы.</small>
    <label
      >Контекст классификации · до 4096 символов
      <textarea
        v-model="behavior.classificationContext"
        name="classificationContext"
        rows="4"
        @input="validateContext"
        aria-describedby="context-hint"
        placeholder="Например, ПВЗ означает пункт выдачи заказов."
      ></textarea>
    </label>
    <small id="context-hint"
      >Только в режиме Hybrid модель использует эти инструкции, чтобы понять ответ абонента. Она не
      переформулирует реплики. Переходы, число уточнений и действия задаёт сценарий.</small
    >
  </fieldset>
</template>

<style scoped>
fieldset {
  display: grid;
  gap: 12px;
  min-width: 0;
  padding: 0;
  margin: 0;
  border: 0;
}
legend {
  font-size: 18px;
  font-weight: 700;
  padding: 0;
  margin-bottom: 12px;
}
label {
  font-size: 14px;
  font-weight: 600;
}
.limits {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
  gap: 12px;
}
input[type='checkbox'] {
  accent-color: #a4f5c2;
}
input[type='number'],
textarea {
  display: block;
  width: 100%;
  margin-top: 7px;
  padding: 11px 13px;
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
  color: inherit;
  color-scheme: dark;
  font: inherit;
  font-size: 16px;
  resize: vertical;
}
</style>
