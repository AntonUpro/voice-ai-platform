<script setup lang="ts">
import { ref } from 'vue'
import { identity } from '../../api/identity'
import type { V1Agent, V1Scenario } from '../../api/generated/Api'
import UiButton from '../ui/UiButton.vue'
import UiConfirm from '../ui/UiConfirm.vue'
import type { Run } from './cabinet'

const props = defineProps<{
  org: string
  kind: 'agent' | 'scenario'
  item: V1Agent | V1Scenario
  disabled: boolean
  run: Run
}>()
const base = '/app/organizations/' + props.org + '/' + props.kind + 's'
const confirmation = ref<{ title?: string; expectedRevision?: number }>()
function remove() {
  const query = { expectedRevision: confirmation.value?.expectedRevision }
  confirmation.value = undefined
  const { org, kind, item } = props
  return props.run(
    () =>
      kind === 'agent'
        ? identity.agentServiceDeleteAgent(org, item.id!, query)
        : identity.scenarioServiceDeleteScenario(org, item.id!, query),
    '',
    base,
  )
}
function move(archived: boolean) {
  const { org, kind, item } = props
  return props.run(
    () =>
      kind === 'agent'
        ? identity.agentServiceSetAgentArchived(org, item.id!, { archived })
        : identity.scenarioServiceSetScenarioArchived(org, item.id!, {
            archived,
          }),
    '',
    archived ? base + '/archive' : base,
  )
}
</script>

<template>
  <section class="panel">
    <template v-if="item.status === 'draft'">
      <UiButton
        :disabled="disabled"
        @click="confirmation = { title: item.title, expectedRevision: item.revision }"
        >Удалить черновик</UiButton
      >
      <UiConfirm
        v-if="confirmation"
        title="Удалить черновик навсегда?"
        confirm-label="Удалить навсегда"
        @cancel="confirmation = undefined"
        @confirm="remove"
      >
        <p>«{{ confirmation.title }}» будет удалён без возможности восстановления.</p>
      </UiConfirm>
    </template>
    <template v-else-if="item.status === 'archived'">
      <p>В архиве. Для новых запусков нужно вернуть в работу.</p>
      <UiButton :disabled="disabled" @click="move(false)">Вернуть в работу</UiButton>
    </template>
    <template v-else>
      <p>В архиве сохранятся черновик и история версий. Новые запуски будут недоступны.</p>
      <UiButton :disabled="disabled" @click="move(true)">Архивировать</UiButton>
    </template>
  </section>
</template>
