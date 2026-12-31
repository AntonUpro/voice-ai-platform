<script setup lang="ts">
import { ref, watch } from 'vue'
import { identity } from '../../api/identity'
import UiButton from '../ui/UiButton.vue'
import type { V1AgentSpeech } from '../../api/generated/Api'

const props = defineProps<{
  org: string
  speech: V1AgentSpeech
  available: boolean
}>()
const player = ref<HTMLAudioElement>()
const loading = ref(false)
const failed = ref(false)
let request: AbortController | undefined
let url = ''
watch(
  () => [
    props.org,
    props.speech.tts,
    props.speech.voice,
    props.speech.speedPercent,
    props.speech.pitchSemitones,
    props.available,
  ],
  (_, __, cleanup) => {
    failed.value = false
    loading.value = false
    cleanup(() => {
      request?.abort()
      player.value?.pause()
      player.value?.removeAttribute('src')
      player.value?.load()
      URL.revokeObjectURL(url)
      url = ''
    })
  },
  { immediate: true },
)

async function play() {
  const audio = player.value
  const { tts, voice, speedPercent = 100, pitchSemitones = 0 } = props.speech
  if (!audio || !tts || !voice) return
  audio.pause()
  failed.value = false
  loading.value = true
  request = new AbortController()
  const { signal } = request
  try {
    const { data } = await identity.agentServiceGetVoiceSample(props.org, tts, voice, { signal })
    if (signal.aborted) return
    // The gateway encodes protobuf bytes as base64 in JSON.
    if (typeof data.wav !== 'string') throw new Error()
    const bytes = Uint8Array.from(atob(data.wav), (c) => c.charCodeAt(0))
    // Shift the PCM sample rate, then compensate duration with pitch-preserving playback.
    const header = new DataView(bytes.buffer)
    const pitch = 2 ** (pitchSemitones / 12)
    const rate = Math.round(header.getUint32(24, true) * pitch)
    header.setUint32(24, rate, true)
    header.setUint32(28, rate * 2, true)
    URL.revokeObjectURL(url)
    url = URL.createObjectURL(new Blob([bytes], { type: 'audio/wav' }))
    audio.src = url
    audio.preservesPitch = true
    audio.defaultPlaybackRate = audio.playbackRate = speedPercent / 100 / pitch
    await audio.play()
  } catch {
    if (!signal.aborted) failed.value = true
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
</script>

<template>
  <div v-if="available" class="sample">
    <UiButton :disabled="loading" @click="play">{{
      loading ? 'Загружаем…' : 'Прослушать образец'
    }}</UiButton>
    <audio ref="player" controls aria-label="Стандартный образец" />
    <small v-if="failed" role="alert">Не удалось воспроизвести образец. Попробуйте ещё раз.</small>
  </div>
  <small v-else>Для этого голоса нет стандартного образца.</small>
</template>

<style scoped>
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
