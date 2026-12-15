<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import { Network } from 'lucide-vue-next'
import EndpointFields from './EndpointFields.vue'
import JumpPicker from './JumpPicker.vue'
import type { Host } from '../desktop'
import AppDialog from './ui/AppDialog.vue'
import SegmentedControl from './ui/SegmentedControl.vue'

const props = defineProps<{ hostId: string; hosts: Host[] }>()
const open = defineModel<boolean>('open', { required: true })
const jumpId = defineModel<string>('jumpId', { required: true })
const selected = shallowRef('')
const usedBy = computed(() => props.hostId && props.hosts.find((h) => h.jumpId === props.hostId))
const candidates = computed(() => props.hosts.filter((h) => h.id !== props.hostId && !h.jumpId))
const canApply = computed(
  () => kind.value !== 'jump' || (!usedBy.value && candidates.value.some((h) => h.id === selected.value)),
)
const proxy = defineModel<Host['proxy']>('proxy')
const kind = shallowRef('direct')
const address = shallowRef('')
const port = shallowRef(0)
const user = shallowRef('')
const endpoint = useTemplateRef('endpoint')
const userField = useTemplateRef('userField')
const issue = shallowRef('')
const modes = [
  { label: '直连', value: 'direct' },
  { label: 'HTTP', value: 'http' },
  { label: 'SOCKS5', value: 'socks5' },
  { label: '跳板机', value: 'jump' },
]

watch(open, (visible) => {
  if (!visible) return
  selected.value = jumpId.value
  kind.value = selected.value ? 'jump' : (proxy.value?.type ?? 'direct')
  address.value = proxy.value?.address ?? ''
  port.value = proxy.value?.port ?? 0
  endpoint.value?.reset()
  user.value = proxy.value?.user ?? ''
  issue.value = ''
})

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

function apply() {
  if (!canApply.value) return
  if (kind.value === 'direct' || kind.value === 'jump') {
    proxy.value = undefined
  } else if (!endpoint.value?.validate()) {
    issue.value = ''
    return
  } else if (
    (kind.value === 'http' && user.value.includes(':')) ||
    new TextEncoder().encode(user.value).length > 255 ||
    /\p{Cc}/u.test(user.value)
  ) {
    issue.value = 'user'
    userField.value?.focus()
    return
  } else {
    proxy.value = { type: kind.value, address: address.value, port: Number(port.value), user: user.value }
  }
  jumpId.value = kind.value === 'jump' ? selected.value : ''
  open.value = false
}
</script>

<template>
  <AppDialog :open="open" title="代理设置" :icon="Network" @close="open = false">
    <form novalidate class="form" autocomplete="off" @submit.prevent="apply">
      <SegmentedControl :model-value="kind" label="代理类型" :items="modes" @update:model-value="select" />
      <template v-if="kind === 'jump'">
        <p v-if="usedBy" class="notice">「{{ usedBy.name }}」正在使用这台跳板机，暂不支持多级跳转。</p>
        <p v-else-if="!candidates.length" class="notice">请先在主机库添加可用的跳板机。</p>
        <JumpPicker v-else :hosts="candidates" v-model="selected" />
      </template>
      <div v-else-if="kind !== 'direct'" class="fields">
        <EndpointFields ref="endpoint" label="代理地址" v-model:address="address" v-model:port="port" />
        <label>
          代理用户名
          <input
            ref="userField"
            v-model.trim="user"
            maxlength="255"
            spellcheck="false"
            placeholder="无需认证时留空"
            :aria-invalid="issue === 'user'"
            @input="issue = ''"
          />
          <span v-if="issue === 'user'" class="warning" role="alert">请输入有效的代理用户名</span>
        </label>
      </div>
      <div class="actions">
        <button type="button" class="button" @click="open = false">取消</button>
        <button class="button primary" type="submit" :disabled="!canApply">确定</button>
      </div>
    </form>
  </AppDialog>
</template>

<style scoped>
.notice {
  color: var(--muted);
  margin-top: 16px;
  overflow-wrap: anywhere;
}
.fields {
  display: grid;
  gap: 16px;
  margin-top: 16px;
}
</style>
