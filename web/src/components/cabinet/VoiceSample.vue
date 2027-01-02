<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { identity } from '../../api/identity'
import UiButton from '../ui/UiButton.vue'
import type { V1AgentSpeech } from '../../api/generated/Api'

const props = defineProps<{
  org: string
  speech: V1AgentSpeech
  available: boolean
  preview: boolean
}>()
const player = ref<HTMLAudioElement>()
const loading = ref(false)
const text = ref('')
const invalid = computed(() => Array.from(text.value.trim()).length > 200 || text.value.includes('\0'))
const custom = ref(false)
const error = ref('')
let request: AbortController | undefined
let url = ''
function clearAudio() {
  request?.abort()
  player.value?.pause()
  player.value?.removeAttribute('src')
  player.value?.load()
  URL.revokeObjectURL(url)
  url = ''
  error.value = ''
  loading.value = false
}
watch(
  () => [
    props.org,
    props.speech.language,
    props.speech.tts,
    props.speech.voice,
    props.speech.speedPercent,
    props.speech.pitchSemitones,
    props.available,
    props.preview,
    text.value,
  ],
  (_, __, cleanup) => cleanup(clearAudio),
  { immediate: true },
)

function previewError(e: unknown) {
  if (e instanceof Response) {
    if (e.status === 429) return 'Лимит тестирования организации исчерпан.'
    if (e.status === 403) return 'Нет права на синтез собственного текста.'
    if (e.status === 400) return 'Проверьте текст, голос и параметры синтеза.'
    if (e.status === 503) return 'Синтез выбранным голосом недоступен. Попробуйте позже.'
  }
  return 'Не удалось воспроизвести текст. Попробуйте ещё раз.'
}

async function play(ownText: boolean) {
  const audio = player.value
  const { tts, voice, speedPercent = 100, pitchSemitones = 0 } = props.speech
  if (!audio || !tts || !voice) return
  clearAudio()
  custom.value = ownText
  loading.value = true
  request = new AbortController()
  const { signal } = request
  try {
    const { data } = ownText
      ? await identity.agentServicePreviewVoice(
          props.org,
          { speech: props.speech, text: text.value, requestId: crypto.randomUUID() },
          { signal },
        )
      : await identity.agentServiceGetVoiceSample(props.org, tts, voice, {
          signal,
        })
    if (signal.aborted) return
    // The gateway encodes protobuf bytes as base64 in JSON.
    if (typeof data.wav !== 'string') throw new Error()
    const bytes = Uint8Array.from(atob(data.wav), (c) => c.charCodeAt(0))
    // Shift the PCM sample rate, then compensate duration with pitch-preserving playback.
    let playbackRate = 1
    if (!ownText) {
      const header = new DataView(bytes.buffer)
      const pitch = 2 ** (pitchSemitones / 12)
      const rate = Math.round(header.getUint32(24, true) * pitch)
      header.setUint32(24, rate, true)
      header.setUint32(28, rate * 2, true)
      playbackRate = speedPercent / 100 / pitch
    }
    url = URL.createObjectURL(new Blob([bytes], { type: 'audio/wav' }))
    audio.src = url
    audio.preservesPitch = true
    audio.defaultPlaybackRate = audio.playbackRate = playbackRate
    await audio.play()
  } catch (e) {
    if (!signal.aborted) {
      clearAudio()
      error.value = ownText
        ? previewError(e)
        : 'Не удалось воспроизвести образец. Попробуйте ещё раз.'
    }
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
</script>

<template>
  <div class="sample">
    <UiButton v-if="available" :disabled="loading" @click="play(false)"
      >Прослушать образец</UiButton
    >
    <small v-else>Для этого голоса нет стандартного образца.</small>
    <template v-if="preview">
      <label
        >Свой текст для проверки голоса
        <textarea
          name="previewText"
          v-model="text"
          rows="2"
          placeholder="Введите фразу до 200 символов"
        />
      </label>
      <small v-if="invalid" role="alert">Введите до 200 символов без нулевого байта.</small>
      <UiButton :disabled="loading || invalid || !text.trim()" @click="play(true)"
        >Прослушать свой текст</UiButton
      >
    </template>
    <small v-if="loading" role="status">{{ custom ? 'Синтезируем…' : 'Загружаем…' }}</small>
    <audio ref="player" controls :aria-label="custom ? 'Свой текст' : 'Стандартный образец'" />
    <small v-if="error" role="alert">{{ error }}</small>
  </div>
</template>

<style scoped>
label {
  width: 100%;
  font-size: 14px;
  font-weight: 600;
}
textarea {
  display: block;
  width: 100%;
  margin-top: 7px;
  background: #101827;
  color: inherit;
  border: 1px solid #ffffff36;
  border-radius: 8px;
  padding: 12px;
  font: inherit;
  resize: vertical;
}
.sample {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}
audio {
  max-width: 100%;
  height: 40px;
}
</style>
