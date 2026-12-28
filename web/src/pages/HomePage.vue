<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Api } from '../api/generated/Api'

type PingResponse = {
  status: string
  service: string
}

const apiStatus = ref<'loading' | 'ready' | 'unavailable'>('loading')
const serviceName = ref('')
const api = new Api()

onMounted(async () => {
  try {
    const response = await api.api.systemServicePing()
    const result = response.data as PingResponse
    apiStatus.value = result.status === 'ok' ? 'ready' : 'unavailable'
    serviceName.value = result.service
  } catch {
    apiStatus.value = 'unavailable'
  }
})
</script>

<template>
  <section class="hero">
    <div class="eyebrow"><span class="eyebrow-line"></span> PROJECT FOUNDATION</div>
    <h1>Голосовые сценарии<br /><span>начинаются здесь.</span></h1>
    <p class="hero-copy">
      Базовый каркас платформы готов к развитию: Go-сервисы, PostgreSQL, protobuf-контракты и
      REST API.
    </p>
    <div class="status-card" :class="`status-${apiStatus}`">
      <span class="status-dot"></span>
      <span v-if="apiStatus === 'loading'">Проверяем API…</span>
      <span v-else-if="apiStatus === 'ready'">API работает · {{ serviceName }}</span>
      <span v-else>API пока недоступен</span>
    </div>
  </section>

  <section class="capabilities" aria-label="Компоненты проекта">
    <article class="capability-card">
      <span class="card-index">01</span>
      <h2>Контракты</h2>
      <p>Protobuf описывает gRPC-вызовы и REST-маршруты из одного источника.</p>
    </article>
    <article class="capability-card">
      <span class="card-index">02</span>
      <h2>Сервисы</h2>
      <p>Go-сервисы изолированы по процессам и взаимодействуют через gRPC.</p>
    </article>
    <article class="capability-card">
      <span class="card-index">03</span>
      <h2>REST и Swagger</h2>
      <p>Gateway публикует HTTP API, а Swagger UI показывает его OpenAPI-спецификацию.</p>
    </article>
  </section>
</template>
