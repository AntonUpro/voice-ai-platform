<script setup lang="ts">
import { computed, ref } from 'vue'
import { identity } from '../api/identity'
import {
  roles,
  type Organization,
  type Invitation,
  type Member,
  type Run,
} from '../components/cabinet/cabinet'
import UiButton from '../components/ui/UiButton.vue'
import UiForm from '../components/ui/UiForm.vue'
import UiField from '../components/ui/UiField.vue'
import UiTable from '../components/ui/UiTable.vue'
import UiConfirm from '../components/ui/UiConfirm.vue'

const props = defineProps<{
  organization: Organization
  members: Member[]
  invitations: Invitation[]
  run: Run
}>()
const id = props.organization.id
const choices =
  props.organization.role === 'owner' ? ['operator', 'viewer', 'admin'] : ['operator', 'viewer']
const email = ref('')
const role = ref('operator')
const removing = ref<Member>()
const rows = computed(() => props.members.map((m) => ({ ...m, id: m.userId })))
function invite() {
  return props.run(async () => {
    await identity.identityServiceCreateInvitation(id, {
      email: email.value.trim(),
      role: role.value,
    })
    email.value = ''
  }, 'Приглашение отправлено')
}
function change(member: Member, event: Event) {
  const select = event.target as HTMLSelectElement
  const role = select.value
  select.value = member.role
  return props.run(
    () => identity.identityServiceChangeMemberRole(id, member.userId, { role }),
    'Роль изменена',
  )
}
function remove(member: Member) {
  removing.value = undefined
  return props.run(
    () => identity.identityServiceRemoveMember(id, member.userId),
    'Участник исключён',
  )
}
</script>
<template>
  <h1>Сотрудники</h1>
  <UiTable
    class="panel members"
    label="Участники"
    :columns="['Участник', 'Роль', 'Действия']"
    :rows="rows"
    :search-text="(row) => row.name + ' ' + row.email"
    empty="Нет участников"
  >
    <template #default="{ row }">
      <td>
        <strong>{{ row.name }}</strong><small>{{ row.email }}</small>
      </td>
      <td>
        <select
          v-if="choices.includes(row.role)"
          :aria-label="'Роль · ' + row.email"
          :value="row.role"
          @change="change(row, $event)"
        >
          <option v-for="value in choices" :key="value" :value="value">
            {{ roles[value] }}
          </option>
        </select>
        <template v-else>{{ roles[row.role] }}</template>
      </td>
      <td>
        <UiButton v-if="choices.includes(row.role)" class="remove" @click="removing = row">
          Исключить
        </UiButton>
      </td>
    </template>
  </UiTable>
  <section class="panel invitation">
    <h2>Пригласить сотрудника</h2>
    <UiForm submit-label="Пригласить" @submit="invite">
      <UiField v-model="email" label="Email" type="email" name="email" required />
      <label
        >Роль<select v-model="role">
          <option v-for="value in choices" :key="value" :value="value">
            {{ roles[value] }}
          </option>
        </select></label
      >
    </UiForm>
  </section>
  <section class="panel">
    <h2>Отправленные приглашения</h2>
    <p v-if="!invitations.length">Нет действующих приглашений</p>
    <div v-for="i in invitations" :key="i.id" class="row">
      <div>
        <strong>{{ i.email }}</strong> · {{ roles[i.role]
        }}<small>До {{ new Date(i.expiresAt).toLocaleString('ru') }}</small>
      </div>
      <template v-if="choices.includes(i.role)">
        <UiButton
          @click="
            run(
              () => identity.identityServiceResendInvitation(id, i.id),
              'Приглашение отправлено повторно',
            )
          "
          >Отправить повторно</UiButton
        >
        <UiButton
          @click="
            run(() => identity.identityServiceRevokeInvitation(id, i.id), 'Приглашение отозвано')
          "
          >Отозвать</UiButton
        >
      </template>
    </div>
  </section>
  <UiConfirm
    v-if="removing"
    title="Исключить участника?"
    confirm-label="Исключить"
    @confirm="remove(removing)"
    @cancel="removing = undefined"
    >{{ removing.email }} потеряет доступ к организации «{{ organization.name }}».</UiConfirm
  >
</template>
<style scoped>
.members,
.invitation {
  container-type: inline-size;
}
.remove {
  color: #ffaca8;
  border-color: #ef817c66;
}
.invitation label {
  font-size: 13px;
  font-weight: 600;
}
.invitation select {
  font-weight: 400;
}
@container (min-width: 720px) {
  .invitation form {
    grid-template-columns: minmax(0, 1fr) 240px auto;
    align-items: end;
  }
  .invitation :deep(input),
  .invitation select {
    height: 44px;
    margin-bottom: 0;
  }
}
@media (min-width: 601px) {
  .members :deep(table) {
    table-layout: fixed;
  }
  .members :deep(th),
  .members td {
    padding-block: 8px;
  }
  .members :deep(th:nth-child(2)) {
    width: 180px;
  }
  .members :deep(th:last-child),
  .members td:last-child {
    width: 120px;
    white-space: nowrap;
    text-align: right;
  }
  .members select {
    margin: 0;
  }
  @container (width < 720px) {
    .members .remove {
      padding-inline: 8px;
    }
  }
  @container (min-width: 720px) {
    .members :deep(th:nth-child(2)) {
      width: 240px;
    }
    .members :deep(th:last-child),
    .members td:last-child {
      width: 150px;
    }
  }
}
@media (max-width: 600px) {
  td:last-child {
    grid-area: 3/1 !important;
  }
  td:nth-child(2) {
    grid-area: 2/1;
  }
}
</style>
