<script setup lang="ts">
import type { V1ListAuditEventsResponse } from '../api/generated/Api'
import UiButton from '../components/ui/UiButton.vue'

defineProps<{ audit: V1ListAuditEventsResponse; page: number }>()
defineEmits<{ change: [token?: string] }>()

const actions: Record<string, string> = {
  connect_scenario: 'Подключение сценария',
  disconnect_scenario: 'Отключение сценария',
  set_default_scenario: 'Выбор сценария по умолчанию',
  clear_default_scenario: 'Снятие выбора сценария по умолчанию',
  create_scenario: 'Создание сценария',
  archive_agent: 'Архивирование агента',
  unarchive_agent: 'Возврат агента из архива',
  delete_agent: 'Удаление агента',
  archive_scenario: 'Архивирование сценария',
  unarchive_scenario: 'Возврат сценария из архива',
  delete_scenario: 'Удаление сценария',
  create_agent: 'Создание агента',
  restore_agent_version: 'Восстановление версии агента',
  restore_scenario_version: 'Восстановление версии сценария',
  publish_agent: 'Публикация агента',
  publish_scenario: 'Публикация сценария',
  create_organization: 'Создание организации',
  update_organization: 'Изменение настроек организации',
  grant_owner: 'Назначение владельца',
  create_invitation: 'Создание приглашения',
  resend_invitation: 'Повторная отправка приглашения',
  replace_invitation: 'Замена приглашения',
  revoke_invitation: 'Отзыв приглашения',
  invalidate_invitation: 'Аннулирование приглашения',
  accept_invitation: 'Принятие приглашения',
  join_organization: 'Вступление в организацию',
  change_member_role: 'Изменение роли',
  leave_organization: 'Выход из организации',
  remove_member: 'Исключение участника',
  propose_transfer: 'Предложение передачи владения',
  accept_transfer: 'Принятие владения',
  decline_transfer: 'Отказ от владения',
  revoke_transfer: 'Отзыв предложения передачи владения',
  invalidate_transfer: 'Аннулирование предложения передачи владения',
  request_deletion: 'Запрос удаления организации',
  restore_organization: 'Восстановление организации',
  queue_cleanup: 'Постановка в очередь на очистку',
  delete_account: 'Удаление учётной записи',
}
const objects: Record<string, string> = {
  scenario: 'Сценарий',
  agent: 'Агент',
  organization: 'Организация',
  invitation: 'Приглашение',
  membership: 'Членство',
  ownership_transfer: 'Передача владения',
}
</script>

<template>
  <h1>Журнал аудита</h1>
  <section class="panel">
    <p v-if="!audit.events?.length" role="status">Событий пока нет.</p>
    <article v-for="event in audit.events" :key="event.id" class="row">
      <div>
        <small v-if="event.occurredAt">{{ new Date(event.occurredAt).toLocaleString('ru') }}</small>
        <strong>{{ actions[event.action ?? ''] ?? event.action }}</strong>
        <span :class="{ failed: !event.success }">{{
          event.success ? 'Выполнено' : 'Не выполнено'
        }}</span>
      </div>
      <div>
        <small>{{ event.actorId ? 'Автор · ' + event.actorId : 'Автор не указан' }}</small>
        <small
          >{{ objects[event.objectType ?? ''] ?? event.objectType }} · {{ event.objectId
          }}<template v-if="event.objectVersion"> · v{{ event.objectVersion }}</template>
          <template v-if="event.linkedScenarioId">
            · Сценарий · {{ event.linkedScenarioId }}</template
          ></small
        >
      </div>
    </article>
    <footer class="row">
      <UiButton :disabled="page === 1" @click="$emit('change')">Назад</UiButton>
      <small aria-live="polite">Страница {{ page }}</small>
      <UiButton :disabled="!audit.nextPageToken" @click="$emit('change', audit.nextPageToken)"
        >Далее</UiButton
      >
    </footer>
  </section>
</template>

<style scoped>
article > div {
  flex: 1 1 320px;
  min-width: 0;
}
span {
  display: block;
  color: #a4f5c2;
  font-size: 13px;
}
.failed {
  color: #ffaca8;
}
footer {
  border-top: 1px solid #ffffff17;
}
</style>
