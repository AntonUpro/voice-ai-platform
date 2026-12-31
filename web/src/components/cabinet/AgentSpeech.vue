<script setup lang="ts">
import { computed } from 'vue'
import type { V1AgentModel, V1AgentSpeech } from '../../api/generated/Api'
import UiButton from '../ui/UiButton.vue'
import VoiceSample from './VoiceSample.vue'

const props = defineProps<{
  org: string
  models: V1AgentModel[]
  readonly?: boolean
  samplesOnly?: boolean
}>()
const speech = defineModel<V1AgentSpeech>({ required: true })
const kinds = ['asr', 'tts', 'llm'] as const
type Kind = (typeof kinds)[number]
const labels = {
  asr: 'Распознавание · ASR',
  tts: 'Синтез · TTS',
  llm: 'Понимание · LLM',
}
const languages = computed(() => [
  ...new Set(props.models.filter((m) => m.kind === 'tts').map((m) => m.language)),
])
function options(kind: Kind, language = speech.value.language) {
  return props.models.filter((m) => m.kind === kind && m.language === language)
}
function selectable(model: V1AgentModel) {
  return !model.unavailableReason && (model.kind !== 'tts' || !!model.voices?.length)
}
function first(kind: Kind, language: string) {
  return options(kind, language).find(selectable)
}
function compatible(language?: string) {
  return (
    language &&
    (props.samplesOnly ? !!first('tts', language) : kinds.every((k) => first(k, language)))
  )
}
function chooseLanguage(language: string) {
  const tts = first('tts', language)
  speech.value = {
    language,
    asr: first('asr', language)?.id,
    llm: first('llm', language)?.id,
    tts: tts?.id,
    voice: tts?.voices?.[0]?.id,
  }
}
if (!speech.value.language && !props.readonly) {
  const language = languages.value.find(compatible)
  if (language) chooseLanguage(language)
}
const voices = computed(() =>
  options('tts').flatMap(
    (m) => m.voices?.map((v) => ({ ...v, model: m, key: m.id + '/' + v.id })) ?? [],
  ),
)
const selected = computed(() =>
  voices.value.find((v) => v.model.id === speech.value.tts && v.id === speech.value.voice),
)
const tts = computed(() => selected.value?.model)
function chooseVoice(key: string) {
  const voice = voices.value.find((v) => v.key === key)
  if (!voice) return
  if (voice.model.id !== speech.value.tts) {
    speech.value.speedPercent = undefined
    speech.value.pitchSemitones = undefined
  }
  speech.value.tts = voice.model.id
  speech.value.voice = voice.id
}
function changeModel(kind: Kind, id: string) {
  if (kind === 'tts') {
    const first = voices.value.find((v) => v.model.id === id)
    if (first) chooseVoice(first.key)
  } else speech.value[kind] = id
}
function value(event: Event) {
  return (event.target as HTMLSelectElement).value
}
const unavailable = computed(() =>
  kinds.filter((k) => !options(k).some((m) => m.id === speech.value[k] && selectable(m))),
)
const parameters = ['speedPercent', 'pitchSemitones'] as const
const unsupported = computed(() =>
  parameters.filter((key) => tts.value && !tts.value[key] && speech.value[key] != null),
)
function resetUnsupported() {
  for (const key of unsupported.value) delete speech.value[key]
}
</script>

