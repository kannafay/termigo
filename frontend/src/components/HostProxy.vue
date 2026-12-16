<script setup lang="ts">
import { t } from '../i18n.ts'
import { computed, shallowRef, useTemplateRef } from 'vue'
import EndpointFields from './EndpointFields.vue'
import JumpPicker from './JumpPicker.vue'
import type { Host } from '../desktop'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ initial: Host; hosts: Host[] }>()
const selected = shallowRef(props.initial.jumpId ?? '')
const usedBy = computed(() => props.initial.id && props.hosts.find((h) => h.jumpId === props.initial.id))
const candidates = computed(() => props.hosts.filter((h) => h.id !== props.initial.id && !h.jumpId))
const canApply = computed(
  () => kind.value !== 'jump' || (!usedBy.value && candidates.value.some((h) => h.id === selected.value)),
)
const proxy = props.initial.proxy
const kind = shallowRef(selected.value ? 'jump' : proxy?.type || 'direct')
const address = shallowRef(proxy?.address ?? '')
const port = shallowRef(proxy?.port ?? 0)
const user = shallowRef(proxy?.user ?? '')
const endpoint = useTemplateRef('endpoint')
const issue = shallowRef('')
const modes = [
  { get label() { return t('直连') }, value: 'direct' },
  { label: 'HTTP', value: 'http' },
  { label: 'SOCKS5', value: 'socks5' },
  { get label() { return t('跳板机') }, value: 'jump' },
]

function select(value: string) {
  if (
    (value === 'http' || value === 'socks5') &&
    (!port.value || port.value === (kind.value === 'http' ? 8080 : 1080))
  )
    port.value = value === 'http' ? 8080 : 1080
  kind.value = value
  issue.value = ''
  endpoint.value?.reset()
}

function prepare() {
  if (!canApply.value) {
    issue.value = 'jump'
    return null
  }
  if (kind.value === 'direct' || kind.value === 'jump')
    return { proxy: undefined, jumpId: kind.value === 'jump' ? selected.value : '' }
  if (!endpoint.value?.validate()) {
    issue.value = ''
    return null
  }
  if (
    (kind.value === 'http' && user.value.includes(':')) ||
    new TextEncoder().encode(user.value).length > 255 ||
    /\p{Cc}/u.test(user.value)
  ) {
    issue.value = 'user'
    return null
  }
  return {
    proxy: { type: kind.value, address: address.value, port: port.value, user: user.value },
    jumpId: '',
  }
}
defineExpose({ prepare })
</script>

<template>
  <div class="form">
    <div class="field">
      <span>{{ t('代理类型') }}</span>
      <SegmentedControl :model-value="kind" :label="t('代理类型')" :items="modes" @update:model-value="select" />
    </div>
    <p v-if="kind === 'direct'" class="notice">{{ t('直接连接目标主机。') }}</p>
    <template v-if="kind === 'jump'">
      <p v-if="usedBy" class="notice">{{ t('「{0}」正在使用这台跳板机，暂不支持多级跳转。', usedBy.name) }}</p>
      <p v-else-if="!candidates.length" class="notice">{{ t('请先在主机库添加可用的跳板机。') }}</p>
      <template v-else
        ><JumpPicker :hosts="candidates" v-model="selected" @update:model-value="issue = ''" />
        <span v-if="issue === 'jump'" class="warning" role="alert">{{ t('请选择跳板机') }}</span>
      </template>
    </template>
    <div v-else-if="kind !== 'direct'" class="fields">
      <EndpointFields ref="endpoint" :label="t('代理地址')" v-model:address="address" v-model:port="port" />
      <label>
        {{ t('代理用户名') }}
        <input
          v-model.trim="user"
          maxlength="255"
          spellcheck="false"
          :placeholder="t('无需认证时留空')"
          :aria-invalid="issue === 'user'"
          @input="issue = ''"
        />
        <span v-if="issue === 'user'" class="warning" role="alert">{{ t('请输入有效的代理用户名') }}</span>
      </label>
    </div>
  </div>
</template>

<style scoped>
.notice {
  font-size: 13px;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.fields {
  display: grid;
  gap: var(--field-gap);
}
</style>
