<script setup lang="ts">
import { ref } from 'vue'
import UiForm from '../ui/UiForm.vue'
import UiField from '../ui/UiField.vue'
import { identity } from '../../api/identity'
import { settings, type Organization, type Run } from './cabinet'

const props = defineProps<{ organization?: Organization; run: Run }>()
const name = ref(props.organization?.name ?? '')
const timezone = ref(props.organization?.timezone ?? 'Europe/Moscow')
const zones = Intl.supportedValuesOf('timeZone')
function submit() {
  const values = { name: name.value.trim(), timezone: timezone.value.trim() }
  const org = props.organization
  if (org)
    return props.run(
      () => identity.identityServiceUpdateOrganization(org.id, values),
      'Настройки сохранены',
    )
  return props.run(async () => {
    const { data } = await identity.identityServiceCreateOrganization(values)
    if (!data.organization?.id) throw new Error()
    return settings(data.organization.id)
  }, 'Организация создана')
}
</script>
<template>
  <UiForm
    class="paired-form"
    :submit-label="organization ? 'Сохранить настройки' : 'Создать организацию'"
    @submit="submit"
  >
    <div class="field-pair">
      <UiField
        v-model="name"
        label="Название организации"
        name="organization"
        required
        pattern=".*\S.*"
      />
      <UiField v-model="timezone" label="Часовой пояс" name="timezone" list="zones" required />
    </div>
    <datalist id="zones">
      <option v-for="zone in zones" :key="zone" :value="zone" />
    </datalist>
  </UiForm>
</template>