<template>
  <section class="speech">
    <h2>{{ samplesOnly ? 'Образцы голосов' : 'Голос и модели' }}</h2>
    <template v-if="speech.language">
      <div class="options">
        <label
          >Язык<select
            name="language"
            :disabled="readonly"
            :value="speech.language"
            @change="chooseLanguage(value($event))"
          >
            <option
              v-for="lang in languages"
              :key="lang"
              :value="lang"
              :disabled="!compatible(lang)"
            >
              {{ lang === 'ru' ? 'Русский' : lang }}
            </option>
          </select></label
        >
        <label
          >Голос<select
            name="voice"
            :disabled="readonly"
            :value="selected?.key ?? ''"
            @change="chooseVoice(value($event))"
          >
            <option v-if="!selected" disabled value="">{{ speech.voice }} · недоступен</option>
            <option
              v-for="voice in voices"
              :key="voice.key"
              :value="voice.key"
              :disabled="!selectable(voice.model)"
            >
              {{ voice.name }} · {{ voice.model.id
              }}{{ voice.model.unavailableReason ? ' · ' + voice.model.unavailableReason : '' }}
            </option>
          </select></label
        >
      </div>
      <template v-if="!samplesOnly">
        <details>
          <summary>Расширенные настройки</summary>
          <div class="options">
            <label v-for="kind in kinds" :key="kind"
              >{{ labels[kind] }}
              <select
                :name="kind"
                :value="speech[kind]"
                :disabled="readonly"
                @change="changeModel(kind, value($event))"
              >
                <option
                  v-if="!options(kind).some((m) => m.id === speech[kind])"
                  :value="speech[kind]"
                  disabled
                >
                  {{ speech[kind] }} · недоступна
                </option>
                <option
                  v-for="m in options(kind)"
                  :key="m.id"
                  :value="m.id"
                  :disabled="!selectable(m)"
                >
                  {{ m.id }}{{ m.unavailableReason ? ' · ' + m.unavailableReason : '' }}
                </option>
              </select>
            </label>
          </div>
        </details>
        <small v-for="kind in unavailable" :key="kind" role="alert"
          >{{ labels[kind] }} · {{ speech[kind] }} —
          {{
            options(kind).find((m) => m.id === speech[kind])?.unavailableReason ||
            'Модель недоступна. Проверьте расширенные настройки.'
          }}</small
        >
        <div v-if="unsupported.length">
          <p role="alert">Модель больше не поддерживает часть сохранённых параметров голоса.</p>
          <UiButton v-if="!readonly" @click="resetUnsupported"
            >Сбросить неподдерживаемые параметры</UiButton
          >
        </div>
        <div v-if="tts?.speedPercent || tts?.pitchSemitones" class="options">
          <label v-if="tts?.speedPercent"
            >Скорость, %
            <input
              name="speedPercent"
              type="number"
              :disabled="readonly"
              :min="tts.speedPercent.min"
              :max="tts.speedPercent.max"
              :value="speech.speedPercent ?? 100"
              required
              @input="speech.speedPercent = Number(value($event))"
            />
          </label>
          <label v-if="tts?.pitchSemitones"
            >Высота, полутоны
            <input
              name="pitchSemitones"
              type="number"
              :disabled="readonly"
              :min="tts.pitchSemitones.min"
              :max="tts.pitchSemitones.max"
              :value="speech.pitchSemitones ?? 0"
              required
              @input="speech.pitchSemitones = Number(value($event))"
            />
          </label>
        </div>
      </template>
      <VoiceSample
        :org="org"
        :speech="speech"
        :available="!!selected?.hasSample"
        :preview="!samplesOnly && !!selected && !tts?.unavailableReason && !unsupported.length"
      />
    </template>
    <small v-else-if="!readonly && models.some((m) => m.unavailableReason)">
      {{
        models
          .filter((m) => m.unavailableReason)
          .map((m) => m.id + ' — ' + m.unavailableReason)
          .join('. ')
      }}
    </small>
    <small v-else>{{
      readonly ? 'Голос ещё не выбран.' : 'Нет доступного набора моделей для выбора голоса.'
    }}</small>
  </section>
</template>

<style scoped>
.speech {
  display: grid;
  gap: 16px;
  min-width: 0;
}
h2 {
  margin: 0;
  font-size: 18px;
}
.options {
  display: grid;
  gap: 12px;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
}
label,
summary {
  font-size: 14px;
  font-weight: 600;
}
summary {
  cursor: pointer;
}
details[open] summary {
  margin-bottom: 12px;
}
input,
select {
  width: 100%;
  margin-top: 7px;
  display: block;
  min-width: 0;
}
input {
  background: #101827;
  border: 1px solid #ffffff36;
  border-radius: 8px;
  color: inherit;
  font: inherit;
  padding: 12px;
  color-scheme: dark;
}
</style>
