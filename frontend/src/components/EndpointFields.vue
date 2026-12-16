<script setup lang="ts">
import { t } from '../i18n.ts'
import { shallowRef, useTemplateRef, useId } from 'vue'
import { validHostAddress } from '../composables/useHosts'

defineProps<{ label: string; autofocus?: boolean }>()
const address = defineModel<string>('address', { required: true })
const port = defineModel<number>('port', { required: true })
const addressField = useTemplateRef('addressField')
const portField = useTemplateRef('portField')
const issue = shallowRef<'address' | 'port'>()
const errorId = useId()

function validate() {
  if (!validHostAddress(address.value)) {
    issue.value = 'address'
    addressField.value?.focus()
    return false
  }
  if (!portField.value?.validity.valid) {
    issue.value = 'port'
    portField.value?.focus()
    return false
  }
  issue.value = undefined
  return true
}
defineExpose({
  validate,
  reset: () => {
    issue.value = undefined
  },
})
</script>

<template>
  <div class="endpoint validated">
    <label>
      {{ label }}
      <input
        ref="addressField"
        v-model.trim="address"
        :data-autofocus="autofocus || undefined"
        :placeholder="t('IP 地址或域名')"
        required
        maxlength="253"
        spellcheck="false"
        :aria-invalid="issue === 'address'"
        :aria-describedby="issue === 'address' ? errorId : undefined"
        @input="issue = undefined"
      />
    </label>
    <label>
      {{ t('端口') }}
      <input
        ref="portField"
        v-model.number="port"
        type="number"
        required
        min="1"
        max="65535"
        :aria-invalid="issue === 'port'"
        :aria-describedby="issue === 'port' ? errorId : undefined"
        @input="issue = undefined"
      />
    </label>
    <span v-if="issue" :id="errorId" class="warning" :class="{ port: issue === 'port' }" role="alert">
      {{ issue === 'address' ? t('请输入有效的 IP 地址或域名') : t('端口范围为 1–65535') }}
    </span>
  </div>
</template>

<style scoped>
.endpoint {
  display: grid;
  grid-template-columns: minmax(0, 1fr) var(--port-width, 92px);
  gap: 12px;
}
.port {
  right: 0;
}
</style>
